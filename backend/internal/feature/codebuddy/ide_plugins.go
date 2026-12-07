package codebuddy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/persistence"
)

const (
	codebuddyExtSecretKey    = "Tencent-Cloud.coding-copilot.new.accessToken"
	codebuddyExtPayloadID    = "Tencent-Cloud.coding-copilot"
	jetbrainsPluginDirPrefix = "coding-copilot"
	jetbrainsSecretRelPath   = "options/secret-storage.xml"
)

var jetbrainsProductPrefixes = []string{"IntelliJIdea", "IdeaIC", "PyCharm", "PyCharmCE"}

type JetBrainsTarget struct {
	Name            string `json:"name"`
	ConfigDir       string `json:"configDir"`
	PluginInstalled bool   `json:"pluginInstalled"`
}

type LinkageStatus struct {
	CLIAvailable     bool              `json:"cliAvailable"`
	CLIBinaryPath    string            `json:"cliBinaryPath,omitempty"`
	CLIAuthPath      string            `json:"cliAuthPath"`
	CLIAuthExists    bool              `json:"cliAuthExists"`
	VSCodeDetected   bool              `json:"vscodeDetected"`
	VSCodeDBPath     string            `json:"vscodeDbPath,omitempty"`
	JetBrainsTargets []JetBrainsTarget `json:"jetbrainsTargets"`
}

type xmlSecretEntry struct {
	Key   string
	Value string
}

// buildExtSessionJSON 构造 VS Code 与 JetBrains CodeBuddy 扩展共用会话 JSON（merge 保留扩展私有键）。
func buildExtSessionJSON(acc spi.StoredAccount, pl Payload, creds Credentials, existingRaw string) string {
	root := map[string]any{}
	if strings.TrimSpace(existingRaw) != "" {
		var parsed map[string]any
		if json.Unmarshal([]byte(existingRaw), &parsed) == nil && parsed != nil {
			root = parsed
		}
	}

	authMap := map[string]any{}
	if prevAuth, ok := root["auth"].(map[string]any); ok && prevAuth != nil {
		for k, v := range prevAuth {
			authMap[k] = v
		}
	}

	domain := spi.NonEmptyOr(strings.TrimSpace(pl.Domain), defaultDomainForPartition(pl.Partition))
	tokenType := spi.NonEmptyOr(strings.TrimSpace(pl.TokenType), "Bearer")
	nowMs := time.Now().UnixMilli()
	expiresAt := pl.ExpiresAt
	combined := creds.AccessToken
	if pl.UID != "" {
		combined = pl.UID + "+" + creds.AccessToken
	}

	accountObj := buildUnifiedAccountObj(acc, pl)
	authMap["accessToken"] = creds.AccessToken
	authMap["refreshToken"] = creds.RefreshToken
	authMap["tokenType"] = tokenType
	authMap["domain"] = domain
	authMap["expiresAt"] = expiresAt
	authMap["expiresIn"] = remainingSecs(expiresAt, nowMs)
	authMap["refreshExpiresIn"] = int64(0)
	setDefaultField(authMap, "refreshExpiresAt", int64(0))
	authMap["lastRefreshTime"] = nowMs

	root["id"] = codebuddyExtPayloadID
	root["token"] = creds.AccessToken
	root["refreshToken"] = creds.RefreshToken
	root["expiresAt"] = expiresAt
	root["domain"] = domain
	root["accessToken"] = combined
	root["converted"] = true
	root["account"] = accountObj
	root["auth"] = authMap
	root["accounts"] = []any{accountObj}

	b, _ := json.Marshal(root)
	return string(b)
}

func (p *Plugin) vscodeDataRoot() string {
	if p.svc.Host == nil {
		return ""
	}
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(p.svc.Host.HomeDir(), "Library", "Application Support", "Code")
	case "linux":
		return filepath.Join(p.svc.Host.HomeDir(), ".config", "Code")
	default:
		return filepath.Join(p.svc.Host.AppDataDir(), "Code")
	}
}

func (p *Plugin) injectVSCodeExtension(acc spi.StoredAccount, pl Payload, creds Credentials) (string, error) {
	if strings.TrimSpace(creds.AccessToken) == "" {
		return "", errors.New("账号缺少 Access Token，无法注入 VS Code CodeBuddy 扩展")
	}
	root := p.vscodeDataRoot()
	dbPath := hostenv.VSCodeStateDBPath(root)
	if !hostenv.FileExistsRegular(dbPath) {
		return "", fmt.Errorf("未检测到本机 VS Code 数据库 (%s)", dbPath)
	}
	existing, _, _ := hostenv.ReadVSCodeSecretStorage(root, codebuddySecretExtID, codebuddyExtSecretKey)
	payload := buildExtSessionJSON(acc, pl, creds, existing)
	if err := hostenv.WriteVSCodeSecretStorage(root, codebuddySecretExtID, codebuddyExtSecretKey, payload); err != nil {
		return "", fmt.Errorf("加密写入 VS Code CodeBuddy 扩展会话失败: %w", err)
	}
	return dbPath, nil
}

// --- JetBrains IDE (IntelliJ IDEA / PyCharm) options/secret-storage.xml 注入 ---

func (p *Plugin) jetbrainsRoots() (configRoot string, linuxPluginRoot string) {
	if p.svc.Host == nil {
		return "", ""
	}
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(p.svc.Host.HomeDir(), "Library", "Application Support", "JetBrains"), ""
	case "windows":
		return filepath.Join(p.svc.Host.AppDataDir(), "JetBrains"), ""
	default:
		return filepath.Join(p.svc.Host.HomeDir(), ".config", "JetBrains"),
			filepath.Join(p.svc.Host.HomeDir(), ".local", "share", "JetBrains")
	}
}

func isSupportedJetBrainsConfigDirName(name string) bool {
	for _, prefix := range jetbrainsProductPrefixes {
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		suffix := strings.TrimPrefix(name, prefix)
		if suffix == "" {
			continue
		}
		valid := true
		for i := 0; i < len(suffix); i++ {
			ch := suffix[i]
			if !((ch >= '0' && ch <= '9') || ch == '.') {
				valid = false
				break
			}
		}
		if valid {
			return true
		}
	}
	return false
}

func isPathWithin(baseCanon, childCanon string) bool {
	rel, err := filepath.Rel(baseCanon, childCanon)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func hasJetBrainsCodeBuddyPlugin(pluginsDir string) bool {
	pluginsCanon, err := filepath.EvalSymlinks(pluginsDir)
	if err != nil {
		return false
	}
	entries, err := os.ReadDir(pluginsCanon)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), jetbrainsPluginDirPrefix) {
			continue
		}
		full := filepath.Join(pluginsCanon, entry.Name())
		canon, cErr := filepath.EvalSymlinks(full)
		if cErr != nil || !isPathWithin(pluginsCanon, canon) {
			continue
		}
		if info, sErr := os.Stat(canon); sErr == nil && info.IsDir() {
			return true
		}
	}
	return false
}

func listJetBrainsTargetsIn(configRoot, linuxPluginRoot string) []JetBrainsTarget {
	if strings.TrimSpace(configRoot) == "" {
		return []JetBrainsTarget{}
	}
	rootCanon, err := filepath.EvalSymlinks(configRoot)
	if err != nil {
		return []JetBrainsTarget{}
	}
	entries, err := os.ReadDir(rootCanon)
	if err != nil {
		return []JetBrainsTarget{}
	}
	targets := make([]JetBrainsTarget, 0, len(entries))
	for _, entry := range entries {
		full := filepath.Join(rootCanon, entry.Name())
		info, sErr := os.Stat(full)
		if sErr != nil || !info.IsDir() {
			continue
		}
		canon, cErr := filepath.EvalSymlinks(full)
		if cErr != nil || !isPathWithin(rootCanon, canon) {
			continue
		}
		name := filepath.Base(canon)
		if !isSupportedJetBrainsConfigDirName(name) {
			continue
		}
		installed := hasJetBrainsCodeBuddyPlugin(filepath.Join(canon, "plugins"))
		if !installed && linuxPluginRoot != "" {
			installed = hasJetBrainsCodeBuddyPlugin(filepath.Join(linuxPluginRoot, name))
		}
		targets = append(targets, JetBrainsTarget{
			Name:            name,
			ConfigDir:       canon,
			PluginInstalled: installed,
		})
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].Name < targets[j].Name })
	return targets
}

func xmlEscapeAttr(val string) string {
	var b strings.Builder
	b.Grow(len(val) + 16)
	for _, r := range val {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		case '\'':
			b.WriteString("&apos;")
		case '\n':
			b.WriteString("&#10;")
		case '\r':
			b.WriteString("&#13;")
		case '\t':
			b.WriteString("&#9;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func xmlUnescapeAttr(val string) string {
	if !strings.ContainsRune(val, '&') {
		return val
	}
	var b strings.Builder
	b.Grow(len(val))
	for i := 0; i < len(val); {
		if val[i] != '&' {
			b.WriteByte(val[i])
			i++
			continue
		}
		limit := i + 12
		if limit > len(val) {
			limit = len(val)
		}
		semi := strings.IndexByte(val[i+1:limit], ';')
		if semi < 0 {
			b.WriteByte('&')
			i++
			continue
		}
		entity := val[i+1 : i+1+semi]
		decoded, ok := decodeXMLEntity(entity)
		if ok {
			b.WriteRune(decoded)
			i += semi + 2
		} else {
			b.WriteByte('&')
			i++
		}
	}
	return b.String()
}

func decodeXMLEntity(entity string) (rune, bool) {
	switch entity {
	case "amp":
		return '&', true
	case "lt":
		return '<', true
	case "gt":
		return '>', true
	case "quot":
		return '"', true
	case "apos":
		return '\'', true
	}
	if strings.HasPrefix(entity, "#x") || strings.HasPrefix(entity, "#X") {
		n, err := strconv.ParseUint(entity[2:], 16, 32)
		if err == nil && n > 0 {
			return rune(n), true
		}
		return 0, false
	}
	if strings.HasPrefix(entity, "#") {
		n, err := strconv.ParseUint(entity[1:], 10, 32)
		if err == nil && n > 0 {
			return rune(n), true
		}
	}
	return 0, false
}

func extractEntryAttr(fragment, attr string) (string, bool) {
	needle := " " + attr + `="`
	idx := strings.Index(fragment, needle)
	if idx < 0 {
		return "", false
	}
	rest := fragment[idx+len(needle):]
	end := strings.IndexByte(rest, '"')
	if end < 0 {
		return "", false
	}
	return xmlUnescapeAttr(rest[:end]), true
}

func parseJetBrainsSecretEntries(content string) []xmlSecretEntry {
	var entries []xmlSecretEntry
	rest := content
	for {
		pos := strings.Index(rest, "<Entry ")
		if pos < 0 {
			break
		}
		rest = rest[pos:]
		end := strings.Index(rest, "/>")
		if end < 0 {
			break
		}
		frag := rest[:end+2]
		if k, okK := extractEntryAttr(frag, "key"); okK {
			if v, okV := extractEntryAttr(frag, "value"); okV {
				entries = append(entries, xmlSecretEntry{Key: k, Value: v})
			}
		}
		rest = rest[end+2:]
	}
	return entries
}

func serializeJetBrainsSecretEntries(entries []xmlSecretEntry) string {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<application>\n  <component name=\"SecretStorage\">\n    <Scores>\n")
	for _, e := range entries {
		b.WriteString("      <Entry key=\"")
		b.WriteString(xmlEscapeAttr(e.Key))
		b.WriteString("\" value=\"")
		b.WriteString(xmlEscapeAttr(e.Value))
		b.WriteString("\" />\n")
	}
	b.WriteString("    </Scores>\n  </component>\n</application>\n")
	return b.String()
}

func readJetBrainsSecret(configDir string) (string, bool, error) {
	secretPath := filepath.Join(configDir, filepath.FromSlash(jetbrainsSecretRelPath))
	raw, err := os.ReadFile(secretPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil
		}
		return "", false, err
	}
	for _, e := range parseJetBrainsSecretEntries(string(raw)) {
		if e.Key == codebuddyExtSecretKey {
			return e.Value, true, nil
		}
	}
	return "", false, nil
}

func writeJetBrainsSecret(configDir, value string) (string, error) {
	configCanon, err := filepath.EvalSymlinks(configDir)
	if err != nil {
		return "", fmt.Errorf("无法解析 JetBrains 配置目录 (%s): %w", configDir, err)
	}
	secretPath := filepath.Join(configCanon, filepath.FromSlash(jetbrainsSecretRelPath))
	parentDir := filepath.Dir(secretPath)
	if _, sErr := os.Stat(parentDir); sErr == nil {
		parentCanon, cErr := filepath.EvalSymlinks(parentDir)
		if cErr != nil || !isPathWithin(configCanon, parentCanon) {
			return "", fmt.Errorf("JetBrains options 目录存在越界符号链接，已拒绝写入: %s", parentDir)
		}
	}

	var entries []xmlSecretEntry
	if raw, rErr := os.ReadFile(secretPath); rErr == nil {
		content := string(raw)
		parsed := parseJetBrainsSecretEntries(content)
		declared := strings.Count(content, "<Entry ")
		if len(parsed) != declared {
			return "", fmt.Errorf("secret-storage.xml 声明 %d 条 Entry 但仅解析出 %d 条，已拒绝覆盖以保护其他插件凭据", declared, len(parsed))
		}
		entries = parsed
	} else if !errors.Is(rErr, os.ErrNotExist) {
		return "", fmt.Errorf("读取 JetBrains secret-storage.xml 失败: %w", rErr)
	}

	replaced := false
	for i := range entries {
		if entries[i].Key == codebuddyExtSecretKey {
			entries[i].Value = value
			replaced = true
			break
		}
	}
	if !replaced {
		entries = append(entries, xmlSecretEntry{Key: codebuddyExtSecretKey, Value: value})
	}

	if err := persistence.AtomicWriteFile(secretPath, []byte(serializeJetBrainsSecretEntries(entries)), 0o600); err != nil {
		return "", fmt.Errorf("写入 JetBrains secret-storage.xml 失败: %w", err)
	}
	return secretPath, nil
}

func (p *Plugin) injectJetBrainsPlugins(acc spi.StoredAccount, pl Payload, creds Credentials) ([]string, error) {
	if strings.TrimSpace(creds.AccessToken) == "" {
		return nil, errors.New("账号缺少 Access Token，无法注入 JetBrains 插件")
	}
	cfgRoot, linuxPlugRoot := p.jetbrainsRoots()
	targets := listJetBrainsTargetsIn(cfgRoot, linuxPlugRoot)
	var written []string
	var errs []string
	for _, t := range targets {
		if !t.PluginInstalled {
			continue
		}
		existing, _, rErr := readJetBrainsSecret(t.ConfigDir)
		if rErr != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", t.Name, rErr))
			continue
		}
		payload := buildExtSessionJSON(acc, pl, creds, existing)
		if path, wErr := writeJetBrainsSecret(t.ConfigDir, payload); wErr != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", t.Name, wErr))
		} else {
			written = append(written, path)
		}
	}
	if len(errs) > 0 {
		return written, errors.New(strings.Join(errs, "; "))
	}
	return written, nil
}

func (p *Plugin) GetLinkageStatus(ctx context.Context) LinkageStatus {
	var custom map[string]string
	if p.svc.Store != nil {
		custom = p.svc.Store.GetGlobalSettings(ctx).CustomClientPaths
	}
	cliBin := p.detectCLIBinary(custom)
	cliAuth := p.cliAuthFilePath()
	vsDB := hostenv.VSCodeStateDBPath(p.vscodeDataRoot())
	cfgRoot, linuxPlugRoot := p.jetbrainsRoots()
	return LinkageStatus{
		CLIAvailable:     cliBin != "",
		CLIBinaryPath:    cliBin,
		CLIAuthPath:      cliAuth,
		CLIAuthExists:    cliAuth != "" && hostenv.FileExistsRegular(cliAuth),
		VSCodeDetected:   vsDB != "" && hostenv.FileExistsRegular(vsDB),
		VSCodeDBPath:     vsDB,
		JetBrainsTargets: listJetBrainsTargetsIn(cfgRoot, linuxPlugRoot),
	}
}
