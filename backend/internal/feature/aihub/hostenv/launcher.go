package hostenv

import (
	"context"
	"time"

	"mote/backend/internal/core/process"
)

// ClientLauncher 抽象本机进程探测、整树关停与 MSIX/可执行文件拉起，保证 isolatedHost 单测绝不触碰宿主进程。
type ClientLauncher interface {
	DetectCodexStoreApp() (process.StoreAppInfo, bool)
	IsAnyImageRunning(imageNames []string) bool
	IsPIDRunning(pid uint32) bool
	FindPIDsByImageNames(imageNames []string) []uint32
	FindPIDsByImageAndCmdline(imageNames []string, cmdlineSubstr string) []uint32
	FocusWindowByPID(pid uint32) bool
	StopProcessTree(ctx context.Context, imageNames []string, pathSubstrings []string, timeout time.Duration) error
	StopPIDs(ctx context.Context, pids []uint32, force bool, timeout time.Duration) error
	LaunchStoreApp(ctx context.Context, aumid string) error
	LaunchDetachedWithEnv(exe string, args []string, extraEnv []string, workDir string) (int, error)
	LaunchDetachedWithOptions(opts process.LaunchDetachedOptions) (int, error)
	WaitForNewProcess(ctx context.Context, imageNames []string, excludePIDs map[uint32]struct{}, timeout time.Duration) (uint32, bool)
	LaunchInTerminal(workDir string, command string, extraEnv []string) error
	LaunchInTerminalWithRemoveEnv(workDir string, command string, extraEnv []string, removeEnv []string) error
}

// OSClientLauncher 生产环境真实进程控制实现（经 core/process）。
type OSClientLauncher struct{}

func (OSClientLauncher) DetectCodexStoreApp() (process.StoreAppInfo, bool) {
	return process.DetectStoreApp(
		[]string{"OpenAI.Codex", "OpenAI.ChatGPT-Desktop", "OpenAI.ChatGPT"},
		[]string{"OpenAI.Codex", "OpenAI.ChatGPT"},
		[]string{"Codex.exe", "ChatGPT.exe"},
	)
}

func (OSClientLauncher) IsAnyImageRunning(imageNames []string) bool {
	return process.IsAnyImageRunning(imageNames)
}

func (OSClientLauncher) IsPIDRunning(pid uint32) bool {
	return process.IsPIDRunning(pid)
}

func (OSClientLauncher) FindPIDsByImageNames(imageNames []string) []uint32 {
	return process.FindPIDsByImageNames(imageNames)
}

func (OSClientLauncher) FindPIDsByImageAndCmdline(imageNames []string, cmdlineSubstr string) []uint32 {
	return process.FindPIDsByImageAndCmdline(imageNames, cmdlineSubstr)
}

func (OSClientLauncher) FocusWindowByPID(pid uint32) bool {
	return process.FocusWindowByPID(pid)
}

func (OSClientLauncher) StopProcessTree(ctx context.Context, imageNames []string, pathSubstrings []string, timeout time.Duration) error {
	return process.StopProcessTreeByImageNames(ctx, imageNames, pathSubstrings, timeout)
}

func (OSClientLauncher) StopPIDs(ctx context.Context, pids []uint32, force bool, timeout time.Duration) error {
	return process.StopProcessTreeByPIDs(ctx, pids, force, timeout)
}

func (OSClientLauncher) LaunchStoreApp(ctx context.Context, aumid string) error {
	return process.LaunchStoreApp(ctx, aumid)
}

func (OSClientLauncher) LaunchDetachedWithEnv(exe string, args []string, extraEnv []string, workDir string) (int, error) {
	return process.LaunchDetachedWithEnv(exe, args, extraEnv, workDir)
}

func (OSClientLauncher) LaunchDetachedWithOptions(opts process.LaunchDetachedOptions) (int, error) {
	return process.LaunchDetachedWithOptions(opts)
}

func (OSClientLauncher) WaitForNewProcess(ctx context.Context, imageNames []string, excludePIDs map[uint32]struct{}, timeout time.Duration) (uint32, bool) {
	return process.WaitForNewProcessByImageNames(ctx, imageNames, excludePIDs, timeout)
}

func (OSClientLauncher) LaunchInTerminal(workDir string, command string, extraEnv []string) error {
	return process.LaunchCommandInTerminal(workDir, command, extraEnv)
}

func (OSClientLauncher) LaunchInTerminalWithRemoveEnv(workDir string, command string, extraEnv []string, removeEnv []string) error {
	return process.LaunchCommandInTerminalWithRemoveEnv(workDir, command, extraEnv, removeEnv)
}

// NoopClientLauncher 用于隔离单测的空进程启动器。
type NoopClientLauncher struct{}

func (NoopClientLauncher) DetectCodexStoreApp() (process.StoreAppInfo, bool) {
	return process.StoreAppInfo{}, false
}
func (NoopClientLauncher) IsAnyImageRunning([]string) bool                        { return false }
func (NoopClientLauncher) IsPIDRunning(uint32) bool                               { return false }
func (NoopClientLauncher) FindPIDsByImageNames([]string) []uint32                 { return nil }
func (NoopClientLauncher) FindPIDsByImageAndCmdline([]string, string) []uint32    { return nil }
func (NoopClientLauncher) FocusWindowByPID(uint32) bool                           { return false }
func (NoopClientLauncher) StopProcessTree(context.Context, []string, []string, time.Duration) error {
	return nil
}
func (NoopClientLauncher) StopPIDs(context.Context, []uint32, bool, time.Duration) error { return nil }
func (NoopClientLauncher) LaunchStoreApp(context.Context, string) error                  { return nil }
func (NoopClientLauncher) LaunchDetachedWithEnv(string, []string, []string, string) (int, error) {
	return 0, nil
}
func (NoopClientLauncher) LaunchDetachedWithOptions(process.LaunchDetachedOptions) (int, error) {
	return 0, nil
}
func (NoopClientLauncher) WaitForNewProcess(context.Context, []string, map[uint32]struct{}, time.Duration) (uint32, bool) {
	return 0, false
}
func (NoopClientLauncher) LaunchInTerminal(string, string, []string) error { return nil }
func (NoopClientLauncher) LaunchInTerminalWithRemoveEnv(string, string, []string, []string) error {
	return nil
}
