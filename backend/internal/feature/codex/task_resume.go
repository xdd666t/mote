package codex

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/process"
)

const (
	codexActiveSessionWindowMs = 15 * 60 * 1000
	codexResumeHeadReadBytes   = 64 * 1024
	codexResumeTailReadBytes   = 128 * 1024
	codexResumeSummaryMaxRunes = 420
)

// TaskResumeRunnerFunc 允许单测注入无副作用的续跑执行桩（生产环境走官方 codex CLI）。
type TaskResumeRunnerFunc func(ctx context.Context, binary string, args []string, workDir string, detached bool) (string, error)

// CaptureActiveTaskContext 在自动切号前快速定位最近 15 分钟内仍活跃且未完结的 Codex 本地会话。
func (p *Plugin) CaptureActiveTaskContext(_ context.Context, nowMs int64) (*spi.TaskResumeContext, bool) {
	if p == nil || p.svc.Host == nil {
		return nil, false
	}
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	sessionsDir := filepath.Join(p.svc.Host.HomeDir(), ".codex", "sessions")
	newestPath := ""
	newestModMs := int64(0)
	_ = filepath.WalkDir(sessionsDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() {
			return nil
		}
		name := strings.ToLower(d.Name())
		if !strings.HasPrefix(name, "rollout-") || !strings.HasSuffix(name, ".jsonl") {
			return nil
		}
		info, iErr := d.Info()
		if iErr != nil {
			return nil
		}
		modMs := info.ModTime().UnixMilli()
		if nowMs-modMs > codexActiveSessionWindowMs {
			return nil
		}
		if modMs > newestModMs {
			newestModMs = modMs
			newestPath = path
		}
		return nil
	})
	if newestPath == "" {
		return nil, false
	}
	ctxData, ok := parseCodexRolloutForResume(newestPath, newestModMs)
	if !ok {
		return nil, false
	}
	return ctxData, true
}

func parseCodexRolloutForResume(path string, modMs int64) (*spi.TaskResumeContext, bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.Size() <= 0 {
		return nil, false
	}

	res := &spi.TaskResumeContext{ActiveAtMs: modMs}
	parseChunk := func(raw []byte, isTail bool) (completed bool) {
		sc := bufio.NewScanner(strings.NewReader(string(raw)))
		sc.Buffer(make([]byte, 0, 64*1024), 2*1024*1024)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || !strings.HasPrefix(line, "{") {
				continue
			}
			var row struct {
				Type    string `json:"type"`
				Payload struct {
					ID            string `json:"id"`
					SessionID     string `json:"session_id"`
					Cwd           string `json:"cwd"`
					Workspace     string `json:"workspace"`
					AccountScoped bool   `json:"account_scoped"`
					Type          string `json:"type"`
					Message       string `json:"message"`
					Error         string `json:"error"`
					Reason        string `json:"reason"`
				} `json:"payload"`
			}
			if json.Unmarshal([]byte(line), &row) != nil {
				continue
			}
			switch row.Type {
			case "session_meta":
				if id := spi.NonEmptyOr(row.Payload.ID, row.Payload.SessionID); id != "" {
					res.SessionID = id
				}
				if cwd := spi.NonEmptyOr(row.Payload.Cwd, row.Payload.Workspace); cwd != "" {
					res.WorkspaceDir = cwd
				}
				if row.Payload.AccountScoped {
					res.AccountScoped = true
				}
			case "event_msg":
				if !isTail {
					continue
				}
				switch row.Payload.Type {
				case "user_message":
					if m := strings.TrimSpace(row.Payload.Message); m != "" {
						res.LastUserGoal = truncateRunes(m, codexResumeSummaryMaxRunes)
						completed = false
					}
				case "agent_message":
					if m := strings.TrimSpace(row.Payload.Message); m != "" {
						res.LastProgress = truncateRunes(m, codexResumeSummaryMaxRunes)
					}
				case "error", "turn_aborted":
					msg := spi.NonEmptyOr(row.Payload.Message, spi.NonEmptyOr(row.Payload.Error, row.Payload.Reason))
					if msg != "" {
						res.InterruptedHint = truncateRunes(msg, 220)
					}
					completed = false
				case "task_complete":
					completed = true
				}
			}
		}
		return completed
	}

	headSize := min(st.Size(), int64(codexResumeHeadReadBytes))
	headBuf := make([]byte, headSize)
	if n, _ := f.ReadAt(headBuf, 0); n > 0 {
		parseChunk(headBuf[:n], st.Size() <= codexResumeTailReadBytes)
	}
	completed := false
	if st.Size() > codexResumeTailReadBytes {
		tailOff := st.Size() - codexResumeTailReadBytes
		tailBuf := make([]byte, codexResumeTailReadBytes)
		if n, rErr := f.ReadAt(tailBuf, tailOff); n > 0 && (rErr == nil || rErr == io.EOF) {
			chunk := tailBuf[:n]
			if nl := strings.IndexByte(string(chunk), '\n'); nl >= 0 && nl+1 < len(chunk) {
				chunk = chunk[nl+1:]
			}
			completed = parseChunk(chunk, true)
		}
	} else if st.Size() <= codexResumeTailReadBytes && headSize > 0 {
		completed = parseChunk(headBuf[:headSize], true)
	}

	if completed && res.InterruptedHint == "" {
		return nil, false
	}
	if res.SessionID == "" && res.WorkspaceDir == "" {
		return nil, false
	}
	return res, true
}

// ResumeInterruptedTask 在 Codex 自动切号完成后执行双模续跑：
// 1) 非隔离会话优先调用官方 `codex queue --thread <ID> --message <PROMPT> --resume`；
// 2) 跨账号隔离（account_scoped=true）或原会话续跑失败时，自动合成无损交接上下文并以 `codex exec` 在新号下接力续跑。
func (p *Plugin) ResumeInterruptedTask(ctx context.Context, prev *spi.TaskResumeContext, opts spi.TaskResumeOptions) spi.TaskResumeResult {
	nowMs := time.Now().UnixMilli()
	if prev == nil {
		return spi.TaskResumeResult{Attempted: false, Succeeded: true, Mode: "skipped", ExecutedAtMs: nowMs}
	}
	cli := p.DetectCodexCLI(ctx)
	if !cli.Available || strings.TrimSpace(cli.BinaryPath) == "" {
		return spi.TaskResumeResult{
			Attempted:    true,
			Succeeded:    false,
			Mode:         "failed",
			SessionID:    prev.SessionID,
			WorkspaceDir: prev.WorkspaceDir,
			Error:        "未检测到本机 Codex CLI，无法自动续跑中断任务",
			ExecutedAtMs: nowMs,
		}
	}

	mode := spi.NormalizeTaskResumeMode(opts.Mode)
	runner := p.runCodexResumeCommand
	if p.TaskResumeRunner != nil {
		runner = p.TaskResumeRunner
	}

	directPrompt := strings.TrimSpace(opts.Prompt)
	if directPrompt == "" {
		directPrompt = spi.DefaultTaskResumePrompt
	}

	tryDirect := mode == spi.TaskResumeModeDirectOnly ||
		(mode == spi.TaskResumeModeAuto && !prev.AccountScoped && strings.TrimSpace(prev.SessionID) != "")
	if tryDirect && strings.TrimSpace(prev.SessionID) != "" {
		args := []string{"queue", "--thread", prev.SessionID, "--message", directPrompt, "--resume"}
		out, err := runner(ctx, cli.BinaryPath, args, prev.WorkspaceDir, false)
		// 修复 B7：codex queue --resume 在续跑失败时仍返回退出码 0 并打印 warning，必须检查输出内容避免假成功。
		if err == nil && hasCodexResumeFailureWarning(out) {
			err = fmt.Errorf("codex queue 返回续跑告警: %s", truncateRunes(out, 160))
		}
		if err == nil {
			return spi.TaskResumeResult{
				Attempted:    true,
				Succeeded:    true,
				Mode:         "direct_resume",
				SessionID:    prev.SessionID,
				WorkspaceDir: prev.WorkspaceDir,
				Message:      fmt.Sprintf("已向原会话 %s 投递续跑指令并恢复执行", shortID(prev.SessionID)),
				ExecutedAtMs: time.Now().UnixMilli(),
			}
		} else if mode == spi.TaskResumeModeDirectOnly {
			return spi.TaskResumeResult{
				Attempted:    true,
				Succeeded:    false,
				Mode:         "failed",
				SessionID:    prev.SessionID,
				WorkspaceDir: prev.WorkspaceDir,
				Error:        "原会话续跑失败（可能因跨账号会话隔离受限）: " + err.Error(),
				ExecutedAtMs: time.Now().UnixMilli(),
			}
		}
	}

	gitSummary := ""
	if opts.IncludeGitStatus && strings.TrimSpace(prev.WorkspaceDir) != "" && p.TaskResumeRunner == nil {
		gitSummary = collectWorkspaceGitStatus(ctx, prev.WorkspaceDir)
	}
	handoffPrompt := spi.BuildTaskHandoffPrompt(prev, opts, gitSummary)
	args := []string{"exec"}
	if strings.TrimSpace(prev.WorkspaceDir) != "" {
		args = append(args, "--cd", prev.WorkspaceDir)
	}
	// 修复 B7：显式声明 workspace-write 沙盒，避免 codex exec 落入默认 read-only 沙盒导致续跑无法修改代码。
	args = append(args, "--sandbox", "workspace-write", handoffPrompt)
	detail, err := runner(ctx, cli.BinaryPath, args, prev.WorkspaceDir, true)
	if err != nil {
		return spi.TaskResumeResult{
			Attempted:    true,
			Succeeded:    false,
			Mode:         "failed",
			SessionID:    prev.SessionID,
			WorkspaceDir: prev.WorkspaceDir,
			Error:        "新账号无损交接续跑启动失败: " + err.Error(),
			ExecutedAtMs: time.Now().UnixMilli(),
		}
	}
	msg := "已在新账号下合成无损交接上下文并拉起续跑"
	if prev.AccountScoped {
		msg = "检测到跨账号会话隔离，已自动合成无损交接上下文并在新号无缝续跑"
	}
	if detail != "" {
		msg += "（" + detail + "）"
	}
	return spi.TaskResumeResult{
		Attempted:    true,
		Succeeded:    true,
		Mode:         "handoff_relay",
		SessionID:    prev.SessionID,
		WorkspaceDir: prev.WorkspaceDir,
		Message:      msg,
		ExecutedAtMs: time.Now().UnixMilli(),
	}
}

func (p *Plugin) runCodexResumeCommand(ctx context.Context, binary string, args []string, workDir string, detached bool) (string, error) {
	if detached {
		if p.svc.Host == nil || p.svc.Host.Launcher() == nil {
			return "", fmt.Errorf("缺少进程启动器")
		}
		pid, err := p.svc.Host.Launcher().LaunchDetachedWithEnv(binary, args, nil, workDir)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("PID=%d", pid), nil
	}
	runCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	res, err := process.RunCaptured(runCtx, process.CaptureOptions{
		Name: "codex-resume", Executable: binary, Args: args, WorkDir: workDir, MaxOutputBytes: 64 * 1024,
	})
	if err != nil {
		return "", err
	}
	combined := strings.TrimSpace(strings.TrimSpace(string(res.Stdout)) + "\n" + strings.TrimSpace(string(res.Stderr)))
	if res.ExitCode != 0 {
		msg := strings.TrimSpace(string(res.Stderr))
		if msg == "" {
			msg = strings.TrimSpace(string(res.Stdout))
		}
		return combined, fmt.Errorf("exit %d: %s", res.ExitCode, truncateRunes(msg, 180))
	}
	return combined, nil
}

func hasCodexResumeFailureWarning(out string) bool {
	low := strings.ToLower(strings.TrimSpace(out))
	if low == "" {
		return false
	}
	for _, kw := range []string{
		"warning:",
		"failed to resume",
		"could not resume",
		"cannot resume",
		"thread not found",
		"session not found",
		"unable to resume",
	} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

func collectWorkspaceGitStatus(ctx context.Context, dir string) string {
	gCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	res, err := process.RunCaptured(gCtx, process.CaptureOptions{
		Name: "git-status", Executable: "git", Args: []string{"status", "--short"}, WorkDir: dir, MaxOutputBytes: 8 * 1024,
	})
	if err != nil || res.ExitCode != 0 {
		return ""
	}
	return truncateRunes(strings.TrimSpace(string(res.Stdout)), 600)
}

func truncateRunes(s string, maxLen int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= maxLen {
		return string(r)
	}
	return string(r[:maxLen]) + "…"
}

func shortID(id string) string {
	if len(id) <= 12 {
		return id
	}
	return id[:12]
}
