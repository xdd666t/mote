package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"mote/backend/internal/core/foundation"
)

// WindowsBuildOptions 定义桌面端 EXE 与安装包构建选项。
type WindowsBuildOptions struct {
	SkipTests bool
}

func buildStopProcessesInRootScript(targetRoot string) string {
	cleaned := strings.TrimSpace(targetRoot)
	if cleaned != "" {
		if absTarget, err := filepath.Abs(cleaned); err == nil {
			cleaned = absTarget
		}
	}
	escaped := strings.ReplaceAll(cleaned, "'", "''")
	return fmt.Sprintf(
		`$root = [System.IO.Path]::GetFullPath('%s').TrimEnd('\', '/') + '\'; Get-CimInstance Win32_Process | Where-Object { $_.ExecutablePath -and $_.ExecutablePath.StartsWith($root, [System.StringComparison]::OrdinalIgnoreCase) } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }`,
		escaped,
	)
}

// StopMoteProcesses 清理运行中的 Mote.exe 进程，避免打包或安装时文件占用。
// 当 targetRoot 非空时，仅清理可执行文件位于该目录树下的进程，避免误杀其他目录中正常运行的安装版实例。
func StopMoteProcesses(targetRoot string) int {
	cleanedTarget := strings.TrimSpace(targetRoot)
	if cleanedTarget != "" {
		if absTarget, err := filepath.Abs(cleanedTarget); err == nil {
			cleanedTarget = absTarget
		}
	}
	if runtime.GOOS != "windows" {
		pattern := "Mote"
		if cleanedTarget != "" {
			pattern = cleanedTarget
		}
		_, _ = RunCapture("", nil, "pkill", "-f", pattern)
		return 0
	}
	if cleanedTarget != "" {
		psScript := buildStopProcessesInRootScript(cleanedTarget)
		_, _ = RunCapture("", nil, "powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", psScript)
		time.Sleep(200 * time.Millisecond)
		fmt.Printf("[windows] 已清理目录 %s 下的 Mote 进程\n", cleanedTarget)
		return 0
	}
	_, _ = RunCapture("", nil, "taskkill", "/F", "/IM", "Mote.exe", "/T")
	time.Sleep(200 * time.Millisecond)
	return 0
}

// GenerateAppIcon 纯 Go 生成 docs/installer/assets/Mote.png、Mote.ico 及桌面端 PE 资源 (.syso)。
func GenerateAppIcon(repoRoot string) int {
	assetsDir := filepath.Join(repoRoot, "docs", "installer", "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "[generate-icon] 创建目录失败: %v\n", err)
		return 1
	}

	pngPath := filepath.Join(assetsDir, "Mote.png")
	icoPath := filepath.Join(assetsDir, "Mote.ico")

	if err := os.WriteFile(pngPath, foundation.BuildAppIconPNG(256), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "[generate-icon] 写入 PNG 失败: %v\n", err)
		return 1
	}
	icoBytes, err := foundation.EncodeAppIconICO(foundation.DefaultWindowsIconSizes)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[generate-icon] ICO 编码失败: %v\n", err)
		return 1
	}
	if err := os.WriteFile(icoPath, icoBytes, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "[generate-icon] 写入 ICO 失败: %v\n", err)
		return 1
	}

	version, verErr := ReadVersionName(repoRoot)
	if verErr != nil || strings.TrimSpace(version) == "" {
		version = "0.1.0"
	}
	sysoPath := filepath.Join(repoRoot, "backend", "cmd", "mote-desktop", "rsrc_windows_amd64.syso")
	sysoBytes, err := foundation.BuildWindowsResourceSyso(version, "amd64")
	if err != nil {
		fmt.Fprintf(os.Stderr, "[generate-icon] 构建 Windows PE 资源 (.syso) 失败: %v\n", err)
		return 1
	}
	if err := os.WriteFile(sysoPath, sysoBytes, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "[generate-icon] 写入 Windows PE 资源 (.syso) 失败: %v\n", err)
		return 1
	}

	fmt.Printf("[generate-icon] 已生成应用图标与内嵌资源:\n  - %s\n  - %s\n  - %s\n", pngPath, icoPath, sysoPath)
	return 0
}

// RefreshWindowsShellIconCache 通知 Windows Shell 刷新可执行文件与任务栏图标缓存。
func RefreshWindowsShellIconCache() {
	if runtime.GOOS != "windows" {
		return
	}
	_, _ = RunCapture("", nil, "ie4uinit.exe", "-show")
}

// BuildWindowsExe 编译前端静态资源与零 CGO Windows 单文件 EXE，并执行 --smoke-verify 冒烟验证。
func BuildWindowsExe(repoRoot string) int {
	return BuildWindowsExeWithOptions(repoRoot, WindowsBuildOptions{})
}

// BuildWindowsExeWithOptions 按指定构建选项编译 Windows 桌面端 EXE、同步图标与 web-dist 并执行冒烟验证。
func BuildWindowsExeWithOptions(repoRoot string, opts WindowsBuildOptions) int {
	SetupToolPaths(repoRoot)
	t0 := time.Now()
	webDir := filepath.Join(repoRoot, "web")
	backendDir := filepath.Join(repoRoot, "backend")
	distDir := filepath.Join(repoRoot, "dist", "windows")
	webDistTarget := filepath.Join(distDir, "web-dist")

	if !opts.SkipTests {
		if code := RunArchCheck(repoRoot); code != 0 {
			return code
		}
	}

	if code := GenerateAppIcon(repoRoot); code != 0 {
		return code
	}
	sysoPath := filepath.Join(backendDir, "cmd", "mote-desktop", "rsrc_windows_amd64.syso")
	defer func() {
		_ = os.Remove(sysoPath)
	}()

	fmt.Println("==> 1/4 构建 Web 前端生产产物 (pnpm build)")
	if err := RunStreaming(webDir, nil, "pnpm", "build"); err != nil {
		fmt.Fprintf(os.Stderr, "[build-exe] 前端构建失败: %v\n", err)
		return 1
	}

	fmt.Println("==> 2/4 编译纯 Go 零 CGO Windows 桌面端 EXE (注入版本号与 MyGo 公开更新源)")
	StopMoteProcesses(distDir)
	_ = os.RemoveAll(distDir)
	if err := os.MkdirAll(distDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "[build-exe] 创建输出目录失败: %v\n", err)
		return 1
	}
	version, verErr := ReadVersionName(repoRoot)
	if verErr != nil || strings.TrimSpace(version) == "" {
		version = "0.1.0"
	}
	ldflags := fmt.Sprintf("-s -w -H=windowsgui -X mote/backend/internal/core/foundation.BuildVersion=%s", version)
	if mygoFlags := mygoUpdateLdflags(repoRoot); mygoFlags != "" {
		ldflags += mygoFlags
	} else {
		fmt.Fprintln(os.Stderr, "[build-exe] 提示: mygo.config.ts 尚未配置 updates.publicKey，本次产物自更新将处于未启用态（运行 `mote-cli release keygen` 即可启用）")
	}

	exeOut := filepath.Join(distDir, "Mote.exe")
	buildEnv := map[string]string{"CGO_ENABLED": "0"}
	if err := RunStreaming(backendDir, buildEnv, "go", "build", "-trimpath", "-ldflags="+ldflags, "-o", exeOut, "./cmd/mote-desktop"); err != nil {
		fmt.Fprintf(os.Stderr, "[build-exe] Go 编译失败: %v\n", err)
		return 1
	}

	icoSrc := filepath.Join(repoRoot, "docs", "installer", "assets", "Mote.ico")
	if fileExists(icoSrc) {
		_ = CopyFile(icoSrc, filepath.Join(distDir, "Mote.ico"))
	}
	RefreshWindowsShellIconCache()

	fmt.Println("==> 3/4 同步旁置前端静态资源 (web-dist)")
	_ = os.RemoveAll(webDistTarget)
	if err := CopyDirRecursive(filepath.Join(webDir, "dist"), webDistTarget); err != nil {
		fmt.Fprintf(os.Stderr, "[build-exe] 复制前端产物失败: %v\n", err)
		return 1
	}

	fmt.Println("==> 4/4 执行打包冒烟自检 (--smoke-verify)")
	smokeDataDir, err := os.MkdirTemp("", "mote-smoke-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "[build-exe] 创建临时自检目录失败: %v\n", err)
		return 1
	}
	defer os.RemoveAll(smokeDataDir)

	res, err := RunCapture(
		distDir,
		nil,
		exeOut,
		"--addr", "127.0.0.1:0",
		"--data-dir", smokeDataDir,
		"--static-dir", webDistTarget,
		"--smoke-verify",
	)
	if err != nil || !strings.Contains(res.Stdout, "MOTE_SMOKE_OK") {
		fmt.Fprintf(os.Stderr, "[build-exe] 冒烟自检失败: err=%v, stdout=%s, stderr=%s\n", err, res.Stdout, res.Stderr)
		return 1
	}
	fmt.Printf("[build-exe] 打包与冒烟自检通过 (%.2fs) -> %s\n%s\n", time.Since(t0).Seconds(), exeOut, strings.TrimSpace(res.Stdout))
	return 0
}

func findInnoSetupCompiler() string {
	if envPath := strings.TrimSpace(os.Getenv("ISCC_EXE")); envPath != "" && fileExists(envPath) {
		return envPath
	}
	if p, err := exec.LookPath("ISCC.exe"); err == nil {
		return p
	}
	if p, err := exec.LookPath("iscc"); err == nil {
		return p
	}
	candidates := []string{
		`C:\Program Files (x86)\Inno Setup 6\ISCC.exe`,
		`C:\Program Files\Inno Setup 6\ISCC.exe`,
	}
	if localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localAppData != "" {
		candidates = append([]string{filepath.Join(localAppData, "Programs", "Inno Setup 6", "ISCC.exe")}, candidates...)
	}
	for _, c := range candidates {
		if fileExists(c) {
			return c
		}
	}
	return ""
}

// BuildWindowsInstaller 编译桌面端可执行文件并使用 Inno Setup 6 打包生成 Windows 测试/发布安装包。
func BuildWindowsInstaller(repoRoot string, opts WindowsBuildOptions) int {
	SetupToolPaths(repoRoot)
	if runtime.GOOS != "windows" {
		fmt.Fprintln(os.Stderr, "[build-installer] Windows 安装包编译仅支持在 Windows 环境下运行")
		return 1
	}

	if code := BuildWindowsExeWithOptions(repoRoot, opts); code != 0 {
		return code
	}

	version, err := ReadVersionName(repoRoot)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[build-installer] %v\n", err)
		return 1
	}

	appDir := filepath.Join(repoRoot, "dist", "windows")
	exePath := filepath.Join(appDir, "Mote.exe")
	if !fileExists(exePath) {
		fmt.Fprintf(os.Stderr, "[build-installer] 缺少桌面可执行文件: %s\n", exePath)
		return 1
	}

	iscc := findInnoSetupCompiler()
	if iscc == "" {
		fmt.Println("[build-installer] 未检测到 Inno Setup 6，尝试通过 winget 安装 JRSoftware.InnoSetup...")
		_ = RunStreaming("", nil, "winget", "install", "--id", "JRSoftware.InnoSetup", "-e", "--silent", "--accept-package-agreements", "--accept-source-agreements")
		iscc = findInnoSetupCompiler()
	}
	if iscc == "" {
		fmt.Fprintln(os.Stderr, "[build-installer] 未找到 Inno Setup 编译器 (ISCC.exe)，请安装 Inno Setup 6 或设置 ISCC_EXE 环境变量")
		return 1
	}

	outDir := filepath.Join(repoRoot, "dist", "installer")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "[build-installer] 创建输出目录失败: %v\n", err)
		return 1
	}
	issPath := filepath.Join(repoRoot, "docs", "scripts", "windows", "mote.iss")
	iconPath := filepath.Join(repoRoot, "docs", "installer", "assets", "Mote.ico")
	outputBaseName := fmt.Sprintf("Mote-Setup-%s", version)

	args := []string{
		fmt.Sprintf("/DMyAppVersion=%s", version),
		fmt.Sprintf("/DAppDir=%s", appDir),
		fmt.Sprintf("/DOutputDir=%s", outDir),
		fmt.Sprintf("/DSetupIconFile=%s", iconPath),
		fmt.Sprintf("/DOutputBaseName=%s", outputBaseName),
		issPath,
	}
	fmt.Printf("[build-installer] 调用 ISCC 编译安装包 (%s, v%s)...\n", outputBaseName, version)
	if err := RunStreaming(repoRoot, nil, iscc, args...); err != nil {
		fmt.Fprintf(os.Stderr, "[build-installer] ISCC 编译失败: %v\n", err)
		return 1
	}

	expectedInstaller := filepath.Join(outDir, outputBaseName+".exe")
	if !fileExists(expectedInstaller) {
		fmt.Fprintf(os.Stderr, "[build-installer] 未找到生成的安装包: %s\n", expectedInstaller)
		return 1
	}

	docsInstallerDir := filepath.Join(repoRoot, "docs", "installer")
	_ = os.MkdirAll(docsInstallerDir, 0o755)
	docsInstallerPath := filepath.Join(docsInstallerDir, fmt.Sprintf("Mote_setup_%s.exe", version))
	if err := CopyFile(expectedInstaller, docsInstallerPath); err != nil {
		fmt.Fprintf(os.Stderr, "[build-installer] 同步安装包至 docs/installer 失败: %v\n", err)
		return 1
	}

	hash, _ := Sha256File(expectedInstaller)
	fmt.Printf("[build-installer] 安装包生成成功:\n  - %s\n  - %s (已由 .gitignore 忽略)\n  - SHA256=%s\n", expectedInstaller, docsInstallerPath, hash)
	return 0
}
