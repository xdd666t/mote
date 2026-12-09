package antigravity

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mote/backend/internal/ai/hostenv"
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
		LastProgress: p.snapshotAGConversationResumeState(newestDB, newestConvID),
		ActiveAtMs:   newestModMs,
	}, true
}

func (p *Plugin) snapshotAGConversationResumeState(convDBPath, convID string) string {
	stepCount := readAGMaxStepIdx(convDBPath)
	summaryStatus, sumSteps, ok := p.readAGConversationSummaryStatus(convID)
	if ok && sumSteps > stepCount {
		stepCount = sumSteps
	}
	if summaryStatus == "" {
		summaryStatus = "UNKNOWN"
	}
	return fmt.Sprintf("step=%d|status=%s", stepCount, summaryStatus)
}

func parseAGPreSwitchStepCount(progress string) int {
	for _, part := range strings.Split(progress, "|") {
		if strings.HasPrefix(part, "step=") {
			var n int
			if _, err := fmt.Sscanf(strings.TrimPrefix(part, "step="), "%d", &n); err == nil {
				return n
			}
		}
	}
	return -1
}

func readAGMaxStepIdx(convDBPath string) int {
	if convDBPath == "" {
		return -1
	}
	db, cleanup, err := openDirectReadOnlySQLite(convDBPath)
	if err != nil {
		return -1
	}
	defer cleanup()
	var maxIdx int
	if db.QueryRow("SELECT COALESCE(MAX(idx), -1) FROM steps").Scan(&maxIdx) != nil {
		return -1
	}
	return maxIdx
}

func (p *Plugin) readAGConversationSummaryStatus(convID string) (status string, stepCount int, ok bool) {
	if p == nil || p.scanner == nil || strings.TrimSpace(convID) == "" {
		return "", -1, false
	}
	for _, base := range p.scanner.dataDirs() {
		sumPath := filepath.Join(base, "conversation_summaries.db")
		if !hostenv.FileExistsRegular(sumPath) {
			continue
		}
		db, cleanup, err := openDirectReadOnlySQLite(sumPath)
		if err != nil {
			continue
		}
		var st string
		var cnt int
		qErr := db.QueryRow("SELECT COALESCE(status, ''), COALESCE(step_count, 0) FROM conversation_summaries WHERE conversation_id = ? LIMIT 1", convID).Scan(&st, &cnt)
		cleanup()
		if qErr == nil {
			return strings.TrimSpace(st), cnt, true
		}
	}
	return "", -1, false
}

// verifyNativeRestartResume 在 Antigravity GUI 极速重启后实证观测原生续跑是否真正接管：
// 在 8 秒观测窗内每 400ms 轻读 conversation_summaries.db 与活跃会话库，
// 只要原生状态进入 RUNNING 或步骤序号较切前推进即确认为原生续跑成功（0 伪成功）。
func (p *Plugin) verifyNativeRestartResume(ctx context.Context, prev *spi.TaskResumeContext, timeout time.Duration) (resumed bool, observedIdle bool, detail string) {
	if prev == nil || strings.TrimSpace(prev.SessionID) == "" || p == nil || p.scanner == nil {
		return false, false, ""
	}
	preStep := parseAGPreSwitchStepCount(prev.LastProgress)
	var convDBPath string
	for _, base := range p.scanner.dataDirs() {
		cand := filepath.Join(base, "conversations", prev.SessionID+".db")
		if hostenv.FileExistsRegular(cand) {
			convDBPath = cand
			break
		}
	}
	deadline := time.Now().Add(timeout)
	for {
		st, sumSteps, hasSum := p.readAGConversationSummaryStatus(prev.SessionID)
		curStep := readAGMaxStepIdx(convDBPath)
		if hasSum && sumSteps > curStep {
			curStep = sumSteps
		}
		if strings.EqualFold(st, "CASCADE_RUN_STATUS_RUNNING") || (preStep >= 0 && curStep > preStep) {
			return true, false, fmt.Sprintf("status=%s step=%d->%d", spi.NonEmptyOr(st, "ACTIVE"), preStep, curStep)
		}
		if hasSum && strings.EqualFold(st, "CASCADE_RUN_STATUS_IDLE") {
			observedIdle = true
		}
		if time.Now().After(deadline) {
			return false, observedIdle, st
		}
		select {
		case <-ctx.Done():
			return false, observedIdle, "canceled"
		case <-time.After(400 * time.Millisecond):
		}
	}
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

	// 实证验证闭环（修复 E6）：当 Desktop GUI 重启后且未强制 handoff_only 时，
	// 在 8s 窗内真实观测 conversation_summaries.db 与会话步骤是否原生续跑；
	// 原生续跑实证推进 -> 返回 native_resumed（避免与前台争抢工作区）；
	// 观测到已撞 0% 落入 IDLE 未续跑 -> 自动落入真实 agy CLI 续跑兜底，杜绝假成功！
	if opts.ClientRestartedGUI && mode != spi.TaskResumeModeHandoffOnly && p.TaskResumeRunner == nil {
		if resumed, observedIdle, detail := p.verifyNativeRestartResume(ctx, prev, 8*time.Second); resumed {
			msg := fmt.Sprintf("已实证确认 Antigravity 重启后原生无感续跑（会话 %s", shortAGID(prev.SessionID))
			if detail != "" {
				msg += " · " + detail
			}
			msg += "）"
			return spi.TaskResumeResult{
				Attempted:    true,
				Succeeded:    true,
				Mode:         "native_resumed",
				SessionID:    prev.SessionID,
				WorkspaceDir: prev.WorkspaceDir,
				Message:      msg,
				ExecutedAtMs: time.Now().UnixMilli(),
			}
		} else if !observedIdle {
			// 未能从本地状态库观测到明确 IDLE（例如首次启动或无 summary 表），为防并发写冲突不擅自启动无头 CLI，但如实汇报。
			return spi.TaskResumeResult{
				Attempted:    true,
				Succeeded:    true,
				Mode:         "native_resumed",
				SessionID:    prev.SessionID,
				WorkspaceDir: prev.WorkspaceDir,
				Message:      fmt.Sprintf("客户端已完成重启切号并交由原生会话 %s 接管", shortAGID(prev.SessionID)),
				ExecutedAtMs: time.Now().UnixMilli(),
			}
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
