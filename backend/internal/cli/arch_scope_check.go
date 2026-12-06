package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

var autonomousWorkshopIDs = map[string]bool{
	"aihub":     true,
	"systools":  true,
	"boundless": true,
}

// CheckScopeBoundaries 校验当前工作区（及可选 base 分支差集）的全部变更文件是否严格落在指定模块边界内。
// 多 AI 并行开发时通过 `mote-cli arch check --scope <feature>` 物理阻断越界修改其他模块或共享底座。
func CheckScopeBoundaries(repoRoot, scope, baseRef string) []string {
	scope = strings.TrimSpace(scope)
	if scope == "" {
		return nil
	}
	changed, err := listGitChangedPaths(repoRoot, baseRef)
	if err != nil {
		return []string{"读取 Git 变更列表失败（无法校验 --scope " + scope + "）: " + err.Error()}
	}
	return CheckScopeForPaths(scope, changed)
}

// CheckScopeForPaths 是纯路径集合校验函数，便于单元测试直接验证多 AI 越界拦截场景。
func CheckScopeForPaths(scope string, changedPaths []string) []string {
	scope = strings.TrimSpace(scope)
	if scope == "" {
		return nil
	}

	var errs []string
	for _, raw := range changedPaths {
		p := filepath.ToSlash(strings.TrimSpace(raw))
		if p == "" {
			continue
		}
		if !isPathAllowedForScope(scope, p) {
			errs = append(errs, fmt.Sprintf("越界改动 [--scope %s]: 禁止修改非所属模块文件 %s", scope, p))
		}
	}
	sort.Strings(errs)
	return errs
}

var aiFeatureFrontendDirs = []string{
	"ai-overview-ui",
	"codex-ui",
	"antigravity-ui",
	"workbuddy-ui",
	"trae-ui",
	"qoder-ui",
	"kiro-ui",
	"cursor-ui",
}

func isAIFeatureFrontendPath(slashPath string) bool {
	for _, dir := range aiFeatureFrontendDirs {
		if strings.HasPrefix(slashPath, "web/packages/feature/"+dir+"/") {
			return true
		}
	}
	return false
}

func isPathAllowedForScope(scope, slashPath string) bool {
	if scope == "platform" {
		// platform 维护底座与壳层，禁止顺手改独立业务工坊内部实现
		if strings.HasPrefix(slashPath, "web/packages/aihub/") || isAIFeatureFrontendPath(slashPath) {
			return false
		}
		for id := range autonomousWorkshopIDs {
			if strings.HasPrefix(slashPath, "backend/internal/feature/"+id+"/") ||
				strings.HasPrefix(slashPath, "web/packages/feature/"+id+"-ui/") {
				return false
			}
		}
		return true
	}

	if scope == "aihub" {
		return strings.HasPrefix(slashPath, "backend/internal/feature/aihub/") ||
			strings.HasPrefix(slashPath, "web/packages/aihub/") ||
			isAIFeatureFrontendPath(slashPath)
	}

	if strings.HasPrefix(scope, "aihub:") {
		return isPathAllowedForAIHubSubScope(strings.TrimPrefix(scope, "aihub:"), slashPath)
	}

	backendPrefix := "backend/internal/feature/" + scope + "/"
	frontendPrefix := "web/packages/feature/" + scope + "-ui/"
	return strings.HasPrefix(slashPath, backendPrefix) || strings.HasPrefix(slashPath, frontendPrefix)
}

func isPathAllowedForAIHubSubScope(sub, slashPath string) bool {
	sub = strings.TrimSpace(sub)
	switch {
	case sub == "core":
		for _, p := range []string{
			"backend/internal/feature/aihub/model/",
			"backend/internal/feature/aihub/hostenv/",
			"backend/internal/feature/aihub/store/",
			"backend/internal/feature/aihub/oauth/",
			"web/packages/aihub/core/",
		} {
			if strings.HasPrefix(slashPath, p) {
				return true
			}
		}
		return false
	case sub == "usage":
		return strings.HasPrefix(slashPath, "backend/internal/feature/aihub/usage/") ||
			strings.HasPrefix(slashPath, "web/packages/aihub/usage/")
	case sub == "instances":
		return strings.HasPrefix(slashPath, "backend/internal/feature/aihub/instances/") ||
			strings.HasPrefix(slashPath, "web/packages/aihub/instances/")
	case sub == "proxy":
		return strings.HasPrefix(slashPath, "backend/internal/feature/aihub/proxy/") ||
			strings.HasPrefix(slashPath, "backend/internal/feature/aihub/fingerprint/") ||
			strings.HasPrefix(slashPath, "web/packages/aihub/instances/")
	case sub == "automation":
		return strings.HasPrefix(slashPath, "backend/internal/feature/aihub/automation/") ||
			strings.HasPrefix(slashPath, "web/packages/aihub/automation/")
	case sub == "transfer":
		return strings.HasPrefix(slashPath, "backend/internal/feature/aihub/transfer/") ||
			strings.HasPrefix(slashPath, "web/packages/aihub/transfer/")
	case sub == "workbench":
		return strings.HasPrefix(slashPath, "web/packages/aihub/workbench/")
	case sub == "overview":
		return strings.HasPrefix(slashPath, "web/packages/feature/ai-overview-ui/")
	case sub == "tray":
		return strings.HasPrefix(slashPath, "backend/internal/feature/aihub/tray/")
	case sub == "facade":
		if strings.HasPrefix(slashPath, "web/packages/aihub/workbench/") ||
			strings.HasPrefix(slashPath, "web/packages/feature/ai-overview-ui/") {
			return true
		}
		if strings.HasPrefix(slashPath, "backend/internal/feature/aihub/") {
			rest := strings.TrimPrefix(slashPath, "backend/internal/feature/aihub/")
			return !strings.Contains(rest, "/")
		}
		return false
	case strings.HasPrefix(sub, "provider-"):
		pid := strings.TrimSpace(strings.TrimPrefix(sub, "provider-"))
		if pid == "" {
			return false
		}
		return strings.HasPrefix(slashPath, "backend/internal/feature/aihub/providers/"+pid+"/") ||
			strings.HasPrefix(slashPath, "web/packages/feature/"+pid+"-ui/")
	default:
		return false
	}
}

func listGitChangedPaths(repoRoot, baseRef string) ([]string, error) {
	seen := make(map[string]struct{})
	addLine := func(p string) {
		p = strings.TrimSpace(strings.Trim(p, `"`))
		if p != "" {
			seen[filepath.ToSlash(p)] = struct{}{}
		}
	}

	// 1. 当前工作区已修改 / 暂存 / 未跟踪文件
	statusCmd := exec.Command("git", "-C", repoRoot, "status", "--porcelain", "-uall")
	out, err := statusCmd.Output()
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
		if len(line) < 4 {
			continue
		}
		entry := strings.TrimSpace(line[3:])
		if idx := strings.Index(entry, " -> "); idx >= 0 {
			addLine(entry[:idx])
			addLine(entry[idx+4:])
		} else {
			addLine(entry)
		}
	}

	// 2. 若提供 --base <ref>，合并该分支相对基线的全部提交变更
	if strings.TrimSpace(baseRef) != "" {
		diffCmd := exec.Command("git", "-C", repoRoot, "diff", "--name-only", strings.TrimSpace(baseRef)+"...HEAD")
		diffOut, diffErr := diffCmd.Output()
		if diffErr != nil {
			return nil, fmt.Errorf("git diff --base %s 失败: %w", baseRef, diffErr)
		}
		for _, line := range strings.Split(strings.ReplaceAll(string(diffOut), "\r\n", "\n"), "\n") {
			addLine(line)
		}
	}

	result := make([]string, 0, len(seen))
	for p := range seen {
		result = append(result, p)
	}
	sort.Strings(result)
	return result, nil
}

// RunTestFeature 执行单个功能模块（或 aihub:<subscope> 子域）的快速隔离闭环校验（Go 单测 + 前端单包单测 + --scope 架构门禁）。
func RunTestFeature(repoRoot, featureID string) int {
	featureID = strings.TrimSpace(featureID)
	if featureID == "" {
		fmt.Fprintln(os.Stderr, "[arch test-feature] 缺少模块 ID，示例: mote-cli arch test-feature vision 或 aihub:usage")
		return 2
	}

	if strings.HasPrefix(featureID, "aihub:") {
		return runTestAIHubSubScope(repoRoot, strings.TrimPrefix(featureID, "aihub:"))
	}

	backendDir := filepath.Join(repoRoot, "backend", "internal", "feature", featureID)
	frontendDir := filepath.Join(repoRoot, "web", "packages", "feature", featureID+"-ui")
	if !dirExists(backendDir) && !dirExists(frontendDir) {
		fmt.Fprintf(os.Stderr, "[arch test-feature] 未找到模块 %q 的后端或前端包目录\n", featureID)
		return 2
	}

	if dirExists(backendDir) {
		fmt.Printf("[arch test-feature:%s] 1/3 运行 Go 模块竞态单测...\n", featureID)
		cmd := exec.Command("go", "-C", filepath.Join(repoRoot, "backend"), "test", "-race", "-count=1", "./internal/feature/"+featureID+"/...")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "[arch test-feature:%s] Go 单测失败: %v\n", featureID, err)
			return 1
		}
	}

	var vitestTargets []string
	if featureID == "aihub" {
		if dirExists(filepath.Join(repoRoot, "web", "packages", "aihub")) {
			vitestTargets = append(vitestTargets, "packages/aihub")
		}
		for _, dir := range aiFeatureFrontendDirs {
			if dirExists(filepath.Join(repoRoot, "web", "packages", "feature", dir, "src", "__tests__")) {
				vitestTargets = append(vitestTargets, "packages/feature/"+dir)
			}
		}
	} else if dirExists(filepath.Join(frontendDir, "src", "__tests__")) {
		vitestTargets = append(vitestTargets, "packages/feature/"+featureID+"-ui")
	}
	if len(vitestTargets) > 0 {
		fmt.Printf("[arch test-feature:%s] 2/3 运行前端模块 Vitest 单测...\n", featureID)
		args := append([]string{"--dir", filepath.Join(repoRoot, "web"), "exec", "vitest", "run"}, vitestTargets...)
		cmd := exec.Command("pnpm", args...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "[arch test-feature:%s] 前端单测失败: %v\n", featureID, err)
			return 1
		}
	} else {
		fmt.Printf("[arch test-feature:%s] 2/3 前端模块暂无 __tests__，跳过 Vitest\n", featureID)
	}

	fmt.Printf("[arch test-feature:%s] 3/3 执行架构边界与 --scope %s 越界门禁...\n", featureID, featureID)
	return RunArchCheckWithOptions(repoRoot, ArchCheckOptions{Scope: featureID})
}

func runTestAIHubSubScope(repoRoot, sub string) int {
	scope := "aihub:" + sub
	var goPkgs []string
	var vitestTargets []string
	switch {
	case sub == "core":
		for _, p := range []string{"model", "hostenv", "store", "oauth"} {
			if dirExists(filepath.Join(repoRoot, "backend", "internal", "feature", "aihub", p)) {
				goPkgs = append(goPkgs, "./internal/feature/aihub/"+p+"/...")
			}
		}
		if dirExists(filepath.Join(repoRoot, "web", "packages", "aihub", "core")) {
			vitestTargets = append(vitestTargets, "packages/aihub/core")
		}
	case sub == "proxy":
		for _, p := range []string{"proxy", "fingerprint"} {
			if dirExists(filepath.Join(repoRoot, "backend", "internal", "feature", "aihub", p)) {
				goPkgs = append(goPkgs, "./internal/feature/aihub/"+p+"/...")
			}
		}
	case sub == "usage" || sub == "instances" || sub == "automation" || sub == "transfer":
		if dirExists(filepath.Join(repoRoot, "backend", "internal", "feature", "aihub", sub)) {
			goPkgs = append(goPkgs, "./internal/feature/aihub/"+sub+"/...")
		}
		if dirExists(filepath.Join(repoRoot, "web", "packages", "aihub", sub)) {
			vitestTargets = append(vitestTargets, "packages/aihub/"+sub)
		}
	case sub == "workbench":
		if dirExists(filepath.Join(repoRoot, "web", "packages", "aihub", "workbench")) {
			vitestTargets = append(vitestTargets, "packages/aihub/workbench")
		}
	case sub == "overview":
		if dirExists(filepath.Join(repoRoot, "web", "packages", "feature", "ai-overview-ui", "src", "__tests__")) {
			vitestTargets = append(vitestTargets, "packages/feature/ai-overview-ui")
		}
	case sub == "tray":
		if dirExists(filepath.Join(repoRoot, "backend", "internal", "feature", "aihub", "tray")) {
			goPkgs = append(goPkgs, "./internal/feature/aihub/tray/...")
		}
	case sub == "facade":
		goPkgs = append(goPkgs, "./internal/feature/aihub")
		if dirExists(filepath.Join(repoRoot, "web", "packages", "aihub", "workbench")) {
			vitestTargets = append(vitestTargets, "packages/aihub/workbench")
		}
		if dirExists(filepath.Join(repoRoot, "web", "packages", "feature", "ai-overview-ui", "src", "__tests__")) {
			vitestTargets = append(vitestTargets, "packages/feature/ai-overview-ui")
		}
	case strings.HasPrefix(sub, "provider-"):
		pid := strings.TrimSpace(strings.TrimPrefix(sub, "provider-"))
		if pid != "" && dirExists(filepath.Join(repoRoot, "backend", "internal", "feature", "aihub", "providers", pid)) {
			goPkgs = append(goPkgs, "./internal/feature/aihub/providers/"+pid+"/...")
		}
		if pid != "" && dirExists(filepath.Join(repoRoot, "web", "packages", "feature", pid+"-ui", "src", "__tests__")) {
			vitestTargets = append(vitestTargets, "packages/feature/"+pid+"-ui")
		}
	default:
		fmt.Fprintf(os.Stderr, "[arch test-feature] 未知的 aihub 子域 %q\n", sub)
		return 2
	}

	if len(goPkgs) > 0 {
		fmt.Printf("[arch test-feature:%s] 1/3 运行 Go 子包竞态单测 (%v)...\n", scope, goPkgs)
		args := append([]string{"-C", filepath.Join(repoRoot, "backend"), "test", "-race", "-count=1"}, goPkgs...)
		cmd := exec.Command("go", args...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "[arch test-feature:%s] Go 单测失败: %v\n", scope, err)
			return 1
		}
	}
	if len(vitestTargets) > 0 {
		fmt.Printf("[arch test-feature:%s] 2/3 运行前端子包 Vitest 单测 (%v)...\n", scope, vitestTargets)
		args := append([]string{"--dir", filepath.Join(repoRoot, "web"), "exec", "vitest", "run"}, vitestTargets...)
		cmd := exec.Command("pnpm", args...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "[arch test-feature:%s] 前端单测失败: %v\n", scope, err)
			return 1
		}
	}
	fmt.Printf("[arch test-feature:%s] 3/3 执行架构边界与 --scope %s 越界门禁...\n", scope, scope)
	return RunArchCheckWithOptions(repoRoot, ArchCheckOptions{Scope: scope})
}
