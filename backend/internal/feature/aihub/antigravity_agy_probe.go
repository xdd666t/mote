package aihub

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// detectAgyCLIBinary 在非隔离宿主环境下定位本机官方 agy CLI 可执行文件，供终端启动与状态提示使用。
func (r *Runtime) detectAgyCLIBinary() string {
	if r.isolatedHost {
		return ""
	}
	names := []string{"agy"}
	if runtime.GOOS == "windows" {
		names = []string{"agy.exe", "agy.cmd", "agy.bat"}
	}
	if envPath := os.Getenv("PATH"); envPath != "" {
		for _, dir := range filepath.SplitList(envPath) {
			trimmed := strings.TrimSpace(dir)
			if trimmed == "" {
				continue
			}
			for _, name := range names {
				cand := filepath.Join(trimmed, name)
				if fileExistsRegular(cand) {
					return cand
				}
			}
		}
	}
	for _, root := range r.antigravityInstallRoots() {
		for _, sub := range []string{"bin", filepath.Join("resources", "bin"), ""} {
			for _, name := range names {
				cand := filepath.Join(root, sub, name)
				if fileExistsRegular(cand) {
					return cand
				}
			}
		}
	}
	return ""
}

// isSpuriousAGSubscriptionError 对齐 cockpit-tools：当账号已成功拉回有效模型配额时，过滤旧接口偶发返回的假 SUBSCRIPTION_REQUIRED 误报。
func isSpuriousAGSubscriptionError(err *agGoogleAPIError, quota *AntigravityQuota) bool {
	if err == nil || quota == nil || len(quota.Models) == 0 {
		return false
	}
	if err.Reason == "SUBSCRIPTION_REQUIRED" {
		return true
	}
	return strings.Contains(strings.ToLower(err.Message), "valid license")
}
