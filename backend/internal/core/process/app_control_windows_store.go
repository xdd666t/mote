//go:build windows

package process

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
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

const storeDetectCacheTTL = 45 * time.Second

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
	cacheKey := strings.Join(packageNames, ",") + "|" + strings.Join(appIDPrefixes, ",")
	storeDetectMu.Lock()
	if hit, ok := storeDetectCache[cacheKey]; ok && time.Since(hit.at) < storeDetectCacheTTL {
		storeDetectMu.Unlock()
		return hit.info, hit.found
	}
	storeDetectMu.Unlock()

	pkgArr := make([]string, 0, len(packageNames))
	for _, p := range packageNames {
		if t := strings.TrimSpace(p); t != "" {
			pkgArr = append(pkgArr, psSingleQuote(t))
		}
	}
	prefixArr := make([]string, 0, len(appIDPrefixes))
	for _, p := range appIDPrefixes {
		if t := strings.TrimSpace(p); t != "" {
			prefixArr = append(prefixArr, psSingleQuote(t))
		}
	}

	script := fmt.Sprintf(`
[Console]::OutputEncoding=[System.Text.Encoding]::UTF8
$OutputEncoding=[System.Text.Encoding]::UTF8
$pkgNames=@(%s)
$prefixes=@(%s)
$pkg=$null
foreach ($n in $pkgNames) {
  $found = Get-AppxPackage -Name $n -ErrorAction SilentlyContinue | Sort-Object Version -Descending | Select-Object -First 1
  if ($found) { $pkg = $found; break }
}
if (-not $pkg) {
  $allPkgs = Get-AppxPackage -ErrorAction SilentlyContinue
  foreach ($pf in $prefixes) {
    $found = $allPkgs | Where-Object { $_.Name -like ($pf + '*') -or $_.PackageFamilyName -like ($pf + '*') } | Sort-Object Version -Descending | Select-Object -First 1
    if ($found) { $pkg = $found; break }
  }
}
$aumid=''
try {
  $apps = Get-StartApps -ErrorAction SilentlyContinue
  if ($pkg -and $pkg.PackageFamilyName) {
    $match = $apps | Where-Object { $_.AppID -like ($pkg.PackageFamilyName + '!*') } | Select-Object -First 1
    if ($match) { $aumid = [string]$match.AppID }
  }
  if (-not $aumid) {
    foreach ($pf in $prefixes) {
      $match = $apps | Where-Object { $_.AppID -like ($pf + '*') } | Select-Object -First 1
      if ($match) { $aumid = [string]$match.AppID; break }
    }
  }
} catch {}
if (-not $aumid -and $pkg -and $pkg.PackageFamilyName) {
  $aumid = $pkg.PackageFamilyName + '!App'
}
if (-not $pkg -and -not $aumid) { exit 0 }
$obj = [ordered]@{
  aumid = $aumid
  packageName = if ($pkg) { [string]$pkg.Name } else { '' }
  packageFamily = if ($pkg) { [string]$pkg.PackageFamilyName } else { '' }
  version = if ($pkg) { [string]$pkg.Version } else { '' }
  installLocation = if ($pkg) { [string]$pkg.InstallLocation } else { '' }
}
$obj | ConvertTo-Json -Compress
`, strings.Join(pkgArr, ","), strings.Join(prefixArr, ","))

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	out, _, err := RunCaptureWithEnv(
		ctx,
		resolveWindowsPowerShell(),
		[]string{"-WindowStyle", "Hidden", "-NonInteractive", "-NoProfile", "-Command", script},
		nil,
		nil,
		32*1024,
	)

	var info StoreAppInfo
	found := false
	if err == nil {
		raw := strings.TrimSpace(string(out))
		if idx := strings.IndexByte(raw, '{'); idx >= 0 {
			var doc struct {
				AUMID           string `json:"aumid"`
				PackageName     string `json:"packageName"`
				PackageFamily   string `json:"packageFamily"`
				Version         string `json:"version"`
				InstallLocation string `json:"installLocation"`
			}
			if json.Unmarshal([]byte(raw[idx:]), &doc) == nil && (doc.AUMID != "" || doc.InstallLocation != "") {
				info = StoreAppInfo{
					AppUserModelID:  strings.TrimSpace(doc.AUMID),
					PackageName:     strings.TrimSpace(doc.PackageName),
					PackageFamily:   strings.TrimSpace(doc.PackageFamily),
					Version:         strings.TrimSpace(doc.Version),
					InstallLocation: strings.TrimSpace(doc.InstallLocation),
				}
				if info.InstallLocation != "" {
					info.MainExePath = findStoreMainExe(info.InstallLocation, subExeNames)
				}
				found = true
			}
		}
	}

	storeDetectMu.Lock()
	storeDetectCache[cacheKey] = cachedStoreDetect{at: time.Now(), info: info, found: found}
	storeDetectMu.Unlock()
	return info, found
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
