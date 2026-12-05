package aihub

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const (
	oauthClientsFileName     = "oauth_clients.json"
	oauthDiscoveryStorageKey = "aihub_oauth_discovery_v1"
	agAICodeScopeMarker      = "https://www.googleapis.com/auth/aicode"
	oauthScanChunkBytes      = 1024 * 1024
	oauthScanOverlapBytes    = 512
	oauthMaxSmallFileBytes   = 32 * 1024 * 1024
)

var (
	reGoogleClientID     = regexp.MustCompile(`\d{10,15}-[a-z0-9]{20,40}\.apps\.googleusercontent\.com`)
	reGoogleClientSecret = regexp.MustCompile(`GOCSPX-[A-Za-z0-9_-]{28}`)
)

type externalOAuthClientsFile struct {
	Antigravity struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	} `json:"antigravity"`
	Codex struct {
		ClientID string `json:"client_id"`
	} `json:"codex"`
}

type cachedOAuthDiscoveryDoc struct {
	AGClientIDSealed     string `json:"agClientIdSealed,omitempty"`
	AGClientSecretSealed string `json:"agClientSecretSealed,omitempty"`
	AGSourcePath         string `json:"agSourcePath,omitempty"`
	AGSourceSize         int64  `json:"agSourceSize,omitempty"`
	AGSourceModUnix      int64  `json:"agSourceModUnix,omitempty"`
	CodexClientIDSealed  string `json:"codexClientIdSealed,omitempty"`
	CodexSourcePath      string `json:"codexSourcePath,omitempty"`
	CodexSourceSize      int64  `json:"codexSourceSize,omitempty"`
	CodexSourceModUnix   int64  `json:"codexSourceModUnix,omitempty"`
}

type resolvedAGOAuthCandidates struct {
	ClientID         string
	Secrets          []string
	Verified         bool
	SourcePath       string
	SourceSize       int64
	SourceModUnix    int64
}

func (r *Runtime) externalOAuthClientsPath() string {
	if strings.TrimSpace(r.paths.DataDir) == "" {
		return ""
	}
	return filepath.Join(r.paths.DataDir, oauthClientsFileName)
}

func (r *Runtime) readExternalOAuthClientsFile() (externalOAuthClientsFile, bool) {
	p := r.externalOAuthClientsPath()
	if p == "" {
		return externalOAuthClientsFile{}, false
	}
	raw, err := os.ReadFile(p)
	if err != nil || len(raw) == 0 {
		return externalOAuthClientsFile{}, false
	}
	var doc externalOAuthClientsFile
	if json.Unmarshal(raw, &doc) != nil {
		return externalOAuthClientsFile{}, false
	}
	return doc, true
}

func (r *Runtime) loadDiscoveryCacheDoc() (cachedOAuthDiscoveryDoc, bool) {
	if r.store == nil {
		return cachedOAuthDiscoveryDoc{}, false
	}
	raw, ok, err := r.store.GetDocument(context.Background(), aihubNamespace, oauthDiscoveryStorageKey)
	if err != nil || !ok || strings.TrimSpace(raw) == "" {
		return cachedOAuthDiscoveryDoc{}, false
	}
	var doc cachedOAuthDiscoveryDoc
	if json.Unmarshal([]byte(raw), &doc) != nil {
		return cachedOAuthDiscoveryDoc{}, false
	}
	return doc, true
}

func (r *Runtime) saveDiscoveryCacheDoc(doc cachedOAuthDiscoveryDoc) {
	if r.store == nil {
		return
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return
	}
	_ = r.store.PutDocument(context.Background(), aihubNamespace, oauthDiscoveryStorageKey, string(raw), time.Now().UnixMilli())
}

func (r *Runtime) antigravityInstallRoots() []string {
	seen := make(map[string]struct{})
	var roots []string
	add := func(dir string) {
		clean := filepath.Clean(strings.TrimSpace(dir))
		if clean == "" || clean == "." {
			return
		}
		key := strings.ToLower(clean)
		if _, exists := seen[key]; exists {
			return
		}
		if st, err := os.Stat(clean); err == nil && st.IsDir() {
			seen[key] = struct{}{}
			roots = append(roots, clean)
		}
	}

	r.mu.RLock()
	for _, k := range []string{PlatformAntigravity, "antigravity_ide"} {
		if exe := strings.TrimSpace(r.state.Settings.CustomClientPaths[k]); exe != "" {
			add(filepath.Dir(exe))
			add(filepath.Dir(filepath.Dir(exe)))
		}
	}
	r.mu.RUnlock()

	switch runtime.GOOS {
	case "windows":
		if r.localAppDir != "" {
			add(filepath.Join(r.localAppDir, "Programs", "Antigravity"))
			add(filepath.Join(r.localAppDir, "Antigravity"))
			add(filepath.Join(r.localAppDir, "Programs", "Antigravity IDE"))
		}
		if !r.isolatedHost {
			if pf := strings.TrimSpace(os.Getenv("PROGRAMFILES")); pf != "" {
				add(filepath.Join(pf, "Antigravity"))
				add(filepath.Join(pf, "Antigravity IDE"))
			}
			if pf86 := strings.TrimSpace(os.Getenv("PROGRAMFILES(X86)")); pf86 != "" {
				add(filepath.Join(pf86, "Antigravity"))
			}
		}
	case "darwin":
		if r.homeDir != "" {
			add(filepath.Join(r.homeDir, "Applications", "Antigravity.app", "Contents"))
			add(filepath.Join(r.homeDir, "Applications", "Antigravity IDE.app", "Contents"))
		}
		if !r.isolatedHost {
			add("/Applications/Antigravity.app/Contents")
			add("/Applications/Antigravity IDE.app/Contents")
		}
	default:
		if r.homeDir != "" {
			add(filepath.Join(r.homeDir, ".local", "share", "antigravity"))
		}
		if !r.isolatedHost {
			add("/opt/antigravity")
			add("/usr/share/antigravity")
			add("/usr/lib/antigravity")
		}
	}
	return roots
}

func findAntigravityResourceFiles(roots []string) (asarPaths []string, lsPaths []string) {
	seenAsar := make(map[string]struct{})
	seenLS := make(map[string]struct{})
	addFile := func(dst *[]string, seen map[string]struct{}, p string) {
		clean := filepath.Clean(p)
		key := strings.ToLower(clean)
		if _, ok := seen[key]; ok {
			return
		}
		if fileExistsRegular(clean) {
			seen[key] = struct{}{}
			*dst = append(*dst, clean)
		}
	}

	for _, root := range roots {
		resDirs := []string{
			filepath.Join(root, "resources"),
			filepath.Join(root, "Resources"),
			root,
		}
		for _, res := range resDirs {
			addFile(&asarPaths, seenAsar, filepath.Join(res, "app.asar"))
			addFile(&lsPaths, seenLS, filepath.Join(res, "bin", "language_server.exe"))
			addFile(&lsPaths, seenLS, filepath.Join(res, "bin", "language_server"))
			addFile(&lsPaths, seenLS, filepath.Join(res, "app", "extensions", "antigravity", "bin", "language_server_windows_x64.exe"))
			addFile(&lsPaths, seenLS, filepath.Join(res, "app", "extensions", "antigravity", "bin", "language_server_macos_arm"))
			addFile(&lsPaths, seenLS, filepath.Join(res, "app", "extensions", "antigravity", "bin", "language_server_macos_x64"))
			addFile(&lsPaths, seenLS, filepath.Join(res, "app", "extensions", "antigravity", "bin", "language_server_linux_x64"))
		}
	}
	return asarPaths, lsPaths
}

// extractPreferredAGClientIDFromAsar 从本机 Antigravity app.asar 中定位紧邻 auth/aicode scope 的桌面端 client_id。
func extractPreferredAGClientIDFromAsar(asarPath string) string {
	st, err := os.Stat(asarPath)
	if err != nil || st.IsDir() || st.Size() <= 0 || st.Size() > oauthMaxSmallFileBytes {
		return ""
	}
	data, err := os.ReadFile(asarPath)
	if err != nil {
		return ""
	}
	locs := reGoogleClientID.FindAllIndex(data, 64)
	if len(locs) == 0 {
		return ""
	}
	markerIdx := strings.Index(string(data), agAICodeScopeMarker)
	if markerIdx < 0 {
		return string(data[locs[0][0]:locs[0][1]])
	}
	bestIdx := 0
	bestDist := 1 << 30
	for i, loc := range locs {
		dist := markerIdx - loc[1]
		if dist < 0 {
			dist = -dist + 4096 // 优先位于 aicode scope 声明之前的 clientId 字段
		}
		if dist < bestDist {
			bestDist = dist
			bestIdx = i
		}
	}
	return string(data[locs[bestIdx][0]:locs[bestIdx][1]])
}

// scanBinaryForGoogleOAuthTokens 使用有界分块流式扫描本机 language_server 二进制，低内存提取候选 client_id 与 client_secret。
func scanBinaryForGoogleOAuthTokens(binPath string) (clientIDs []string, secrets []string, size int64, modUnix int64, err error) {
	f, err := os.Open(binPath)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return nil, nil, 0, 0, err
	}
	size = st.Size()
	modUnix = st.ModTime().Unix()

	seenCID := make(map[string]struct{})
	seenSec := make(map[string]struct{})
	buf := make([]byte, oauthScanChunkBytes)
	var tail []byte
	reader := bufio.NewReaderSize(f, oauthScanChunkBytes)

	for {
		n, readErr := reader.Read(buf)
		if n > 0 {
			window := make([]byte, len(tail)+n)
			copy(window, tail)
			copy(window[len(tail):], buf[:n])

			for _, m := range reGoogleClientID.FindAll(window, 32) {
				s := string(m)
				if _, ok := seenCID[s]; !ok {
					seenCID[s] = struct{}{}
					clientIDs = append(clientIDs, s)
				}
			}
			for _, m := range reGoogleClientSecret.FindAll(window, 32) {
				s := string(m)
				if _, ok := seenSec[s]; !ok {
					seenSec[s] = struct{}{}
					secrets = append(secrets, s)
				}
			}

			if len(window) > oauthScanOverlapBytes {
				tail = append(tail[:0], window[len(window)-oauthScanOverlapBytes:]...)
			} else {
				tail = append(tail[:0], window...)
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return clientIDs, secrets, size, modUnix, readErr
		}
	}
	return clientIDs, secrets, size, modUnix, nil
}

// resolveAntigravityOAuthCandidates 按「测试覆盖 -> 环境变量 -> 外部配置文件 -> 密文缓存 -> 本机客户端只读自动发现」顺序解析 OAuth 客户端凭据。
func (r *Runtime) resolveAntigravityOAuthCandidates() (resolvedAGOAuthCandidates, error) {
	// 1. 内存测试注入（最高优先级）
	memID := strings.TrimSpace(r.agOAuthClientID)
	memSec := strings.TrimSpace(r.agOAuthClientSecret)
	if memID != "" && memSec != "" {
		return resolvedAGOAuthCandidates{ClientID: memID, Secrets: []string{memSec}, Verified: true}, nil
	}

	// 2. 环境变量（非隔离宿主时读取）
	if !r.isolatedHost {
		envID := strings.TrimSpace(os.Getenv(envAntigravityOAuthClientID))
		envSec := strings.TrimSpace(os.Getenv(envAntigravityOAuthClientSecret))
		if envID != "" && envSec != "" {
			return resolvedAGOAuthCandidates{ClientID: envID, Secrets: []string{envSec}, Verified: true}, nil
		}
	}

	// 3. 外部配置文件 <DataDir>/oauth_clients.json
	if ext, ok := r.readExternalOAuthClientsFile(); ok {
		cid := strings.TrimSpace(ext.Antigravity.ClientID)
		sec := strings.TrimSpace(ext.Antigravity.ClientSecret)
		if cid != "" && sec != "" {
			return resolvedAGOAuthCandidates{ClientID: cid, Secrets: []string{sec}, Verified: true}, nil
		}
	}

	r.oauthDiscoveryMu.Lock()
	defer r.oauthDiscoveryMu.Unlock()

	// 4. 内存已验证/已发现缓存
	if r.agDiscoveredID != "" && len(r.agDiscoveredSecrets) > 0 {
		return resolvedAGOAuthCandidates{
			ClientID:      r.agDiscoveredID,
			Secrets:       append([]string(nil), r.agDiscoveredSecrets...),
			Verified:      r.agDiscoveredVerified,
			SourcePath:    r.agDiscoveredSrcPath,
			SourceSize:    r.agDiscoveredSrcSize,
			SourceModUnix: r.agDiscoveredSrcMod,
		}, nil
	}

	// 5. SQLite + SecretVault 加密持久化缓存（按源文件指纹校验有效性，避免重复扫描 200MB 二进制）
	if cached, ok := r.loadDiscoveryCacheDoc(); ok && cached.AGClientIDSealed != "" && cached.AGClientSecretSealed != "" {
		cid := strings.TrimSpace(r.openSecret(cached.AGClientIDSealed))
		sec := strings.TrimSpace(r.openSecret(cached.AGClientSecretSealed))
		if cid != "" && sec != "" && cached.AGSourcePath != "" {
			if st, statErr := os.Stat(cached.AGSourcePath); statErr == nil && st.Size() == cached.AGSourceSize && st.ModTime().Unix() == cached.AGSourceModUnix {
				r.agDiscoveredID = cid
				r.agDiscoveredSecrets = []string{sec}
				r.agDiscoveredVerified = true
				r.agDiscoveredSrcPath = cached.AGSourcePath
				r.agDiscoveredSrcSize = cached.AGSourceSize
				r.agDiscoveredSrcMod = cached.AGSourceModUnix
				return resolvedAGOAuthCandidates{
					ClientID:      cid,
					Secrets:       []string{sec},
					Verified:      true,
					SourcePath:    cached.AGSourcePath,
					SourceSize:    cached.AGSourceSize,
					SourceModUnix: cached.AGSourceModUnix,
				}, nil
			}
		}
	}

	// 6. 自动只读发现本机已安装的 Antigravity 官方客户端资源文件
	roots := r.antigravityInstallRoots()
	asarPaths, lsPaths := findAntigravityResourceFiles(roots)

	var preferredCID string
	for _, ap := range asarPaths {
		if cid := extractPreferredAGClientIDFromAsar(ap); cid != "" {
			preferredCID = cid
			break
		}
	}

	var fallbackCID string
	var secrets []string
	var srcPath string
	var srcSize, srcMod int64
	for _, lp := range lsPaths {
		cids, secs, sz, mod, scanErr := scanBinaryForGoogleOAuthTokens(lp)
		if scanErr != nil {
			continue
		}
		if fallbackCID == "" && len(cids) > 0 {
			fallbackCID = cids[0]
		}
		if len(secs) > 0 {
			secrets = secs
			srcPath = lp
			srcSize = sz
			srcMod = mod
			break
		}
	}

	clientID := nonEmptyOr(preferredCID, fallbackCID)
	if clientID == "" || len(secrets) == 0 {
		return resolvedAGOAuthCandidates{}, fmt.Errorf(
			"未自动发现本机 Antigravity 客户端 OAuth 配置，请确认已安装官方 Antigravity 客户端，或配置 %s / 环境变量 %s 与 %s",
			oauthClientsFileName, envAntigravityOAuthClientID, envAntigravityOAuthClientSecret,
		)
	}

	r.agDiscoveredID = clientID
	r.agDiscoveredSecrets = append([]string(nil), secrets...)
	r.agDiscoveredVerified = len(secrets) == 1
	r.agDiscoveredSrcPath = srcPath
	r.agDiscoveredSrcSize = srcSize
	r.agDiscoveredSrcMod = srcMod
	if r.agDiscoveredVerified {
		r.persistAGDiscoveryLocked(clientID, secrets[0], srcPath, srcSize, srcMod)
	}
	return resolvedAGOAuthCandidates{
		ClientID:      clientID,
		Secrets:       append([]string(nil), secrets...),
		Verified:      r.agDiscoveredVerified,
		SourcePath:    srcPath,
		SourceSize:    srcSize,
		SourceModUnix: srcMod,
	}, nil
}

func (r *Runtime) lockVerifiedAntigravitySecret(clientID, secret, srcPath string, srcSize, srcMod int64) {
	if strings.TrimSpace(clientID) == "" || strings.TrimSpace(secret) == "" {
		return
	}
	r.oauthDiscoveryMu.Lock()
	defer r.oauthDiscoveryMu.Unlock()
	r.agDiscoveredID = clientID
	r.agDiscoveredSecrets = []string{secret}
	r.agDiscoveredVerified = true
	if srcPath != "" {
		r.agDiscoveredSrcPath = srcPath
		r.agDiscoveredSrcSize = srcSize
		r.agDiscoveredSrcMod = srcMod
	}
	r.persistAGDiscoveryLocked(clientID, secret, r.agDiscoveredSrcPath, r.agDiscoveredSrcSize, r.agDiscoveredSrcMod)
}

func (r *Runtime) persistAGDiscoveryLocked(clientID, secret, srcPath string, srcSize, srcMod int64) {
	if r.store == nil || r.vault == nil || srcPath == "" {
		return
	}
	doc, _ := r.loadDiscoveryCacheDoc()
	idSealed, err1 := r.sealSecret(clientID)
	secSealed, err2 := r.sealSecret(secret)
	if err1 != nil || err2 != nil {
		return
	}
	doc.AGClientIDSealed = idSealed
	doc.AGClientSecretSealed = secSealed
	doc.AGSourcePath = srcPath
	doc.AGSourceSize = srcSize
	doc.AGSourceModUnix = srcMod
	r.saveDiscoveryCacheDoc(doc)
}

// ensureVerifiedAntigravityOAuthClient 确保拿到已配对验证的 (client_id, client_secret)，避免在单次授权码交换中浪费 code。
func (r *Runtime) ensureVerifiedAntigravityOAuthClient(ctx context.Context) (string, string, error) {
	cand, err := r.resolveAntigravityOAuthCandidates()
	if err != nil {
		return "", "", err
	}
	if cand.Verified || len(cand.Secrets) == 1 {
		return cand.ClientID, cand.Secrets[0], nil
	}

	// 多候选密钥时在锁内做一次轻量级客户端身份配对探测：错误 secret 返回 invalid_client，正确 secret 返回 invalid_grant。
	r.oauthDiscoveryMu.Lock()
	if r.agDiscoveredVerified && r.agDiscoveredID == cand.ClientID && len(r.agDiscoveredSecrets) > 0 {
		sec := r.agDiscoveredSecrets[0]
		r.oauthDiscoveryMu.Unlock()
		return cand.ClientID, sec, nil
	}
	r.oauthDiscoveryMu.Unlock()

	for _, sec := range cand.Secrets {
		form := url.Values{}
		form.Set("client_id", cand.ClientID)
		form.Set("client_secret", sec)
		form.Set("refresh_token", "mote_oauth_client_pair_probe")
		form.Set("grant_type", "refresh_token")

		req, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, r.antigravityTokenURL, strings.NewReader(form.Encode()))
		if reqErr != nil {
			continue
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("User-Agent", agNativeOAuthUA)

		resp, doErr := r.httpClient.Do(req)
		if doErr != nil {
			return cand.ClientID, cand.Secrets[0], nil
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 32*1024))
		resp.Body.Close()

		errCode := strings.ToLower(extractJSONErrorCode(body))
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			r.lockVerifiedAntigravitySecret(cand.ClientID, sec, cand.SourcePath, cand.SourceSize, cand.SourceModUnix)
			return cand.ClientID, sec, nil
		}
		if errCode != "invalid_client" && errCode != "unauthorized_client" {
			r.lockVerifiedAntigravitySecret(cand.ClientID, sec, cand.SourcePath, cand.SourceSize, cand.SourceModUnix)
			return cand.ClientID, sec, nil
		}
	}
	return cand.ClientID, cand.Secrets[0], nil
}
