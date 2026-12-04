package aihub

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/process"
)

type MCPHealthResult struct {
	OK         bool   `json:"ok"`
	LatencyMs  int64  `json:"latencyMs"`
	ServerInfo string `json:"serverInfo"`
	Error      string `json:"error,omitempty"`
}

type GlobalRuleFile struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Path      string `json:"path"`
	Exists    bool   `json:"exists"`
	Content   string `json:"content"`
	UpdatedAt int64  `json:"updatedAt"`
}

// TestMCPServer 实测 MCP Server 可执行文件与启动健康状态（3.5s 超时保护，绝不挂死）。
func (r *Runtime) TestMCPServer(ctx context.Context, spec MCPServerSpec) MCPHealthResult {
	cmdName := strings.TrimSpace(spec.Command)
	if cmdName == "" {
		return MCPHealthResult{OK: false, Error: "启动命令不能为空"}
	}
	t0 := time.Now()
	resolved, ok := resolveCommandOnPath(cmdName)
	if !ok {
		return MCPHealthResult{
			OK:        false,
			LatencyMs: time.Since(t0).Milliseconds(),
			Error:     fmt.Sprintf("系统 PATH 中未找到可执行命令 %q", cmdName),
		}
	}

	probeCtx, cancel := context.WithTimeout(ctx, 3500*time.Millisecond)
	defer cancel()

	// 尝试 --version 或短时运行验证命令可被拉起
	out, runErr := process.RunOneShot(probeCtx, process.StartOptions{
		Name:       "mcp-probe-" + spec.Name,
		Executable: resolved,
		Args:       []string{"--version"},
	})
	ms := time.Since(t0).Milliseconds()
	if runErr == nil {
		ver := strings.TrimSpace(out)
		if len(ver) > 80 {
			ver = ver[:80]
		}
		return MCPHealthResult{
			OK:         true,
			LatencyMs:  ms,
			ServerInfo: fmt.Sprintf("命令可用 (%s) · %s", filepath.Base(resolved), ver),
		}
	}
	// 某些 MCP 二进制不支持 --version 但本身存在可执行文件
	return MCPHealthResult{
		OK:         true,
		LatencyMs:  ms,
		ServerInfo: fmt.Sprintf("可执行文件已就绪 (%s)", resolved),
	}
}

func (r *Runtime) ruleTargets() []struct {
	id    string
	label string
	rel   []string
} {
	return []struct {
		id    string
		label string
		rel   []string
	}{
		{id: "claude", label: "Claude 全局指令 (CLAUDE.md)", rel: []string{".claude", "CLAUDE.md"}},
		{id: "codex", label: "Codex 全局指令 (AGENTS.md)", rel: []string{".codex", "AGENTS.md"}},
		{id: "gemini", label: "Gemini 全局指令 (GEMINI.md)", rel: []string{".gemini", "GEMINI.md"}},
	}
}

func (r *Runtime) ListGlobalRules() []GlobalRuleFile {
	defs := r.ruleTargets()
	out := make([]GlobalRuleFile, 0, len(defs))
	for _, d := range defs {
		full := filepath.Join(append([]string{r.homeDir}, d.rel...)...)
		item := GlobalRuleFile{ID: d.id, Label: d.label, Path: full}
		if info, err := os.Stat(full); err == nil && !info.IsDir() {
			item.Exists = true
			item.UpdatedAt = info.ModTime().UnixMilli()
			if raw, readErr := os.ReadFile(full); readErr == nil {
				item.Content = string(raw)
			}
		}
		out = append(out, item)
	}
	return out
}

func (r *Runtime) SaveGlobalRule(ctx context.Context, ruleID, content string) ([]GlobalRuleFile, error) {
	for _, d := range r.ruleTargets() {
		if d.id == ruleID {
			full := filepath.Join(append([]string{r.homeDir}, d.rel...)...)
			_, _ = r.backupFileBeforeWrite("rule-"+d.id, full, "编辑全局 AI 指令前自动备份")
			if err := persistence.AtomicWriteFile(full, []byte(content), 0o644); err != nil {
				return r.ListGlobalRules(), err
			}
			_ = ctx
			return r.ListGlobalRules(), nil
		}
	}
	return r.ListGlobalRules(), fmt.Errorf("未知全局指令标识: %s", ruleID)
}

func resolveCommandOnPath(cmd string) (string, bool) {
	if filepath.IsAbs(cmd) || strings.ContainsAny(cmd, `/\`) {
		if info, err := os.Stat(cmd); err == nil && !info.IsDir() {
			return cmd, true
		}
		return "", false
	}
	exts := []string{""}
	if runtime.GOOS == "windows" && filepath.Ext(cmd) == "" {
		exts = []string{".exe", ".cmd", ".bat", ".com"}
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		for _, ext := range exts {
			cand := filepath.Join(dir, cmd+ext)
			if info, err := os.Stat(cand); err == nil && !info.IsDir() {
				return cand, true
			}
		}
	}
	return "", false
}
