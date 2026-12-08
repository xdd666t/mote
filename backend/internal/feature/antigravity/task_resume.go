package antigravity

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/process"
)

const agActiveConvWindowMs = 15 * 60 * 1000

type agTaskResumeRunnerFunc func(ctx context.Context, binary string, args []string, workDir string) (string, error)

// CaptureActiveTaskContext 在自动切号前定位最近 15 分钟内活跃的 Antigravity 本地会话及其工作目录（仅打开最新 1 个 .db，零全目录开销）。
func (p *Plugin) CaptureActiveTaskContext(_ context.Context, nowMs int64) (*spi.TaskResumeContext, bool) {
	if p == nil || p.scanner == nil {
		return nil, false
	}
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}

	newestDB := ""
	newestConvID := ""
	newestModMs := int64(0)
	for _, base := range p.scanner.dataDirs() {
		convDir := filepath.Join(base, "conversations")
		entries, err := os.ReadDir(convDir)
		if err != nil {
			continue
		}
		for _, de := range entries {
			if de.IsDir() || !reConvDBFile.MatchString(de.Name()) {
				continue
			}
			dbPath := filepath.Join(convDir, de.Name())
			modMs := int64(0)
			if info, iErr := de.Info(); iErr == nil {
				modMs = info.ModTime().UnixMilli()
			}
			// 活跃 SQLite WAL 写入往往只更新 -wal 的 mtime
			if walInfo, wErr := os.Stat(dbPath + "-wal"); wErr == nil && walInfo.ModTime().UnixMilli() > modMs {
				modMs = walInfo.ModTime().UnixMilli()
			}
			if nowMs-modMs > agActiveConvWindowMs {
				continue
			}
			if modMs > newestModMs {
				newestModMs = modMs
				newestDB = dbPath
				newestConvID = strings.TrimSuffix(de.Name(), ".db")
			}
		}
	}
	if newestDB == "" || newestConvID == "" {
		return nil, false
	}

	workspaceDir := ""
	if db, cleanup, err := openDirectReadOnlySQLite(newestDB); err == nil {
		var wsBlob []byte
		if db.QueryRow("SELECT data FROM trajectory_metadata_blob WHERE id = 'main'").Scan(&wsBlob) == nil && len(wsBlob) > 0 {
			for _, ent := range decodePBMessage(wsBlob)[1] {
				if ent.wire == 2 {
					w := decodePBMessage(ent.bytes)
					if uri := spi.NonEmptyOr(w.firstString(1), w.firstString(2)); uri != "" {
						_, workspaceDir = parseWorkspaceURI(uri)
						break
					}
				}
			}
		}
		cleanup()
	}

	return &spi.TaskResumeContext{
		SessionID:    newestConvID,
		WorkspaceDir: workspaceDir,
		ActiveAtMs:   newestModMs,
	}, true
}

// ResumeInterruptedTask 在 Antigravity 自动切号完成后调用官方 `agy` CLI 续跑中断任务：
// 1) auto / direct_only：优先使用 `agy --resume <ID> -p <PROMPT>` 在原会话内无缝接力；
// 2) handoff_only 或无会话 ID：合成无损工作区交接上下文并以 `agy -p <HANDOFF_PROMPT>` 在新账号下继续。
func (p *Plugin) ResumeInterruptedTask(ctx context.Context, prev *spi.TaskResumeContext, opts spi.TaskResumeOptions) spi.TaskResumeResult {
	nowMs := time.Now().UnixMilli()
	if prev == nil {
		return spi.TaskResumeResult{Attempted: false, Succeeded: true, Mode: "skipped", ExecutedAtMs: nowMs}
	}
	binary := strings.TrimSpace(p.AgyBinaryOverride)
	if binary == "" {
		binary = p.detectAgyCLIBinary()
	}
	if binary == "" {
		return spi.TaskResumeResult{
			Attempted:    true,
			Succeeded:    false,
			Mode:         "failed",
			SessionID:    prev.SessionID,
			WorkspaceDir: prev.WorkspaceDir,
			Error:        "未检测到本机官方 agy CLI，无法自动续跑中断任务",
			ExecutedAtMs: nowMs,
		}
	}

	mode := spi.NormalizeTaskResumeMode(opts.Mode)
	runner := p.runAgyResumeDetached
	if p.TaskResumeRunner != nil {
		runner = p.TaskResumeRunner
	}

	directPrompt := strings.TrimSpace(opts.Prompt)
	if directPrompt == "" {
		directPrompt = spi.DefaultTaskResumePrompt
	}

	// 修复 B7：当 Desktop GUI 刚刚重启到同一工作区且用户未强制无头交接时，避免派生后台 agy.exe 与前台 IDE 并发争抢写入同一 Git 仓库。
	if opts.ClientRestartedGUI && mode != spi.TaskResumeModeHandoffOnly && p.TaskResumeRunner == nil {
		return spi.TaskResumeResult{
			Attempted:    true,
			Succeeded:    true,
			Mode:         "handoff_relay",
			SessionID:    prev.SessionID,
			WorkspaceDir: prev.WorkspaceDir,
			Message:      fmt.Sprintf("客户端已重启并切至新号（为防止后台 CLI 与桌面端并发写冲突，已跳过无头进程并保留会话 %s 交接点）", shortAGID(prev.SessionID)),
			ExecutedAtMs: time.Now().UnixMilli(),
		}
	}

	useDirect := (mode == spi.TaskResumeModeAuto || mode == spi.TaskResumeModeDirectOnly) &&
		strings.TrimSpace(prev.SessionID) != ""
	if useDirect {
		// 修复 B7：显式附带 --mode accept-edits，防止无头 agy -p 卡死在交互审批提示。
		args := []string{"--resume", prev.SessionID, "-p", directPrompt, "--mode", "accept-edits"}
		if detail, err := runner(ctx, binary, args, prev.WorkspaceDir); err == nil {
			msg := fmt.Sprintf("已通过 agy --resume 恢复会话 %s 继续执行", shortAGID(prev.SessionID))
			if detail != "" {
				msg += "（" + detail + "）"
			}
			return spi.TaskResumeResult{
				Attempted:    true,
				Succeeded:    true,
				Mode:         "direct_resume",
				SessionID:    prev.SessionID,
				WorkspaceDir: prev.WorkspaceDir,
				Message:      msg,
				ExecutedAtMs: time.Now().UnixMilli(),
			}
		} else if mode == spi.TaskResumeModeDirectOnly {
			return spi.TaskResumeResult{
				Attempted:    true,
				Succeeded:    false,
				Mode:         "failed",
				SessionID:    prev.SessionID,
				WorkspaceDir: prev.WorkspaceDir,
				Error:        "agy 原会话续跑启动失败: " + err.Error(),
				ExecutedAtMs: time.Now().UnixMilli(),
			}
		}
	}

	gitSummary := ""
	if opts.IncludeGitStatus && strings.TrimSpace(prev.WorkspaceDir) != "" && p.TaskResumeRunner == nil {
		gitSummary = collectAGWorkspaceGitStatus(ctx, prev.WorkspaceDir)
	}
	handoffPrompt := spi.BuildTaskHandoffPrompt(prev, opts, gitSummary)
	detail, err := runner(ctx, binary, []string{"-p", handoffPrompt, "--mode", "accept-edits"}, prev.WorkspaceDir)
	if err != nil {
		return spi.TaskResumeResult{
			Attempted:    true,
			Succeeded:    false,
			Mode:         "failed",
			SessionID:    prev.SessionID,
			WorkspaceDir: prev.WorkspaceDir,
			Error:        "agy 无损交接续跑启动失败: " + err.Error(),
			ExecutedAtMs: time.Now().UnixMilli(),
		}
	}
	msg := "已在新账号下合成无损工作区交接上下文并通过 agy 拉起续跑"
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

func (p *Plugin) runAgyResumeDetached(_ context.Context, binary string, args []string, workDir string) (string, error) {
	if p.svc.Host == nil || p.svc.Host.Launcher() == nil {
		return "", fmt.Errorf("缺少进程启动器")
	}
	pid, err := p.svc.Host.Launcher().LaunchDetachedWithEnv(binary, args, nil, workDir)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("PID=%d", pid), nil
}

func collectAGWorkspaceGitStatus(ctx context.Context, dir string) string {
	gCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	res, err := process.RunCaptured(gCtx, process.CaptureOptions{
		Name: "git-status", Executable: "git", Args: []string{"status", "--short"}, WorkDir: dir, MaxOutputBytes: 8 * 1024,
	})
	if err != nil || res.ExitCode != 0 {
		return ""
	}
	r := []rune(strings.TrimSpace(string(res.Stdout)))
	if len(r) > 600 {
		return string(r[:600]) + "…"
	}
	return string(r)
}

func shortAGID(id string) string {
	if len(id) <= 12 {
		return id
	}
	return id[:12]
}
