package aihub

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"mote/backend/internal/core/persistence"
)

type cliTargetMeta struct {
	Target      string
	DisplayName string
	RelPath     []string
}

var supportedCLITargets = []cliTargetMeta{
	{Target: "claude", DisplayName: "Claude Code", RelPath: []string{".claude", "settings.json"}},
	{Target: "codex", DisplayName: "Codex CLI", RelPath: []string{".codex", "config.toml"}},
	{Target: "gemini", DisplayName: "Gemini CLI", RelPath: []string{".gemini", "settings.json"}},
	{Target: "opencode", DisplayName: "OpenCode", RelPath: []string{".config", "opencode", "opencode.json"}},
}

func (r *Runtime) resolveCLIConfigPath(target string) (cliTargetMeta, string, error) {
	for _, meta := range supportedCLITargets {
		if meta.Target == target {
			parts := append([]string{r.homeDir}, meta.RelPath...)
			return meta, filepath.Join(parts...), nil
		}
	}
	return cliTargetMeta{}, "", fmt.Errorf("不支持的 CLI 工具目标: %s", target)
}

// inspectCLITargets 真实扫描本机各 AI 编程工具配置文件状态。
func (r *Runtime) inspectCLITargets(activeMap map[string]string, nameByID map[string]string) []CLITargetStatus {
	out := make([]CLITargetStatus, 0, len(supportedCLITargets))
	for _, meta := range supportedCLITargets {
		cfgPath := filepath.Join(append([]string{r.homeDir}, meta.RelPath...)...)
		activeID := activeMap[meta.Target]
		status := CLITargetStatus{
			Target:          meta.Target,
			DisplayName:     meta.DisplayName,
			ConfigPath:      cfgPath,
			ActiveAccountID: activeID,
			ActiveName:      nameByID[activeID],
		}
		raw, err := os.ReadFile(cfgPath)
		if err != nil {
			out = append(out, status)
			continue
		}
		status.ConfigExists = true
		switch meta.Target {
		case "claude":
			status.CurrentBaseURL, status.CurrentModel, status.MCPCount = parseClaudeConfig(raw)
		case "codex":
			status.CurrentBaseURL, status.CurrentModel, status.MCPCount = parseCodexTOML(string(raw))
		case "gemini":
			status.CurrentBaseURL, status.CurrentModel, status.MCPCount = parseGeminiConfig(raw)
		case "opencode":
			status.CurrentBaseURL, status.CurrentModel, status.MCPCount = parseOpenCodeConfig(raw)
		}
		out = append(out, status)
	}
	return out
}

func parseClaudeConfig(raw []byte) (baseURL, model string, mcpCount int) {
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil {
		return "", "", 0
	}
	if envMap, ok := doc["env"].(map[string]any); ok {
		baseURL, _ = envMap["ANTHROPIC_BASE_URL"].(string)
		model, _ = envMap["ANTHROPIC_MODEL"].(string)
	}
	if mcpMap, ok := doc["mcpServers"].(map[string]any); ok {
		mcpCount = len(mcpMap)
	}
	return baseURL, model, mcpCount
}

var (
	tomlBaseURLRe = regexp.MustCompile(`(?m)^\s*base_url\s*=\s*"([^"]+)"`)
	tomlModelRe   = regexp.MustCompile(`(?m)^\s*model\s*=\s*"([^"]+)"`)
	tomlMCPRe     = regexp.MustCompile(`(?m)^\[mcp_servers\.[^\]]+\]`)
)

func parseCodexTOML(text string) (baseURL, model string, mcpCount int) {
	if m := tomlBaseURLRe.FindStringSubmatch(text); len(m) > 1 {
		baseURL = m[1]
	}
	if m := tomlModelRe.FindStringSubmatch(text); len(m) > 1 {
		model = m[1]
	}
	mcpCount = len(tomlMCPRe.FindAllStringIndex(text, -1))
	return baseURL, model, mcpCount
}

func parseGeminiConfig(raw []byte) (baseURL, model string, mcpCount int) {
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil {
		return "", "", 0
	}
	if envMap, ok := doc["env"].(map[string]any); ok {
		baseURL, _ = envMap["GOOGLE_GEMINI_BASE_URL"].(string)
		model, _ = envMap["GEMINI_MODEL"].(string)
	}
	if m, ok := doc["model"].(string); ok && model == "" {
		model = m
	}
	if mcpMap, ok := doc["mcpServers"].(map[string]any); ok {
		mcpCount = len(mcpMap)
	}
	return baseURL, model, mcpCount
}

func parseOpenCodeConfig(raw []byte) (baseURL, model string, mcpCount int) {
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil {
		return "", "", 0
	}
	if m, ok := doc["model"].(string); ok {
		model = m
	}
	if prov, ok := doc["provider"].(map[string]any); ok {
		for _, v := range prov {
			if pMap, ok := v.(map[string]any); ok {
				if opts, ok := pMap["options"].(map[string]any); ok {
					if u, ok := opts["baseURL"].(string); ok && u != "" {
						baseURL = u
						break
					}
				}
			}
		}
	}
	if mcpMap, ok := doc["mcp"].(map[string]any); ok {
		mcpCount = len(mcpMap)
	}
	return baseURL, model, mcpCount
}

func (r *Runtime) backupFileBeforeWrite(target, filePath, reason string) (*ConfigSnapshotRecord, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	now := time.Now()
	snapID := fmt.Sprintf("snap_%s_%d", target, now.UnixMilli())
	snapDir := filepath.Join(r.paths.BackupsDir, "aihub-snapshots", target)
	backupPath := filepath.Join(snapDir, fmt.Sprintf("%s-%s.bak", now.Format("20060102-150405"), filepath.Base(filePath)))
	if err = persistence.AtomicWriteFile(backupPath, raw, 0o600); err != nil {
		return nil, err
	}
	return &ConfigSnapshotRecord{
		ID:         snapID,
		Target:     target,
		FilePath:   filePath,
		BackupPath: backupPath,
		Reason:     reason,
		ByteSize:   int64(len(raw)),
		CreatedAt:  now.UnixMilli(),
	}, nil
}

func (r *Runtime) applyAccountToDisk(acc AccountProfile, plainKey string, mcpServers []MCPServerSpec) error {
	_, cfgPath, err := r.resolveCLIConfigPath(acc.Target)
	if err != nil {
		return err
	}
	// 若该账号档案是从磁盘原样捕获的快照（且无额外覆盖字段），直接原样恢复配置
	if acc.RawSnapshotPath != "" && acc.BaseURL == "" && plainKey == "" {
		raw, readErr := os.ReadFile(acc.RawSnapshotPath)
		if readErr == nil {
			return persistence.AtomicWriteFile(cfgPath, raw, 0o600)
		}
	}
	switch acc.Target {
	case "claude":
		return writeClaudeJSON(cfgPath, acc.BaseURL, plainKey, acc.Model, acc.ExtraEnv, mcpServers)
	case "codex":
		return writeCodexTOML(cfgPath, acc.BaseURL, plainKey, acc.Model, mcpServers)
	case "gemini":
		return writeGeminiJSON(cfgPath, acc.BaseURL, plainKey, acc.Model, acc.ExtraEnv, mcpServers)
	case "opencode":
		return writeOpenCodeJSON(cfgPath, acc.BaseURL, plainKey, acc.Model, mcpServers)
	default:
		return fmt.Errorf("目标 %s 不支持自动写盘（仅作为额度追踪档案）", acc.Target)
	}
}

func readJSONObjectOrEmpty(path string) map[string]any {
	doc := make(map[string]any)
	raw, err := os.ReadFile(path)
	if err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &doc)
	}
	return doc
}

func writeClaudeJSON(cfgPath, baseURL, apiKey, model string, extraEnv map[string]string, mcpServers []MCPServerSpec) error {
	doc := readJSONObjectOrEmpty(cfgPath)
	envMap, _ := doc["env"].(map[string]any)
	if envMap == nil {
		envMap = make(map[string]any)
	}
	if baseURL != "" {
		envMap["ANTHROPIC_BASE_URL"] = baseURL
	} else {
		delete(envMap, "ANTHROPIC_BASE_URL")
	}
	if apiKey != "" {
		envMap["ANTHROPIC_AUTH_TOKEN"] = apiKey
	}
	if model != "" {
		envMap["ANTHROPIC_MODEL"] = model
	}
	for k, v := range extraEnv {
		if strings.TrimSpace(k) != "" {
			envMap[k] = v
		}
	}
	doc["env"] = envMap
	if mcpServers != nil {
		doc["mcpServers"] = buildMCPJSONMap("claude", mcpServers)
	}
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return persistence.AtomicWriteFile(cfgPath, append(encoded, '\n'), 0o600)
}

func writeGeminiJSON(cfgPath, baseURL, apiKey, model string, extraEnv map[string]string, mcpServers []MCPServerSpec) error {
	doc := readJSONObjectOrEmpty(cfgPath)
	envMap, _ := doc["env"].(map[string]any)
	if envMap == nil {
		envMap = make(map[string]any)
	}
	if baseURL != "" {
		envMap["GOOGLE_GEMINI_BASE_URL"] = baseURL
	}
	if apiKey != "" {
		envMap["GEMINI_API_KEY"] = apiKey
	}
	if model != "" {
		envMap["GEMINI_MODEL"] = model
		doc["model"] = model
	}
	for k, v := range extraEnv {
		if strings.TrimSpace(k) != "" {
			envMap[k] = v
		}
	}
	doc["env"] = envMap
	if mcpServers != nil {
		doc["mcpServers"] = buildMCPJSONMap("gemini", mcpServers)
	}
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return persistence.AtomicWriteFile(cfgPath, append(encoded, '\n'), 0o600)
}

func writeOpenCodeJSON(cfgPath, baseURL, apiKey, model string, mcpServers []MCPServerSpec) error {
	doc := readJSONObjectOrEmpty(cfgPath)
	if model != "" {
		doc["model"] = model
	}
	prov, _ := doc["provider"].(map[string]any)
	if prov == nil {
		prov = make(map[string]any)
	}
	opts := map[string]any{}
	if baseURL != "" {
		opts["baseURL"] = baseURL
	}
	if apiKey != "" {
		opts["apiKey"] = apiKey
	}
	prov["active"] = map[string]any{
		"npm":     "@ai-sdk/openai-compatible",
		"name":    "Active Provider",
		"options": opts,
	}
	doc["provider"] = prov
	if mcpServers != nil {
		doc["mcp"] = buildMCPJSONMap("opencode", mcpServers)
	}
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return persistence.AtomicWriteFile(cfgPath, append(encoded, '\n'), 0o600)
}

func writeCodexTOML(cfgPath, baseURL, apiKey, model string, mcpServers []MCPServerSpec) error {
	var b strings.Builder
	b.WriteString("# Managed by Mote AI Switcher (automatic rollback snapshots enabled)\n")
	if model != "" {
		b.WriteString(fmt.Sprintf("model = %q\n", model))
	}
	if baseURL != "" {
		b.WriteString("model_provider = \"custom\"\n\n")
		b.WriteString("[model_providers.custom]\n")
		b.WriteString("name = \"Custom Provider\"\n")
		b.WriteString(fmt.Sprintf("base_url = %q\n", strings.TrimRight(baseURL, "/")))
		b.WriteString("wire_api = \"responses\"\n")
		b.WriteString("env_key = \"OPENAI_API_KEY\"\n")
	}

	for _, srv := range mcpServers {
		if !srv.Enabled || !targetIncluded(srv.Targets, "codex") {
			continue
		}
		b.WriteString(fmt.Sprintf("\n[mcp_servers.%s]\n", sanitizeTOMLKey(srv.Name)))
		b.WriteString(fmt.Sprintf("command = %q\n", srv.Command))
		if len(srv.Args) > 0 {
			quoted := make([]string, len(srv.Args))
			for i, a := range srv.Args {
				quoted[i] = fmt.Sprintf("%q", a)
			}
			b.WriteString(fmt.Sprintf("args = [%s]\n", strings.Join(quoted, ", ")))
		}
	}

	if err := persistence.AtomicWriteFile(cfgPath, []byte(b.String()), 0o600); err != nil {
		return err
	}
	if apiKey != "" {
		authPath := filepath.Join(filepath.Dir(cfgPath), "auth.json")
		authDoc := readJSONObjectOrEmpty(authPath)
		authDoc["OPENAI_API_KEY"] = apiKey
		if encoded, err := json.MarshalIndent(authDoc, "", "  "); err == nil {
			_ = persistence.AtomicWriteFile(authPath, append(encoded, '\n'), 0o600)
		}
	}
	return nil
}

func buildMCPJSONMap(target string, servers []MCPServerSpec) map[string]any {
	out := make(map[string]any)
	for _, s := range servers {
		if !s.Enabled || !targetIncluded(s.Targets, target) {
			continue
		}
		entry := map[string]any{"command": s.Command, "args": s.Args}
		if len(s.Env) > 0 {
			entry["env"] = s.Env
		}
		out[s.Name] = entry
	}
	return out
}

func targetIncluded(targets []string, target string) bool {
	for _, t := range targets {
		if strings.EqualFold(strings.TrimSpace(t), target) {
			return true
		}
	}
	return false
}

func sanitizeTOMLKey(name string) string {
	cleaned := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			return r
		}
		return '_'
	}, strings.TrimSpace(name))
	if cleaned == "" {
		return "server"
	}
	return cleaned
}
