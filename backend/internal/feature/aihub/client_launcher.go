package aihub

import (
	"context"
	"time"

	"mote/backend/internal/core/process"
)

// clientLauncher 抽象本机进程探测、整树关停与 MSIX/可执行文件拉起，保证 isolatedHost 单测绝不触碰宿主进程。
type clientLauncher interface {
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

type osClientLauncher struct{}

func (osClientLauncher) DetectCodexStoreApp() (process.StoreAppInfo, bool) {
	return process.DetectStoreApp(
		[]string{"OpenAI.Codex", "OpenAI.ChatGPT-Desktop", "OpenAI.ChatGPT"},
		[]string{"OpenAI.Codex", "OpenAI.ChatGPT"},
		[]string{"Codex.exe", "ChatGPT.exe"},
	)
}

func (osClientLauncher) IsAnyImageRunning(imageNames []string) bool {
	return process.IsAnyImageRunning(imageNames)
}

func (osClientLauncher) IsPIDRunning(pid uint32) bool {
	return process.IsPIDRunning(pid)
}

func (osClientLauncher) FindPIDsByImageNames(imageNames []string) []uint32 {
	return process.FindPIDsByImageNames(imageNames)
}

func (osClientLauncher) FindPIDsByImageAndCmdline(imageNames []string, cmdlineSubstr string) []uint32 {
	return process.FindPIDsByImageAndCmdline(imageNames, cmdlineSubstr)
}

func (osClientLauncher) FocusWindowByPID(pid uint32) bool {
	return process.FocusWindowByPID(pid)
}

func (osClientLauncher) StopProcessTree(ctx context.Context, imageNames []string, pathSubstrings []string, timeout time.Duration) error {
	return process.StopProcessTreeByImageNames(ctx, imageNames, pathSubstrings, timeout)
}

func (osClientLauncher) StopPIDs(ctx context.Context, pids []uint32, force bool, timeout time.Duration) error {
	return process.StopProcessTreeByPIDs(ctx, pids, force, timeout)
}

func (osClientLauncher) LaunchStoreApp(ctx context.Context, aumid string) error {
	return process.LaunchStoreApp(ctx, aumid)
}

func (osClientLauncher) LaunchDetachedWithEnv(exe string, args []string, extraEnv []string, workDir string) (int, error) {
	return process.LaunchDetachedWithEnv(exe, args, extraEnv, workDir)
}

func (osClientLauncher) LaunchDetachedWithOptions(opts process.LaunchDetachedOptions) (int, error) {
	return process.LaunchDetachedWithOptions(opts)
}

func (osClientLauncher) WaitForNewProcess(ctx context.Context, imageNames []string, excludePIDs map[uint32]struct{}, timeout time.Duration) (uint32, bool) {
	return process.WaitForNewProcessByImageNames(ctx, imageNames, excludePIDs, timeout)
}

func (osClientLauncher) LaunchInTerminal(workDir string, command string, extraEnv []string) error {
	return process.LaunchCommandInTerminal(workDir, command, extraEnv)
}

func (osClientLauncher) LaunchInTerminalWithRemoveEnv(workDir string, command string, extraEnv []string, removeEnv []string) error {
	return process.LaunchCommandInTerminalWithRemoveEnv(workDir, command, extraEnv, removeEnv)
}

type noopClientLauncher struct{}

func (noopClientLauncher) DetectCodexStoreApp() (process.StoreAppInfo, bool) {
	return process.StoreAppInfo{}, false
}
func (noopClientLauncher) IsAnyImageRunning([]string) bool { return false }
func (noopClientLauncher) IsPIDRunning(uint32) bool        { return false }
func (noopClientLauncher) FindPIDsByImageNames([]string) []uint32 {
	return nil
}
func (noopClientLauncher) FindPIDsByImageAndCmdline([]string, string) []uint32 { return nil }
func (noopClientLauncher) FocusWindowByPID(uint32) bool                        { return false }
func (noopClientLauncher) StopProcessTree(context.Context, []string, []string, time.Duration) error {
	return nil
}
func (noopClientLauncher) StopPIDs(context.Context, []uint32, bool, time.Duration) error {
	return nil
}
func (noopClientLauncher) LaunchStoreApp(context.Context, string) error { return nil }
func (noopClientLauncher) LaunchDetachedWithEnv(string, []string, []string, string) (int, error) {
	return 0, nil
}
func (noopClientLauncher) LaunchDetachedWithOptions(process.LaunchDetachedOptions) (int, error) {
	return 0, nil
}
func (noopClientLauncher) WaitForNewProcess(context.Context, []string, map[uint32]struct{}, time.Duration) (uint32, bool) {
	return 0, false
}
func (noopClientLauncher) LaunchInTerminal(string, string, []string) error { return nil }
func (noopClientLauncher) LaunchInTerminalWithRemoveEnv(string, string, []string, []string) error {
	return nil
}
