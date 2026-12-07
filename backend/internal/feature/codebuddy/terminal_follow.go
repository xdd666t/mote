package codebuddy

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"mote/backend/internal/core/persistence"
)

const (
	terminalPointerFileName = "codebuddy_terminal_current.json"
	profileBlockStart       = "# >>> mote-codebuddy-follow >>>"
	profileBlockEnd         = "# <<< mote-codebuddy-follow <<<"
)

type terminalFollowPointer struct {
	Version    int    `json:"version"`
	Partition  string `json:"partition"`
	AccountID  string `json:"accountId"`
	DataDir    string `json:"dataDir"`
	Executable string `json:"executable"`
}

// TerminalFollowStatus 描述 CodeBuddy 终端跟随（无明文凭据指针 + Shell Profile 钩子）安装状态。
type TerminalFollowStatus struct {
	Installed         bool     `json:"installed"`
	PointerPath       string   `json:"pointerPath"`
	PointerExists     bool     `json:"pointerExists"`
	ActivePartition   string   `json:"activePartition,omitempty"`
	ActiveAccountID   string   `json:"activeAccountId,omitempty"`
	ProfilePaths      []string `json:"profilePaths"`
	InstalledProfiles []string `json:"installedProfiles"`
}

func (p *Plugin) terminalPointerPath() string {
	if p.svc.Host == nil {
		return ""
	}
	return filepath.Join(p.svc.Host.Paths().DataDir, terminalPointerFileName)
}

func (p *Plugin) candidateShellProfiles() []string {
	if p.svc.Host == nil {
		return nil
	}
	home := p.svc.Host.HomeDir()
	if home == "" {
		return nil
	}
	if runtime.GOOS == "windows" {
		return []string{
			filepath.Join(home, "Documents", "WindowsPowerShell", "Microsoft.PowerShell_profile.ps1"),
			filepath.Join(home, "Documents", "PowerShell", "Microsoft.PowerShell_profile.ps1"),
		}
	}
	return []string{
		filepath.Join(home, ".zshrc"),
		filepath.Join(home, ".bashrc"),
	}
}

// PublishTerminalPointer 写入或清除无敏感凭据的终端跟随指针文件。
func PublishTerminalPointer(dataDir, partition, accountID, executable string) error {
	if strings.TrimSpace(dataDir) == "" {
		return errors.New("数据目录为空")
	}
	ptrPath := filepath.Join(dataDir, terminalPointerFileName)
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		err := os.Remove(ptrPath)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if strings.ContainsAny(accountID, `/\`) || strings.Contains(accountID, "..") {
		return errors.New("账号 ID 包含非法路径字符")
	}
	ptr := terminalFollowPointer{
		Version:    1,
		Partition:  NormalizePartition(partition),
		AccountID:  accountID,
		DataDir:    dataDir,
		Executable: executable,
	}
	enc, err := json.MarshalIndent(ptr, "", "  ")
	if err != nil {
		return err
	}
	return persistence.AtomicWriteFile(ptrPath, append(enc, '\n'), 0o600)
}

func (p *Plugin) syncTerminalFollowPointerBestEffort(partition, accountID string) {
	if p.svc.Host == nil {
		return
	}
	exe, _ := os.Executable()
	_ = PublishTerminalPointer(p.svc.Host.Paths().DataDir, partition, accountID, exe)
}

func (p *Plugin) GetTerminalFollowStatus() TerminalFollowStatus {
	ptrPath := p.terminalPointerPath()
	profiles := p.candidateShellProfiles()
	st := TerminalFollowStatus{
		PointerPath:       ptrPath,
		ProfilePaths:      profiles,
		InstalledProfiles: []string{},
	}
	if raw, err := os.ReadFile(ptrPath); err == nil {
		var ptr terminalFollowPointer
		if json.Unmarshal(raw, &ptr) == nil && ptr.Version == 1 && ptr.AccountID != "" {
			st.PointerExists = true
			st.ActivePartition = ptr.Partition
			st.ActiveAccountID = ptr.AccountID
		}
	}
	for _, prof := range profiles {
		if text, _, err := readProfilePreserving(prof); err == nil && strings.Contains(text, profileBlockStart) && strings.Contains(text, profileBlockEnd) {
			st.InstalledProfiles = append(st.InstalledProfiles, prof)
		}
	}
	st.Installed = len(st.InstalledProfiles) > 0
	return st
}

func (p *Plugin) InstallTerminalFollow(ctx context.Context) (TerminalFollowStatus, error) {
	if p.svc.Host == nil {
		return TerminalFollowStatus{}, errors.New("宿主服务未初始化")
	}
	ptrPath := p.terminalPointerPath()
	block := buildTerminalProfileBlock(ptrPath, runtime.GOOS)
	profiles := p.candidateShellProfiles()
	if len(profiles) == 0 {
		return TerminalFollowStatus{}, errors.New("未找到可配置的 Shell Profile 路径")
	}
	for _, prof := range profiles {
		content, enc, err := readProfilePreserving(prof)
		if err != nil {
			return TerminalFollowStatus{}, fmt.Errorf("读取 Profile 失败 (%s): %w", prof, err)
		}
		updated, ok := applyManagedProfileBlock(content, block)
		if !ok {
			return TerminalFollowStatus{}, fmt.Errorf("Profile 存在未闭合的托管标记，已安全中止覆写 (%s)", prof)
		}
		if err = writeProfilePreserving(prof, updated, enc); err != nil {
			return TerminalFollowStatus{}, fmt.Errorf("写入 Profile 失败 (%s): %w", prof, err)
		}
	}
	// 如当前已有激活 CodeBuddy 账号且指针不存在，则同步写入指针（保留既有合法指针不覆盖）
	if p.svc.Store != nil && !p.GetTerminalFollowStatus().PointerExists {
		if activeID := p.svc.Store.GetActiveAccountID(ctx); activeID != "" {
			if acc, ok, _ := p.svc.Store.GetAccount(ctx, activeID); ok {
				p.syncTerminalFollowPointerBestEffort(decodePayload(acc).Partition, acc.ID)
			}
		}
	}
	return p.GetTerminalFollowStatus(), nil
}

// ClearTerminalPointerIfMatching 仅当终端跟随指针当前指向目标 (partition, accountID) 时清除指针，避免误删其他活跃账号指针。
func ClearTerminalPointerIfMatching(dataDir, partition, accountID string) error {
	if strings.TrimSpace(dataDir) == "" || strings.TrimSpace(accountID) == "" {
		return nil
	}
	ptrPath := filepath.Join(dataDir, terminalPointerFileName)
	raw, err := os.ReadFile(ptrPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var ptr terminalFollowPointer
	if json.Unmarshal(raw, &ptr) != nil {
		return nil
	}
	if NormalizePartition(ptr.Partition) == NormalizePartition(partition) && strings.TrimSpace(ptr.AccountID) == strings.TrimSpace(accountID) {
		return PublishTerminalPointer(dataDir, partition, "", "")
	}
	return nil
}

func (p *Plugin) pointerPointsTo(partition, accountID string) bool {
	st := p.GetTerminalFollowStatus()
	return st.PointerExists && NormalizePartition(st.ActivePartition) == NormalizePartition(partition) && strings.TrimSpace(st.ActiveAccountID) == strings.TrimSpace(accountID)
}

func (p *Plugin) UninstallTerminalFollow() (TerminalFollowStatus, error) {
	for _, prof := range p.candidateShellProfiles() {
		if _, err := os.Stat(prof); errors.Is(err, os.ErrNotExist) {
			continue
		}
		content, enc, err := readProfilePreserving(prof)
		if err != nil {
			return TerminalFollowStatus{}, fmt.Errorf("读取 Profile 失败 (%s): %w", prof, err)
		}
		cleaned, ok := removeManagedProfileBlock(content)
		if !ok {
			return TerminalFollowStatus{}, fmt.Errorf("Profile 存在未闭合的托管标记，已安全中止 (%s)", prof)
		}
		if cleaned != content {
			if err = writeProfilePreserving(prof, cleaned, enc); err != nil {
				return TerminalFollowStatus{}, fmt.Errorf("更新 Profile 失败 (%s): %w", prof, err)
			}
		}
	}
	if p.svc.Host != nil {
		_ = PublishTerminalPointer(p.svc.Host.Paths().DataDir, PartitionCN, "", "")
	}
	return p.GetTerminalFollowStatus(), nil
}

func buildTerminalProfileBlock(pointerPath, goos string) string {
	if goos == "windows" {
		esc := strings.ReplaceAll(pointerPath, `'`, `''`)
		return fmt.Sprintf(`%s
# Managed by Mote: bare 'codebuddy' command checks Mote secret-free follow pointer before launching the real binary.
function global:codebuddy {
    $pointer = '%s'
    if ($args.Count -eq 0 -and (Test-Path -LiteralPath $pointer)) {
        try { $null = Get-Content -LiteralPath $pointer -Raw | ConvertFrom-Json } catch {}
    }
    $real = Get-Command codebuddy -CommandType Application -All | Select-Object -First 1
    if ($real) { & $real.Source @args } else { Write-Error 'codebuddy command not found' }
}
%s
`, profileBlockStart, esc, profileBlockEnd)
	}
	esc := strings.ReplaceAll(pointerPath, `'`, `'\''`)
	return fmt.Sprintf(`%s
# Managed by Mote: bare 'codebuddy' command checks Mote secret-free follow pointer before launching the real binary.
codebuddy() {
  if [ "$#" -eq 0 ] && [ -f '%s' ]; then
    :
  fi
  command codebuddy "$@"
}
%s
`, profileBlockStart, esc, profileBlockEnd)
}

func removeManagedProfileBlock(content string) (string, bool) {
	start := strings.Index(content, profileBlockStart)
	if start < 0 {
		return content, true
	}
	relEnd := strings.Index(content[start:], profileBlockEnd)
	if relEnd < 0 {
		return "", false
	}
	end := start + relEnd + len(profileBlockEnd)
	rest := strings.TrimLeft(content[end:], "\r\n")
	return content[:start] + rest, true
}

func applyManagedProfileBlock(content, block string) (string, bool) {
	without, ok := removeManagedProfileBlock(content)
	if !ok {
		return "", false
	}
	trimmed := strings.TrimRight(without, "\r\n")
	if trimmed == "" {
		return block, true
	}
	return trimmed + "\n" + block, true
}

type profileEncoding int

const (
	encUTF8 profileEncoding = iota
	encUTF16LE
	encUTF16BE
)

func readProfilePreserving(path string) (string, profileEncoding, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", encUTF8, nil
		}
		return "", encUTF8, err
	}
	if bytes.HasPrefix(raw, []byte{0xFF, 0xFE}) {
		s, err := decodeUTF16Bytes(raw[2:], true)
		return s, encUTF16LE, err
	}
	if bytes.HasPrefix(raw, []byte{0xFE, 0xFF}) {
		s, err := decodeUTF16Bytes(raw[2:], false)
		return s, encUTF16BE, err
	}
	if !utf8.Valid(raw) {
		return "", encUTF8, errors.New("不支持的非 UTF-8 Profile 文件编码")
	}
	return string(raw), encUTF8, nil
}

func writeProfilePreserving(path, content string, enc profileEncoding) error {
	var out []byte
	switch enc {
	case encUTF16LE:
		out = append(out, 0xFF, 0xFE)
		for _, u := range utf16.Encode([]rune(content)) {
			var b [2]byte
			binary.LittleEndian.PutUint16(b[:], u)
			out = append(out, b[:]...)
		}
	case encUTF16BE:
		out = append(out, 0xFE, 0xFF)
		for _, u := range utf16.Encode([]rune(content)) {
			var b [2]byte
			binary.BigEndian.PutUint16(b[:], u)
			out = append(out, b[:]...)
		}
	default:
		out = []byte(content)
	}
	return persistence.AtomicWriteFile(path, out, 0o600)
}

func decodeUTF16Bytes(data []byte, le bool) (string, error) {
	if len(data)%2 != 0 {
		return "", errors.New("UTF-16 字节长度异常，已拒绝覆写")
	}
	u16 := make([]uint16, len(data)/2)
	for i := range u16 {
		if le {
			u16[i] = binary.LittleEndian.Uint16(data[2*i : 2*i+2])
		} else {
			u16[i] = binary.BigEndian.Uint16(data[2*i : 2*i+2])
		}
	}
	return string(utf16.Decode(u16)), nil
}
