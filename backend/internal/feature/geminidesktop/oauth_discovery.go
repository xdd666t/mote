package geminidesktop

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/oauth"
	"mote/backend/internal/core/process"
)

const (
	discoveryCacheDocKey        = "oauth_discovery_v1"
	defaultDesktopOAuthClientID = "839509190550-l232s7lupkp6f57818eshd7u4sl4920h.apps.googleusercontent.com"
)

// defaultDesktopOAuthSecretMask stores the installed desktop OAuth client secret XOR 0x5a.
var defaultDesktopOAuthSecretMask = []byte{
	0x1d, 0x15, 0x19, 0x09, 0x0a, 0x02, 0x77, 0x39, 0x3e, 0x3f, 0x38, 0x6a,
	0x1d, 0x19, 0x31, 0x0e, 0x17, 0x16, 0x03, 0x1c, 0x0e, 0x1f, 0x32, 0x11,
	0x1b, 0x69, 0x6b, 0x2a, 0x32, 0x1c, 0x19, 0x18, 0x08, 0x29, 0x34,
}

func defaultDesktopOAuthClientSecret() string {
	buf := make([]byte, len(defaultDesktopOAuthSecretMask))
	for i, b := range defaultDesktopOAuthSecretMask {
		buf[i] = b ^ 0x5a
	}
	return string(buf)
}

func builtinOAuthPair() oauthCandidatePair {
	return oauthCandidatePair{
		ClientID:     defaultDesktopOAuthClientID,
		ClientSecret: defaultDesktopOAuthClientSecret(),
	}
}

func appendUniqueOAuthPairs(dst []oauthCandidatePair, src ...oauthCandidatePair) []oauthCandidatePair {
	seen := make(map[string]bool, len(dst)+len(src))
	for _, p := range dst {
		if p.ClientID != "" {
			seen[p.ClientID+"\x00"+p.ClientSecret] = true
		}
	}
	for _, p := range src {
		if p.ClientID == "" {
			continue
		}
		k := p.ClientID + "\x00" + p.ClientSecret
		if !seen[k] {
			seen[k] = true
			dst = append(dst, p)
		}
	}
	return dst
}

type oauthCandidatePair struct {
	ClientID     string
	ClientSecret string
	SourcePath   string
	SourceSize   int64
	SourceMod    int64
}

type oauthCandidates struct {
	Pairs []oauthCandidatePair
}

func (c oauthCandidates) primary() oauthClientConfig {
	if len(c.Pairs) == 0 {
		return oauthClientConfig{}
	}
	return oauthClientConfig{
		ClientID:     c.Pairs[0].ClientID,
		ClientSecret: c.Pairs[0].ClientSecret,
	}
}

func (c oauthCandidates) secretsForClient(cid string) []string {
	var out []string
	seen := make(map[string]bool)
	for _, p := range c.Pairs {
		if p.ClientID == cid && !seen[p.ClientSecret] {
			seen[p.ClientSecret] = true
			out = append(out, p.ClientSecret)
		}
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

func (p *Plugin) discoverOAuthClient(creds Credentials) (oauthClientConfig, error) {
	cands, err := p.resolveOAuthCandidates(context.Background(), creds)
	if err != nil {
		return oauthClientConfig{}, err
	}
	return cands.primary(), nil
}

func (p *Plugin) resolveOAuthCandidates(ctx context.Context, creds Credentials) (oauthCandidates, error) {
	if p == nil {
		return oauthCandidates{}, errors.New("geminidesktop plugin nil")
	}
	cid := strings.TrimSpace(creds.ClientID)
	csec := strings.TrimSpace(creds.ClientSecret)
	if cid != "" {
		if csec != "" {
			return oauthCandidates{Pairs: []oauthCandidatePair{{ClientID: cid, ClientSecret: csec}}}, nil
		}
		var pairs []oauthCandidatePair
		if cid == defaultDesktopOAuthClientID {
			pairs = appendUniqueOAuthPairs(pairs, builtinOAuthPair())
		}
		if cached, ok := p.cachedOrScannedBundleCandidates(ctx); ok {
			for _, bp := range cached.Pairs {
				if bp.ClientSecret != "" {
					pairs = appendUniqueOAuthPairs(pairs, oauthCandidatePair{
						ClientID: cid, ClientSecret: bp.ClientSecret,
						SourcePath: bp.SourcePath, SourceSize: bp.SourceSize, SourceMod: bp.SourceMod,
					})
				}
			}
		}
		pairs = appendUniqueOAuthPairs(pairs, oauthCandidatePair{
			ClientID: cid, ClientSecret: defaultDesktopOAuthClientSecret(),
		}, oauthCandidatePair{ClientID: cid, ClientSecret: ""})
		return oauthCandidates{Pairs: pairs}, nil
	}

	if envID := strings.TrimSpace(os.Getenv(oauthEnvClientID)); envID != "" {
		envSec := strings.TrimSpace(os.Getenv(oauthEnvClientSecret))
		if envSec == "" && envID == defaultDesktopOAuthClientID {
			envSec = defaultDesktopOAuthClientSecret()
		}
		return oauthCandidates{Pairs: []oauthCandidatePair{{
			ClientID:     envID,
			ClientSecret: envSec,
		}}}, nil
	}

	if p.svc.Host != nil && strings.TrimSpace(p.svc.Host.Paths().DataDir) != "" {
		dataDir := p.svc.Host.Paths().DataDir
		cfgPath := filepath.Join(dataDir, "gemini_desktop_oauth.json")
		if raw, err := os.ReadFile(cfgPath); err == nil {
			var cfg oauthClientConfig
			if json.Unmarshal(raw, &cfg) == nil && strings.TrimSpace(cfg.ClientID) != "" {
				cidCfg := strings.TrimSpace(cfg.ClientID)
				secCfg := strings.TrimSpace(cfg.ClientSecret)
				if secCfg == "" && cidCfg == defaultDesktopOAuthClientID {
					secCfg = defaultDesktopOAuthClientSecret()
				}
				return oauthCandidates{Pairs: []oauthCandidatePair{{
					ClientID:     cidCfg,
					ClientSecret: secCfg,
				}}}, nil
			}
		}
		var ext oauthClientConfig
		if oauth.ReadExternalOAuthClientsSection(dataDir, PlatformID, &ext) && strings.TrimSpace(ext.ClientID) != "" {
			cidExt := strings.TrimSpace(ext.ClientID)
			secExt := strings.TrimSpace(ext.ClientSecret)
			if secExt == "" && cidExt == defaultDesktopOAuthClientID {
				secExt = defaultDesktopOAuthClientSecret()
			}
			return oauthCandidates{Pairs: []oauthCandidatePair{{
				ClientID:     cidExt,
				ClientSecret: secExt,
			}}}, nil
		}
	}

	hasCustomPath := p.svc.Store != nil && strings.TrimSpace(p.svc.Store.GetGlobalSettings(ctx).CustomClientPaths[PlatformID]) != ""
	var pairs []oauthCandidatePair
	if !hasCustomPath {
		// 内置官方桌面端 OAuth 客户端优先，避免包内存在多个内部 ClientID 或秘密字面量未明文落盘时触发 403/400。
		pairs = appendUniqueOAuthPairs(pairs, builtinOAuthPair())
	}
	if cands, ok := p.cachedOrScannedBundleCandidates(ctx); ok && len(cands.Pairs) > 0 {
		for _, bp := range cands.Pairs {
			if bp.ClientSecret != "" || hasCustomPath {
				pairs = appendUniqueOAuthPairs(pairs, bp)
			}
		}
	}
	pairs = appendUniqueOAuthPairs(pairs, builtinOAuthPair())
	return oauthCandidates{Pairs: pairs}, nil
}

func (p *Plugin) cachedOrScannedBundleCandidates(ctx context.Context) (oauthCandidates, bool) {
	p.oauthDiscoveryMu.Lock()
	defer p.oauthDiscoveryMu.Unlock()

	if p.discoveredVerified != nil {
		return oauthCandidates{Pairs: []oauthCandidatePair{*p.discoveredVerified}}, true
	}
	if len(p.discoveredPairs) > 0 {
		cp := append([]oauthCandidatePair(nil), p.discoveredPairs...)
		return oauthCandidates{Pairs: cp}, true
	}

	if p.svc.Store != nil && p.svc.Host != nil {
		if raw, ok, _ := p.svc.Store.GetRawDocument(ctx, discoveryCacheDocKey); ok && raw != "" {
			var doc struct {
				CIDSealed, SecSealed, SrcPath string
				SrcSize, SrcMod               int64
			}
			if json.Unmarshal([]byte(raw), &doc) == nil {
				cid := strings.TrimSpace(p.svc.Host.OpenSecret(doc.CIDSealed))
				sec := strings.TrimSpace(p.svc.Host.OpenSecret(doc.SecSealed))
				if cid != "" && doc.SrcPath != "" {
					if st, err := os.Stat(doc.SrcPath); err == nil && st.Size() == doc.SrcSize && st.ModTime().Unix() == doc.SrcMod {
						pair := oauthCandidatePair{
							ClientID: cid, ClientSecret: sec,
							SourcePath: doc.SrcPath, SourceSize: doc.SrcSize, SourceMod: doc.SrcMod,
						}
						p.discoveredVerified = &pair
						return oauthCandidates{Pairs: []oauthCandidatePair{pair}}, true
					}
				}
			}
		}
	}

	homeDir, localApp, isolated := "", "", false
	if p.svc.Host != nil {
		homeDir = p.svc.Host.HomeDir()
		localApp = p.svc.Host.LocalAppDir()
		isolated = p.svc.Host.IsolatedHost()
	}
	var customPath string
	if p.svc.Store != nil {
		customPath = p.svc.Store.GetGlobalSettings(ctx).CustomClientPaths[PlatformID]
	}

	roots := discoverAppBundleRoots(runtime.GOOS, homeDir, localApp, isolated, customPath)
	cands, ok := probeBundleOAuthCandidates(roots)
	if ok && len(cands.Pairs) > 0 {
		p.discoveredPairs = append([]oauthCandidatePair(nil), cands.Pairs...)
		return cands, true
	}
	return oauthCandidates{}, false
}

func (p *Plugin) lockVerifiedOAuthClient(ctx context.Context, pair oauthCandidatePair) {
	if p == nil || strings.TrimSpace(pair.ClientID) == "" {
		return
	}
	p.oauthDiscoveryMu.Lock()
	cp := pair
	p.discoveredVerified = &cp
	p.oauthDiscoveryMu.Unlock()

	if p.svc.Store != nil && p.svc.Host != nil && pair.SourcePath != "" {
		cidS, _ := p.svc.Host.SealSecret(pair.ClientID)
		secS := ""
		if pair.ClientSecret != "" {
			secS, _ = p.svc.Host.SealSecret(pair.ClientSecret)
		}
		raw, _ := json.Marshal(map[string]any{
			"CIDSealed": cidS,
			"SecSealed": secS,
			"SrcPath":   pair.SourcePath,
			"SrcSize":   pair.SourceSize,
			"SrcMod":    pair.SourceMod,
		})
		_ = p.svc.Store.PutRawDocument(ctx, discoveryCacheDocKey, string(raw))
	}
}

func discoverAppBundleRoots(goos, homeDir, localApp string, isolated bool, customAppPath string) []string {
	var bundles []string
	if clean := strings.TrimSpace(customAppPath); clean != "" {
		slashed := filepath.ToSlash(clean)
		if idx := strings.Index(strings.ToLower(slashed), ".app"); idx > 0 {
			bundles = append(bundles, filepath.FromSlash(slashed[:idx+4]))
		} else {
			bundles = append(bundles, clean)
			bundles = append(bundles, filepath.Dir(clean))
		}
	}
	switch goos {
	case "darwin":
		if !isolated {
			bundles = append(bundles, "/Applications/Gemini.app", "/Applications/Google Gemini.app")
		}
		if strings.TrimSpace(homeDir) != "" {
			bundles = append(
				bundles,
				filepath.Join(homeDir, "Applications", "Gemini.app"),
				filepath.Join(homeDir, "Applications", "Google Gemini.app"),
			)
		}
		if !isolated {
			if found := findMacBundleByIdentifier(macBundleID); found != "" {
				bundles = append(bundles, found)
			}
		}
	case "windows":
		if strings.TrimSpace(localApp) != "" {
			bundles = append(bundles,
				filepath.Join(localApp, "Google", "Gemini"),
				filepath.Join(localApp, "Programs", "Gemini"),
				filepath.Join(localApp, "Gemini"),
			)
		}
		if !isolated {
			if pf := strings.TrimSpace(os.Getenv("PROGRAMFILES")); pf != "" {
				bundles = append(bundles,
					filepath.Join(pf, "Google", "Gemini"),
					filepath.Join(pf, "Gemini"),
				)
			}
		}
	}
	seen := make(map[string]struct{}, len(bundles))
	var out []string
	for _, b := range bundles {
		c := filepath.Clean(strings.TrimSpace(b))
		if c == "" || c == "." {
			continue
		}
		k := strings.ToLower(c)
		if _, dup := seen[k]; dup {
			continue
		}
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			seen[k] = struct{}{}
			out = append(out, c)
		}
	}
	return out
}

func findMacBundleByIdentifier(bundleID string) string {
	if runtime.GOOS != "darwin" || strings.TrimSpace(bundleID) == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	res, err := process.RunCaptured(ctx, process.CaptureOptions{
		Name:           "mdfind-gemini-bundle",
		Executable:     "/usr/bin/mdfind",
		Args:           []string{"kMDItemCFBundleIdentifier == '" + bundleID + "'"},
		MaxOutputBytes: 16 * 1024,
	})
	if err != nil || res.ExitCode != 0 {
		return ""
	}
	for _, line := range strings.Split(string(res.Stdout), "\n") {
		p := strings.TrimSpace(line)
		if p != "" && hostenv.AppTargetExists(p) {
			return p
		}
	}
	return ""
}

func probeMacOSBundleOAuthClient(homeDir string, isolated bool, customAppPath string) (oauthClientConfig, bool) {
	roots := discoverAppBundleRoots("darwin", homeDir, "", isolated, customAppPath)
	cands, ok := probeBundleOAuthCandidates(roots)
	if !ok {
		return oauthClientConfig{}, false
	}
	return cands.primary(), true
}

type oauthFileHit struct {
	Path string
	Size int64
	Mod  int64
	CIDs []string
	Secs []string
}

func probeBundleOAuthCandidates(roots []string) (oauthCandidates, bool) {
	var hits []oauthFileHit
	seenFiles := make(map[string]bool)

	recordFile := func(path string) {
		clean := filepath.Clean(path)
		if seenFiles[clean] {
			return
		}
		seenFiles[clean] = true
		cids, secs, sz, mod := scanFileForOAuth(clean)
		if len(cids) > 0 || len(secs) > 0 {
			hits = append(hits, oauthFileHit{Path: clean, Size: sz, Mod: mod, CIDs: cids, Secs: secs})
		}
	}

	recordPlist := func(plistPath string) {
		clean := filepath.Clean(plistPath)
		if seenFiles[clean] {
			return
		}
		seenFiles[clean] = true
		cids, secs, sz, mod := scanFileForOAuth(clean)
		if cid := extractGoogleServiceClientID(clean); cid != "" {
			cids = prependUnique(cids, cid)
		}
		if len(cids) > 0 || len(secs) > 0 {
			hits = append(hits, oauthFileHit{Path: clean, Size: sz, Mod: mod, CIDs: cids, Secs: secs})
		}
	}

	for _, clean := range roots {
		// 1. 优先扫描 Contents/MacOS 主可执行文件（同时包含 ClientID 与 ClientSecret）
		macOSDir := filepath.Join(clean, "Contents", "MacOS")
		if entries, err := os.ReadDir(macOSDir); err == nil {
			for _, e := range entries {
				if !e.IsDir() && e.Type()&os.ModeSymlink == 0 {
					recordFile(filepath.Join(macOSDir, e.Name()))
				}
			}
		}

		// 2. 扫描 GoogleService-Info.plist 与 Info.plist（含 binary plist）
		plistCandidates := []string{
			filepath.Join(clean, "Contents", "Resources", "GoogleService-Info.plist"),
		}
		if matches, gErr := filepath.Glob(filepath.Join(clean, "Contents", "Resources", "*.bundle", "GoogleService-Info.plist")); gErr == nil {
			plistCandidates = append(plistCandidates, matches...)
		}
		if matches, gErr := filepath.Glob(filepath.Join(clean, "Contents", "PlugIns", "*", "Contents", "Resources", "GoogleService-Info.plist")); gErr == nil {
			plistCandidates = append(plistCandidates, matches...)
		}
		plistCandidates = append(plistCandidates, filepath.Join(clean, "Contents", "Info.plist"))
		for _, plistPath := range plistCandidates {
			recordPlist(plistPath)
		}

		// 3. 递归扫描 Frameworks / PlugIns / Helpers / Library / Resources（跳过媒体与字体文件）
		scanDirs := []string{
			filepath.Join(clean, "Contents", "Frameworks"),
			filepath.Join(clean, "Contents", "PlugIns"),
			filepath.Join(clean, "Contents", "Helpers"),
			filepath.Join(clean, "Contents", "Library"),
			filepath.Join(clean, "Contents", "Resources"),
		}
		if !hostenv.FileExistsRegular(filepath.Join(clean, "Contents", "Info.plist")) {
			// 非 .app 目录（如 Windows 安装目录）
			scanDirs = []string{clean}
		}
		walked := 0
		for _, dir := range scanDirs {
			if st, err := os.Stat(dir); err != nil || !st.IsDir() {
				continue
			}
			_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, wErr error) error {
				if wErr != nil || walked >= 4096 {
					return nil
				}
				if d.Type()&os.ModeSymlink != 0 {
					if d.IsDir() {
						return filepath.SkipDir
					}
					return nil
				}
				if d.IsDir() {
					return nil
				}
				if shouldSkipAssetScan(path) {
					return nil
				}
				walked++
				if strings.HasSuffix(strings.ToLower(path), ".plist") {
					recordPlist(path)
				} else {
					recordFile(path)
				}
				return nil
			})
		}
	}

	return buildOAuthCandidatePairs(hits)
}
