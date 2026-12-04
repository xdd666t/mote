package aihub

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"mote/backend/internal/core/persistence"
)

type SwitchDiffPreview struct {
	Target        string `json:"target"`
	ConfigPath    string `json:"configPath"`
	AccountName   string `json:"accountName"`
	BeforeContent string `json:"beforeContent"`
	AfterContent  string `json:"afterContent"`
	Changed       bool   `json:"changed"`
}

type RawConfigPayload struct {
	Target     string `json:"target"`
	ConfigPath string `json:"configPath"`
	Exists     bool   `json:"exists"`
	Content    string `json:"content"`
}

// PreviewSwitchDiff 在真正写盘前精确模拟目标配置变更，返回修改前后完整内容供前端红绿 Diff 预览。
func (r *Runtime) PreviewSwitchDiff(accountID string) (SwitchDiffPreview, error) {
	r.mu.RLock()
	var acc *AccountProfile
	for i := range r.state.Accounts {
		if r.state.Accounts[i].ID == accountID {
			cp := r.state.Accounts[i]
			acc = &cp
			break
		}
	}
	mcps := make([]MCPServerSpec, len(r.state.MCPServers))
	copy(mcps, r.state.MCPServers)
	r.mu.RUnlock()

	if acc == nil {
		return SwitchDiffPreview{}, fmt.Errorf("未找到账号档案: %s", accountID)
	}
	_, cfgPath, err := r.resolveCLIConfigPath(acc.Target)
	if err != nil {
		return SwitchDiffPreview{}, err
	}

	beforeBytes, _ := os.ReadFile(cfgPath)
	beforeText := string(beforeBytes)

	maskedKey := acc.APIKeyMasked
	if maskedKey == "" && acc.APIKeySealed != "" {
		maskedKey = "<保持加密密钥>"
	}

	var afterText string
	switch acc.Target {
	case "claude":
		afterText, err = simulateClaudeJSON(beforeBytes, acc.BaseURL, maskedKey, acc.Model, acc.ExtraEnv, mcps)
	case "codex":
		afterText = PatchCodexTOML(beforeText, acc.BaseURL, acc.Model, mcps)
	case "gemini":
		afterText, err = simulateGeminiJSON(beforeBytes, acc.BaseURL, maskedKey, acc.Model, acc.ExtraEnv, mcps)
	case "opencode":
		afterText, err = simulateOpenCodeJSON(beforeBytes, acc.BaseURL, maskedKey, acc.Model, mcps)
	default:
		return SwitchDiffPreview{}, fmt.Errorf("目标 %s 不支持配置写盘", acc.Target)
	}
	if err != nil {
		return SwitchDiffPreview{}, err
	}

	return SwitchDiffPreview{
		Target:        acc.Target,
		ConfigPath:    cfgPath,
		AccountName:   acc.Name,
		BeforeContent: beforeText,
		AfterContent:  afterText,
		Changed:       beforeText != afterText,
	}, nil
}

func simulateClaudeJSON(before []byte, baseURL, apiKey, model string, extraEnv map[string]string, mcps []MCPServerSpec) (string, error) {
	doc := make(map[string]any)
	if len(before) > 0 {
		_ = json.Unmarshal(before, &doc)
	}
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
	if mcps != nil {
		doc["mcpServers"] = buildMCPJSONMap("claude", mcps)
	}
	enc, err := json.MarshalIndent(doc, "", "  ")
	return string(enc) + "\n", err
}

func simulateGeminiJSON(before []byte, baseURL, apiKey, model string, extraEnv map[string]string, mcps []MCPServerSpec) (string, error) {
	doc := make(map[string]any)
	if len(before) > 0 {
		_ = json.Unmarshal(before, &doc)
	}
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
	if mcps != nil {
		doc["mcpServers"] = buildMCPJSONMap("gemini", mcps)
	}
	enc, err := json.MarshalIndent(doc, "", "  ")
	return string(enc) + "\n", err
}

func simulateOpenCodeJSON(before []byte, baseURL, apiKey, model string, mcps []MCPServerSpec) (string, error) {
	doc := make(map[string]any)
	if len(before) > 0 {
		_ = json.Unmarshal(before, &doc)
	}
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
	prov["active"] = map[string]any{"npm": "@ai-sdk/openai-compatible", "name": "Active Provider", "options": opts}
	doc["provider"] = prov
	if mcps != nil {
		doc["mcp"] = buildMCPJSONMap("opencode", mcps)
	}
	enc, err := json.MarshalIndent(doc, "", "  ")
	return string(enc) + "\n", err
}

func (r *Runtime) ReadRawCLIConfig(target string) (RawConfigPayload, error) {
	_, cfgPath, err := r.resolveCLIConfigPath(strings.ToLower(strings.TrimSpace(target)))
	if err != nil {
		return RawConfigPayload{}, err
	}
	raw, readErr := os.ReadFile(cfgPath)
	if readErr != nil {
		if os.IsNotExist(readErr) {
			return RawConfigPayload{Target: target, ConfigPath: cfgPath, Exists: false, Content: ""}, nil
		}
		return RawConfigPayload{}, readErr
	}
	return RawConfigPayload{Target: target, ConfigPath: cfgPath, Exists: true, Content: string(raw)}, nil
}

func (r *Runtime) SaveRawCLIConfig(ctx context.Context, target, content string) (HubSnapshot, error) {
	t := strings.ToLower(strings.TrimSpace(target))
	_, cfgPath, err := r.resolveCLIConfigPath(t)
	if err != nil {
		return r.Snapshot(), err
	}
	if t != "codex" {
		var js any
		if jsonErr := json.Unmarshal([]byte(content), &js); jsonErr != nil {
			return r.Snapshot(), fmt.Errorf("JSON 语法校验未通过，拒绝写盘: %w", jsonErr)
		}
	}
	snapRec, _ := r.backupFileBeforeWrite(t, cfgPath, "手动编辑原始配置文件前自动快照")
	if err := persistence.AtomicWriteFile(cfgPath, []byte(content), 0o600); err != nil {
		return r.Snapshot(), err
	}
	if snapRec != nil {
		r.mu.Lock()
		r.state.Snapshots = append([]ConfigSnapshotRecord{*snapRec}, r.state.Snapshots...)
		if len(r.state.Snapshots) > maxSnapshots {
			r.state.Snapshots = r.state.Snapshots[:maxSnapshots]
		}
		_ = r.saveStateLocked(ctx)
		r.mu.Unlock()
	}
	snap := r.Snapshot()
	r.broadcastSnapshot()
	return snap, nil
}
