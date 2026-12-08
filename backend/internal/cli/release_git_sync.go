package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// releaseBumpPaths 为封版（changelog bump）会改动的全部文件/目录。
var releaseBumpPaths = []string{
	"version.properties",
	"mygo.config.ts",
	"web/package.json",
	"CHANGELOG.md",
	"docs/changelog",
}

// syncReleaseBumpToRemote 仅提交封版涉及的文件并推送当前分支，返回已在远端存在的 HEAD 完整 SHA。
// 若封版文件无改动（例如已手动提交），只推送并返回 HEAD。
func syncReleaseBumpToRemote(repoRoot, version string) (string, error) {
	git := func(args ...string) (RunCaptureResult, error) {
		res, err := RunCapture(repoRoot, nil, "git", args...)
		if err != nil {
			return res, fmt.Errorf("git %s 退出码 %d: %w %s", strings.Join(args, " "), res.ExitCode, err, strings.TrimSpace(res.Stderr+res.Stdout))
		}
		if res.ExitCode != 0 {
			return res, fmt.Errorf("git %s 退出码 %d: %s", strings.Join(args, " "), res.ExitCode, strings.TrimSpace(res.Stderr+res.Stdout))
		}
		return res, nil
	}

	// 仅纳入实际存在的路径，避免 git pathspec 不匹配导致 128。
	paths := make([]string, 0, len(releaseBumpPaths))
	for _, p := range releaseBumpPaths {
		if _, statErr := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(p))); statErr == nil {
			paths = append(paths, p)
		}
	}
	if len(paths) == 0 {
		return "", fmt.Errorf("未找到任何封版文件")
	}

	if _, err := git(append([]string{"add", "-A", "--"}, paths...)...); err != nil {
		return "", err
	}
	diff, diffErr := RunCapture(repoRoot, nil, "git", append([]string{"diff", "--cached", "--quiet", "--"}, paths...)...)
	if diffErr != nil && diff.ExitCode != 1 { // RunCapture 对非 0 退出码返回 err；diff --quiet 的 1 表示有差异
		return "", fmt.Errorf("git diff --cached: %w %s", diffErr, strings.TrimSpace(diff.Stderr))
	}
	if diff.ExitCode != 0 { // 1 表示存在已暂存改动
		commitArgs := append([]string{"commit", "-q", "-m", "chore(release): bump version to v" + version, "--"}, paths...)
		if _, err := git(commitArgs...); err != nil {
			return "", err
		}
	}
	if _, err := git("push", "origin", "HEAD"); err != nil {
		return "", err
	}
	head, err := git("rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	sha := strings.TrimSpace(head.Stdout)
	if sha == "" {
		return "", fmt.Errorf("无法解析 HEAD 提交")
	}
	return sha, nil
}
