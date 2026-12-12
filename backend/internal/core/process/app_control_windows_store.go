//go:build windows

package process

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

type cachedStoreDetect struct {
	at    time.Time
	info  StoreAppInfo
	found bool
}

var (
	storeDetectMu    sync.Mutex
	storeDetectCache = map[string]cachedStoreDetect{}
)

const (
	storeDetectCacheTTL = 45 * time.Second
	appxPackagesRegPath = `Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\Repository\Packages`
)

var (
	storeKernel32DLL             = windows.NewLazySystemDLL("kernel32.dll")
	procGetPackagePathByFullName = storeKernel32DLL.NewProc("GetPackagePathByFullName")
)

func resolveWindowsPowerShell() string {
	sysRoot := strings.TrimSpace(os.Getenv("SystemRoot"))
	if sysRoot == "" {
		sysRoot = `C:\Windows`
	}
	cand := filepath.Join(sysRoot, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	if st, err := os.Stat(cand); err == nil && !st.IsDir() {
		return cand
	}
	return "powershell.exe"
}

func psSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func detectStoreAppPlatform(packageNames []string, appIDPrefixes []string, subExeNames []string) (StoreAppInfo, bool) {
	if len(packageNames) == 0 && len(appIDPrefixes) == 0 {
		return StoreAppInfo{}, false
	}
	cacheKey := strings.Join(packageNames, ",") + "|" + strings.Join(appIDPrefixes, ",") + "|" + strings.Join(subExeNames, ",")
	storeDetectMu.Lock()
	if hit, ok := storeDetectCache[cacheKey]; ok && time.Since(hit.at) < storeDetectCacheTTL {
		storeDetectMu.Unlock()
		return hit.info, hit.found
	}
	storeDetectMu.Unlock()

	info, found := detectStoreAppNative(packageNames, appIDPrefixes, subExeNames)

	storeDetectMu.Lock()
	storeDetectCache[cacheKey] = cachedStoreDetect{at: time.Now(), info: info, found: found}
	storeDetectMu.Unlock()
	return info, found
}

type parsedAppxEntry struct {
	fullName    string
	pkgName     string
	version     string
	familyName  string
	installPath string
}

// detectStoreAppNative 直接枚举本机用户 Appx 注册表仓库并解析 AppxManifest.xml，彻底免除启动 PowerShell 子进程（<1ms vs ~1500ms）。
func detectStoreAppNative(packageNames []string, appIDPrefixes []string, subExeNames []string) (StoreAppInfo, bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, appxPackagesRegPath, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return StoreAppInfo{}, false
	}
	defer func() { _ = k.Close() }()

	subNames, err := k.ReadSubKeyNames(-1)
	if err != nil || len(subNames) == 0 {
		return StoreAppInfo{}, false
	}

	exactNames := make([]string, 0, len(packageNames))
	for _, n := range packageNames {
		if t := strings.ToLower(strings.TrimSpace(n)); t != "" {
			exactNames = append(exactNames, t)
		}
	}
	prefixes := make([]string, 0, len(appIDPrefixes))
	for _, p := range appIDPrefixes {
		if t := strings.ToLower(strings.TrimSpace(p)); t != "" {
			prefixes = append(prefixes, t)
		}
	}

	var bestExact *parsedAppxEntry
	var bestPrefix *parsedAppxEntry
	for _, fullName := range subNames {
		pkgName, version, familyName, ok := parseAppxFullName(fullName)
		if !ok {
			continue
		}
		lowName := strings.ToLower(pkgName)
		lowFamily := strings.ToLower(familyName)

		exactHit := false
		for _, want := range exactNames {
			if lowName == want {
				exactHit = true
				break
			}
		}
		if exactHit {
			cand := parsedAppxEntry{fullName: fullName, pkgName: pkgName, version: version, familyName: familyName}
			if bestExact == nil || compareDottedVersion(cand.version, bestExact.version) > 0 {
				bestExact = &cand
			}
			continue
		}
		if bestExact != nil {
			continue
		}
		for _, pf := range prefixes {
			if strings.HasPrefix(lowName, pf) || strings.HasPrefix(lowFamily, pf) {
				cand := parsedAppxEntry{fullName: fullName, pkgName: pkgName, version: version, familyName: familyName}
				if bestPrefix == nil || compareDottedVersion(cand.version, bestPrefix.version) > 0 {
					bestPrefix = &cand
				}
				break
			}
		}
	}

	chosen := bestExact
	if chosen == nil {
		chosen = bestPrefix
	}
	if chosen == nil {
		return StoreAppInfo{}, false
	}

	chosen.installPath = readAppxInstallLocation(chosen.fullName)
	appID := resolveAppxApplicationID(chosen.installPath)
	aumid := ""
	if chosen.familyName != "" {
		if appID == "" {
			appID = "App"
		}
		aumid = chosen.familyName + "!" + appID
	}

	info := StoreAppInfo{
		AppUserModelID:  aumid,
		PackageName:     chosen.pkgName,
		PackageFamily:   chosen.familyName,
		Version:         chosen.version,
		InstallLocation: chosen.installPath,
	}
	if info.InstallLocation != "" {
		info.MainExePath = findStoreMainExe(info.InstallLocation, subExeNames)
	}
	if info.AppUserModelID == "" && info.InstallLocation == "" {
		return StoreAppInfo{}, false
	}
	return info, true
}

// parseAppxFullName 解析标准 Windows PackageFullName：<Name>_<Version>_<Arch>_<ResourceId>_<PublisherId>。
func parseAppxFullName(fullName string) (pkgName, version, familyName string, ok bool) {
	parts := strings.Split(fullName, "_")
	if len(parts) < 5 {
		return "", "", "", false
	}
	pkgName = strings.TrimSpace(parts[0])
	version = strings.TrimSpace(parts[1])
	pubID := strings.TrimSpace(parts[len(parts)-1])
	if pkgName == "" || pubID == "" {
		return "", "", "", false
	}
	return pkgName, version, pkgName + "_" + pubID, true
}

func compareDottedVersion(a, b string) int {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var va, vb int
		if i < len(pa) {
			va, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			vb, _ = strconv.Atoi(pb[i])
		}
		if va != vb {
			if va > vb {
				return 1
			}
			return -1
		}
	}
	return strings.Compare(a, b)
}

func readAppxInstallLocation(fullName string) string {
	sub, err := registry.OpenKey(registry.CURRENT_USER, appxPackagesRegPath+`\`+fullName, registry.QUERY_VALUE)
	if err == nil {
		val, _, vErr := sub.GetStringValue("PackageRootFolder")
		_ = sub.Close()
		if vErr == nil && strings.TrimSpace(val) != "" {
			return strings.TrimSpace(val)
		}
	}
	// 兜底调用 kernel32!GetPackagePathByFullName
	if procGetPackagePathByFullName.Find() == nil {
		if fn16, convErr := syscall.UTF16PtrFromString(fullName); convErr == nil {
			var length uint32
			r1, _, _ := procGetPackagePathByFullName.Call(uintptr(unsafe.Pointer(fn16)), uintptr(unsafe.Pointer(&length)), 0)
			const errInsufficientBuffer = 122
			if r1 == errInsufficientBuffer && length > 0 && length <= 4096 {
				buf := make([]uint16, length)
				r2, _, _ := procGetPackagePathByFullName.Call(uintptr(unsafe.Pointer(fn16)), uintptr(unsafe.Pointer(&length)), uintptr(unsafe.Pointer(&buf[0])))
				if r2 == 0 {
					return strings.TrimSpace(syscall.UTF16ToString(buf))
				}
			}
		}
	}
	return ""
}

func resolveAppxApplicationID(installLocation string) string {
	if strings.TrimSpace(installLocation) == "" {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(installLocation, "AppxManifest.xml"))
	if err != nil || len(raw) == 0 {
		return ""
	}
	var manifest struct {
		Applications struct {
			Application []struct {
				ID string `xml:"Id,attr"`
			} `xml:"Application"`
		} `xml:"Applications"`
	}
	if xml.Unmarshal(raw, &manifest) != nil {
		return ""
	}
	for _, app := range manifest.Applications.Application {
		if id := strings.TrimSpace(app.ID); id != "" {
			return id
		}
	}
	return ""
}

func findStoreMainExe(installLocation string, subExeNames []string) string {
	searchDirs := []string{
		filepath.Join(installLocation, "app"),
		installLocation,
	}
	for _, dir := range searchDirs {
		for _, name := range subExeNames {
			cand := filepath.Join(dir, name)
			if st, err := os.Stat(cand); err == nil && !st.IsDir() {
				return cand
			}
		}
	}
	return ""
}

func launchStoreAppPlatform(ctx context.Context, aumid string) error {
	clean := strings.TrimSpace(aumid)
	if clean == "" || strings.ContainsAny(clean, "\r\n\"'") {
		return errors.New("无效的 Windows Store AppUserModelId")
	}
	script := fmt.Sprintf(
		"try { $target='shell:AppsFolder\\' + %s; Start-Process -FilePath $target -ErrorAction Stop | Out-Null } catch { Write-Output $_.Exception.Message; exit 1 }",
		psSingleQuote(clean),
	)
	runCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, code, err := RunCaptureWithEnv(
		runCtx,
		resolveWindowsPowerShell(),
		[]string{"-WindowStyle", "Hidden", "-NonInteractive", "-NoProfile", "-Command", script},
		nil,
		nil,
		8*1024,
	)
	if err != nil || code != 0 {
		msg := strings.TrimSpace(string(out))
		if msg == "" && err != nil {
			msg = err.Error()
		}
		return fmt.Errorf("通过系统 Store 入口启动失败 (%s): %s", clean, msg)
	}
	return nil
}

func launchCommandInTerminalPlatform(workDir string, command string, extraEnv []string, removeEnv []string) error {
	if strings.HasPrefix(command, "$env:MOTE_INSTANCE=") {
		// 直接创建独立控制台，避免终端宿主转交命令后丢失进程归属。
		cmd := exec.Command(resolveWindowsPowerShell(), "-NoProfile", "-Command", command)
		cmd.Dir = workDir
		cmd.Env = filterAndAppendEnv(os.Environ(), removeEnv, extraEnv)
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE}
		if err := cmd.Start(); err != nil {
			return err
		}
		defer cmd.Process.Release()
		return waitTerminalChild(uint32(cmd.Process.Pid))
	}
	envLines := make([]string, 0, len(removeEnv)+len(extraEnv)+2)
	for _, rk := range removeEnv {
		cleanKey := strings.TrimSpace(rk)
		if cleanKey == "" || strings.ContainsAny(cleanKey, " ;'\"`$\r\n") {
			continue
		}
		envLines = append(envLines, fmt.Sprintf("Remove-Item Env:%s -ErrorAction SilentlyContinue", cleanKey))
	}
	for _, kv := range extraEnv {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || strings.TrimSpace(k) == "" {
			continue
		}
		envLines = append(envLines, fmt.Sprintf("$env:%s=%s", strings.TrimSpace(k), psSingleQuote(v)))
	}
	if workDir != "" {
		envLines = append(envLines, fmt.Sprintf("Set-Location -LiteralPath %s", psSingleQuote(workDir)))
	}
	envLines = append(envLines, command)
	psPayload := strings.Join(envLines, "; ")

	if wtPath, err := exec.LookPath("wt.exe"); err == nil {
		args := []string{}
		if workDir != "" {
			args = append(args, "-d", workDir)
		}
		args = append(args, resolveWindowsPowerShell(), "-NoExit", "-Command", psPayload)
		_, lErr := LaunchDetached(wtPath, args)
		return lErr
	}
	_, err := LaunchDetached(resolveWindowsPowerShell(), []string{"-NoExit", "-Command", psPayload})
	return err
}

// 新控制台也会产生控制台宿主进程，不能将它当作 CLI 已启动的证据。
func waitTerminalChild(shell uint32) error {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !isPIDRunningPlatform(shell) {
			return errors.New("终端已退出，请检查 CLI 是否安装及启动参数")
		}
		for _, entry := range snapshotWindowsProcessesFresh() {
			if entry.ppid == shell && entry.name != "conhost.exe" && entry.name != "openconsole.exe" && isPIDRunningPlatform(entry.pid) {
				return nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("等待终端启动 CLI 超时，请检查终端输出")
}
