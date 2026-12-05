//go:build !windows

package systools

import (
	"fmt"
	"os"
)

func readPlatformDualEnv() (userPathRaw, sysPathRaw string, userVars, sysVars []EnvVarItem, supported bool) {
	return os.Getenv("PATH"), "", []EnvVarItem{}, []EnvVarItem{}, false
}

func writePlatformUserPath(_ []string) error {
	return fmt.Errorf("非 Windows 平台请在 ~/.zshrc 或 ~/.bashrc 中更新用户 PATH")
}

func writePlatformUserEnvVar(_, _ string) error {
	return fmt.Errorf("非 Windows 平台请在 Shell 配置文件中编辑环境变量")
}

func deletePlatformUserEnvVar(_ string) error {
	return fmt.Errorf("非 Windows 平台请在 Shell 配置文件中移除环境变量")
}
