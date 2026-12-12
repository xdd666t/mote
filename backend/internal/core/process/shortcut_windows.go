//go:build windows

package process

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	startfTitleIsLinkName    = 0x00000800
	createUnicodeEnvironment = 0x00000400

	shllinkHeaderSize         = 0x4C
	shllinkFlagIDList         = 0x00000001
	shllinkFlagLinkInfo       = 0x00000002
	shllinkFlagName           = 0x00000004
	shllinkFlagRelativePath   = 0x00000008
	shllinkFlagWorkingDir     = 0x00000010
	shllinkFlagArguments      = 0x00000020
	shllinkFlagIconLocation   = 0x00000040
	shllinkFlagIsUnicode      = 0x00000080
	shllinkInfoVolAndLocal    = 0x00000001
	shllinkExtraEnvBlockSig   = 0xA0000001
)

var shllinkCLSID = [16]byte{
	0x01, 0x14, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00,
	0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46,
}

func launchDetachedPlatform(opts LaunchDetachedOptions, exe string, args []string) (int, bool, error) {
	cleanExe := strings.TrimSpace(exe)
	if cleanExe == "" || !strings.EqualFold(filepath.Ext(cleanExe), ".exe") {
		return 0, false, nil
	}
	shortcutPath := ""
	if !hasUserDataDirArg(args) {
		shortcutPath = findDesktopShortcutForExe(cleanExe)
	}

	cmdLine := windows.ComposeCommandLine(append([]string{cleanExe}, args...))
	appPtr, err := windows.UTF16PtrFromString(cleanExe)
	if err != nil {
		return 0, true, fmt.Errorf("解析可执行文件路径失败: %w", err)
	}
	cmdPtr, err := windows.UTF16PtrFromString(cmdLine)
	if err != nil {
		return 0, true, fmt.Errorf("构建命令行失败: %w", err)
	}

	workDir := strings.TrimSpace(opts.WorkDir)
	if workDir == "" {
		workDir = filepath.Dir(cleanExe)
	}
	var dirPtr *uint16
	if workDir != "" && workDir != "." {
		if st, sErr := os.Stat(workDir); sErr == nil && st.IsDir() {
			dirPtr, _ = windows.UTF16PtrFromString(workDir)
		}
	}

	var envPtr *uint16
	var flags uint32 = winDetachedProcess | winCreateNewProcGroup
	if len(opts.ExtraEnv) > 0 || len(opts.RemoveEnvKeys) > 0 {
		envSlice := filterAndAppendEnv(os.Environ(), opts.RemoveEnvKeys, opts.ExtraEnv)
		envBlock := buildWindowsEnvBlock(envSlice)
		if len(envBlock) > 0 {
			envPtr = &envBlock[0]
			flags |= createUnicodeEnvironment
		}
	}

	var si windows.StartupInfo
	si.Cb = uint32(unsafe.Sizeof(si))
	si.Flags = windows.STARTF_USESHOWWINDOW
	si.ShowWindow = windows.SW_SHOWNORMAL
	if shortcutPath != "" {
		if titlePtr, tErr := windows.UTF16PtrFromString(shortcutPath); tErr == nil {
			si.Flags |= startfTitleIsLinkName
			si.Title = titlePtr
		}
	}

	var pi windows.ProcessInformation
	if err = windows.CreateProcess(appPtr, cmdPtr, nil, nil, false, flags, envPtr, dirPtr, &si, &pi); err != nil {
		return 0, true, fmt.Errorf("启动应用失败: %w", err)
	}
	_ = windows.CloseHandle(pi.Thread)
	_ = windows.CloseHandle(pi.Process)
	return int(pi.ProcessId), true, nil
}

func hasUserDataDirArg(args []string) bool {
	for _, a := range args {
		low := strings.ToLower(strings.TrimSpace(a))
		if low == "--user-data-dir" || strings.HasPrefix(low, "--user-data-dir=") {
			return true
		}
	}
	return false
}

func buildWindowsEnvBlock(env []string) []uint16 {
	sorted := make([]string, 0, len(env))
	for _, kv := range env {
		if strings.IndexByte(kv, '=') > 0 {
			sorted = append(sorted, kv)
		}
	}
	sort.Slice(sorted, func(i, j int) bool {
		ki, _, _ := strings.Cut(sorted[i], "=")
		kj, _, _ := strings.Cut(sorted[j], "=")
		ui := strings.ToUpper(ki)
		uj := strings.ToUpper(kj)
		if ui != uj {
			return ui < uj
		}
		return sorted[i] < sorted[j]
	})
	var block []uint16
	for _, kv := range sorted {
		if strings.IndexByte(kv, 0) >= 0 {
			continue
		}
		block = append(block, utf16.Encode([]rune(kv))...)
		block = append(block, 0)
	}
	if len(block) == 0 {
		return nil
	}
	block = append(block, 0)
	return block
}

func findDesktopShortcutForExe(exePath string) string {
	want := normalizeWindowsComparePath(exePath)
	if want == "" {
		return ""
	}
	appData := strings.TrimSpace(os.Getenv("APPDATA"))
	progData := strings.TrimSpace(os.Getenv("ProgramData"))

	if appData != "" {
		taskbarDir := filepath.Join(appData, "Microsoft", "Internet Explorer", "Quick Launch", "User Pinned", "TaskBar")
		if hit := scanShortcutDir(taskbarDir, want, false); hit != "" {
			return hit
		}
		startUserDir := filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs")
		if hit := scanShortcutDir(startUserDir, want, true); hit != "" {
			return hit
		}
	}
	if progData != "" {
		startCommonDir := filepath.Join(progData, "Microsoft", "Windows", "Start Menu", "Programs")
		if hit := scanShortcutDir(startCommonDir, want, true); hit != "" {
			return hit
		}
	}
	return ""
}

func scanShortcutDir(root, wantNormExe string, recursive bool) string {
	if root == "" {
		return ""
	}
	if !recursive {
		entries, err := os.ReadDir(root)
		if err != nil {
			return ""
		}
		for _, e := range entries {
			if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".lnk") {
				continue
			}
			cand := filepath.Join(root, e.Name())
			if target := parseShortcutTargetPath(cand); target != "" && normalizeWindowsComparePath(target) == wantNormExe {
				return cand
			}
		}
		return ""
	}

	found := ""
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || found != "" {
			return nil
		}
		if d.IsDir() || !strings.EqualFold(filepath.Ext(d.Name()), ".lnk") {
			return nil
		}
		if target := parseShortcutTargetPath(p); target != "" && normalizeWindowsComparePath(target) == wantNormExe {
			found = p
			return fs.SkipAll
		}
		return nil
	})
	return found
}

func normalizeWindowsComparePath(raw string) string {
	trimmed := strings.TrimSpace(strings.Trim(raw, `"`))
	if trimmed == "" {
		return ""
	}
	expanded := expandWindowsEnvVars(trimmed)
	cleaned := filepath.Clean(expanded)
	if abs, err := filepath.Abs(cleaned); err == nil {
		cleaned = abs
	}
	return strings.ToLower(cleaned)
}

func expandWindowsEnvVars(raw string) string {
	if !strings.Contains(raw, "%") {
		return raw
	}
	var out strings.Builder
	for i := 0; i < len(raw); {
		if raw[i] != '%' {
			out.WriteByte(raw[i])
			i++
			continue
		}
		end := strings.IndexByte(raw[i+1:], '%')
		if end <= 0 {
			out.WriteByte(raw[i])
			i++
			continue
		}
		name := raw[i+1 : i+1+end]
		if val := os.Getenv(name); val != "" {
			out.WriteString(val)
		} else {
			out.WriteString(raw[i : i+1+end+1])
		}
		i += end + 2
	}
	return out.String()
}

// parseShortcutTargetPath 解析 Windows .lnk (MS-SHLLINK) 的目标可执行文件路径。
func parseShortcutTargetPath(lnkPath string) string {
	raw, err := os.ReadFile(lnkPath)
	if err != nil {
		return ""
	}
	return parseShortcutTargetBytes(raw, filepath.Dir(lnkPath))
}

func parseShortcutTargetBytes(raw []byte, baseDir string) string {
	if len(raw) < shllinkHeaderSize {
		return ""
	}
	if binary.LittleEndian.Uint32(raw[0:4]) != shllinkHeaderSize || !bytes.Equal(raw[4:20], shllinkCLSID[:]) {
		return ""
	}
	flags := binary.LittleEndian.Uint32(raw[20:24])
	pos := shllinkHeaderSize

	if flags&shllinkFlagIDList != 0 {
		if pos+2 > len(raw) {
			return ""
		}
		idListLen := int(binary.LittleEndian.Uint16(raw[pos : pos+2]))
		pos += 2 + idListLen
	}

	var localTarget string
	if flags&shllinkFlagLinkInfo != 0 {
		if pos+12 > len(raw) {
			return ""
		}
		infoSize := int(binary.LittleEndian.Uint32(raw[pos : pos+4]))
		infoHdrSize := int(binary.LittleEndian.Uint32(raw[pos+4 : pos+8]))
		infoFlags := binary.LittleEndian.Uint32(raw[pos+8 : pos+12])
		if infoSize < 12 || pos+infoSize > len(raw) {
			return ""
		}
		if infoFlags&shllinkInfoVolAndLocal != 0 {
			info := raw[pos : pos+infoSize]
			if infoHdrSize >= 0x24 && len(info) >= 36 {
				localOffUni := int(binary.LittleEndian.Uint32(info[28:32]))
				suffixOffUni := int(binary.LittleEndian.Uint32(info[32:36]))
				if localOffUni > 0 && localOffUni < len(info) {
					base := readNullTerminatedUTF16LE(info[localOffUni:])
					suffix := ""
					if suffixOffUni > 0 && suffixOffUni < len(info) {
						suffix = readNullTerminatedUTF16LE(info[suffixOffUni:])
					}
					localTarget = joinLinkInfoPath(base, suffix)
				}
			}
			if localTarget == "" && len(info) >= 28 {
				localOff := int(binary.LittleEndian.Uint32(info[16:20]))
				suffixOff := int(binary.LittleEndian.Uint32(info[24:28]))
				if localOff > 0 && localOff < len(info) {
					base := readNullTerminatedASCII(info[localOff:])
					suffix := ""
					if suffixOff > 0 && suffixOff < len(info) {
						suffix = readNullTerminatedASCII(info[suffixOff:])
					}
					localTarget = joinLinkInfoPath(base, suffix)
				}
			}
		}
		pos += infoSize
	}

	var relTarget string
	isUni := flags&shllinkFlagIsUnicode != 0
	for _, flag := range []uint32{
		shllinkFlagName,
		shllinkFlagRelativePath,
		shllinkFlagWorkingDir,
		shllinkFlagArguments,
		shllinkFlagIconLocation,
	} {
		if flags&flag == 0 {
			continue
		}
		if pos+2 > len(raw) {
			break
		}
		cnt := int(binary.LittleEndian.Uint16(raw[pos : pos+2]))
		pos += 2
		byteLen := cnt
		if isUni {
			byteLen *= 2
		}
		if pos+byteLen > len(raw) {
			break
		}
		if flag == shllinkFlagRelativePath && relTarget == "" {
			if isUni {
				relTarget = decodeUTF16LE(raw[pos : pos+byteLen])
			} else {
				relTarget = string(raw[pos : pos+byteLen])
			}
		}
		pos += byteLen
	}

	var envTarget string
	for pos+8 <= len(raw) {
		blkSize := int(binary.LittleEndian.Uint32(raw[pos : pos+4]))
		if blkSize < 4 || pos+blkSize > len(raw) {
			break
		}
		blkSig := binary.LittleEndian.Uint32(raw[pos+4 : pos+8])
		if blkSig == shllinkExtraEnvBlockSig && blkSize >= 788 {
			envTarget = readNullTerminatedUTF16LE(raw[pos+268 : pos+788])
			if envTarget == "" {
				envTarget = readNullTerminatedASCII(raw[pos+8 : pos+268])
			}
		}
		pos += blkSize
	}

	if envTarget != "" {
		expanded := expandWindowsEnvVars(envTarget)
		if !strings.Contains(expanded, "%") {
			return expanded
		}
	}
	if localTarget != "" {
		return localTarget
	}
	if relTarget != "" && baseDir != "" {
		return filepath.Clean(filepath.Join(baseDir, relTarget))
	}
	return envTarget
}

func joinLinkInfoPath(base, suffix string) string {
	b := strings.TrimSpace(base)
	s := strings.TrimSpace(suffix)
	if b == "" {
		return s
	}
	if s == "" {
		return b
	}
	return filepath.Join(b, s)
}

func readNullTerminatedUTF16LE(b []byte) string {
	n := len(b) - (len(b) % 2)
	u16 := make([]uint16, 0, n/2)
	for i := 0; i+1 < n; i += 2 {
		v := binary.LittleEndian.Uint16(b[i : i+2])
		if v == 0 {
			break
		}
		u16 = append(u16, v)
	}
	return string(utf16.Decode(u16))
}

func decodeUTF16LE(b []byte) string {
	n := len(b) - (len(b) % 2)
	u16 := make([]uint16, n/2)
	for i := 0; i < len(u16); i++ {
		u16[i] = binary.LittleEndian.Uint16(b[i*2 : i*2+2])
	}
	return string(utf16.Decode(u16))
}

func readNullTerminatedASCII(b []byte) string {
	if idx := bytes.IndexByte(b, 0); idx >= 0 {
		return string(b[:idx])
	}
	return string(b)
}
