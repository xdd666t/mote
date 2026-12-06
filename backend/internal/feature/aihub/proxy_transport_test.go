package aihub

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"mote/backend/internal/core/process"
)

func TestProxyPoolCRUD_SecretSealingAndPriorityResolution(t *testing.T) {
	mock := newMockLauncher()
	rt, _ := newIsolatedTestRuntime(t, mock)
	ctx := context.Background()

	// 1. 解析原始代理 URI 並加密落盘，Snapshot 绝不回传明文密码
	snap, prof1, err := rt.UpsertProxyProfile(ctx, ProxyProfileInput{
		Name:            "US 静态家宽",
		RawURL:          "socks5h://u_us:SuperSecretPwd99@198.51.100.10:1080",
		ExpectedCountry: "us",
		Notes:           "美区主力",
	})
	if err != nil {
		t.Fatalf("UpsertProxyProfile failed: %v", err)
	}
	if prof1.Scheme != "socks5h" || prof1.Host != "198.51.100.10" || prof1.Port != 1080 || !prof1.HasPassword || prof1.ExpectedCountry != "US" {
		t.Fatalf("unexpected proxy profile view: %+v", prof1)
	}
	if strings.Contains(prof1.DisplayEndpoint, "SuperSecretPwd99") {
		t.Fatalf("display endpoint leaked password: %s", prof1.DisplayEndpoint)
	}
	if len(snap.ProxyProfiles) != 1 {
		t.Fatalf("expected 1 proxy profile in snapshot, got %d", len(snap.ProxyProfiles))
	}

	_, prof2, err := rt.UpsertProxyProfile(ctx, ProxyProfileInput{
		Name:            "JP 静态节点",
		Scheme:          "http",
		Host:            "203.0.113.20",
		Port:            8080,
		ExpectedCountry: "JP",
	})
	if err != nil {
		t.Fatalf("UpsertProxyProfile 2 failed: %v", err)
	}

	// 2. 优先级解析验证：账号绑定 > 绑定实例代理 > 平台默认 > 系统继承
	if _, err = rt.SetPlatformDefaultProxy(ctx, PlatformCodex, ProxyBindingConfig{
		Mode:      ProxyModeProfile,
		ProfileID: prof2.ID,
	}); err != nil {
		t.Fatalf("SetPlatformDefaultProxy failed: %v", err)
	}
	if spec := rt.resolveEffectiveProxyForAccount(PlatformCodex, "acc_a"); spec.ProfileID != prof2.ID {
		t.Fatalf("expected platform default proxy %s, got %+v", prof2.ID, spec)
	}

	// 绑定该账号的实例设置了直连，应优先于平台默认
	_, instA, err := rt.UpsertInstance(ctx, ManagedInstanceInput{
		Platform:      PlatformCodex,
		Name:          "Codex A",
		BindAccountID: "acc_a",
		Proxy:         &ProxyBindingConfig{Mode: ProxyModeDirect},
	})
	if err != nil {
		t.Fatalf("UpsertInstance failed: %v", err)
	}
	if spec := rt.resolveEffectiveProxyForAccount(PlatformCodex, "acc_a"); spec.Mode != ProxyModeDirect {
		t.Fatalf("expected instance proxy (direct) to override platform default, got %+v", spec)
	}

	// 账号显式绑定 prof1 后，优先级最高，同时实例若为 ProxyModeAccount 会跟随账号绑定
	if _, err = rt.SetAccountProxyBinding(ctx, PlatformCodex, "acc_a", ProxyBindingConfig{
		Mode:      ProxyModeProfile,
		ProfileID: prof1.ID,
	}); err != nil {
		t.Fatalf("SetAccountProxyBinding failed: %v", err)
	}
	if spec := rt.resolveEffectiveProxyForAccount(PlatformCodex, "acc_a"); spec.ProfileID != prof1.ID || spec.Password != "SuperSecretPwd99" {
		t.Fatalf("expected account proxy %s with unsealed secret, got %+v", prof1.ID, spec)
	}
	instFollow := instA
	instFollow.Proxy.Mode = ProxyModeAccount
	if spec := rt.resolveEffectiveProxyForInstance(instFollow); spec.ProfileID != prof1.ID {
		t.Fatalf("expected instance in account mode to inherit %s, got %+v", prof1.ID, spec)
	}

	// 删除代理档案后，所有引用会被清理
	if _, err = rt.DeleteProxyProfile(ctx, prof1.ID); err != nil {
		t.Fatalf("DeleteProxyProfile failed: %v", err)
	}
	if len(rt.ListProxyProfiles()) != 1 {
		t.Fatalf("expected 1 profile left after delete")
	}
}

func TestAccountProxyEgressAffinity_HTTPAndAgyCLI(t *testing.T) {
	mock := newMockLauncher()
	rt, home := newIsolatedTestRuntime(t, mock)
	rt.proxyPool.AllowLoopback = true
	ctx := context.Background()

	// 上游 HTTP 代理，记录经过代理的请求次数并转发至目标
	var proxyHits atomic.Int32
	expectedAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("u1:p1"))
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Proxy-Authorization") != expectedAuth {
			w.WriteHeader(http.StatusProxyAuthRequired)
			return
		}
		proxyHits.Add(1)
		resp, err := http.Get(r.URL.String())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	defer proxySrv.Close()

	// 模拟出口 IP GeoIP 探测服务（返回 JP，故意制造与预期 US 的不匹配）
	geoSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ip":"203.0.113.88","country_code":"JP","country":"Japan","city":"Tokyo","isp":"NTT"}`))
	}))
	defer geoSrv.Close()
	rt.proxyProbeURL = geoSrv.URL

	pu, _ := url.Parse(proxySrv.URL)
	pPort, _ := strconv.Atoi(pu.Port())
	_, prof, err := rt.UpsertProxyProfile(ctx, ProxyProfileInput{
		Name:            "测试 HTTP 代理",
		Scheme:          "http",
		Host:            pu.Hostname(),
		Port:            pPort,
		Username:        "u1",
		Password:        "p1",
		ExpectedCountry: "US",
	})
	if err != nil {
		t.Fatalf("UpsertProxyProfile: %v", err)
	}

	// 1. ProbeProxyProfile：连通但国家码不匹配 (JP != US)
	_, probe, err := rt.ProbeProxyProfile(ctx, prof.ID)
	if err != nil {
		t.Fatalf("ProbeProxyProfile: %v", err)
	}
	if !probe.Reachable || probe.ExitIP != "203.0.113.88" || probe.CountryCode != "JP" || probe.CountryMatched {
		t.Fatalf("unexpected probe result: %+v", probe)
	}

	// 2. withAccountProxy 让 Runtime.httpClient 自动路由到绑定代理的独立传输池
	_, err = rt.SetAccountProxyBinding(ctx, PlatformAntigravity, "ag_acc_1", ProxyBindingConfig{
		Mode:      ProxyModeProfile,
		ProfileID: prof.ID,
	})
	if err != nil {
		t.Fatalf("SetAccountProxyBinding: %v", err)
	}
	beforeHits := proxyHits.Load()
	req, _ := http.NewRequestWithContext(rt.withAccountProxy(ctx, PlatformAntigravity, "ag_acc_1"), http.MethodGet, geoSrv.URL, nil)
	resp, err := rt.httpClient.Do(req)
	if err != nil {
		t.Fatalf("httpClient.Do via withAccountProxy failed: %v", err)
	}
	resp.Body.Close()
	if proxyHits.Load() <= beforeHits {
		t.Fatalf("expected request with withAccountProxy to traverse bound proxy")
	}

	// 3. Fail-Closed 门禁：出口国家 JP != 预期 US，StartInstance 必须硬拦截
	agAcc := storedAntigravityAccount{
		ID:                 "ag_acc_1",
		Email:              "ag1@gmail.com",
		RefreshTokenSealed: mustSeal(t, rt, "rt-1"),
	}
	rt.repo.Lock()
	rt.repo.StateLocked().AntigravityAccounts = append(rt.repo.StateLocked().AntigravityAccounts, agAcc)
	_ = rt.saveStateLocked(ctx)
	rt.repo.Unlock()

	fakeAG := filepath.Join(home, "Antigravity.exe")
	_ = os.WriteFile(fakeAG, []byte("fake"), 0o700)
	_, _ = rt.UpdateSettings(ctx, SettingsPatchInput{
		CustomClientPaths: map[string]string{PlatformAntigravity: fakeAG},
	})
	_, instFC, err := rt.UpsertInstance(ctx, ManagedInstanceInput{
		Platform:      PlatformAntigravity,
		Name:          "FailClosed 校验实例",
		BindAccountID: "ag_acc_1",
		Proxy: &ProxyBindingConfig{
			Mode:            ProxyModeAccount,
			ExpectedCountry: "US",
			FailClosed:      true,
		},
	})
	if err != nil {
		t.Fatalf("UpsertInstance fail-closed: %v", err)
	}
	report, err := rt.PreflightInstance(ctx, instFC.ID, true)
	if err != nil {
		t.Fatalf("PreflightInstance: %v", err)
	}
	if report.CanStart {
		t.Fatalf("expected preflight failed on Fail-Closed country mismatch, got %+v", report)
	}
	if _, _, err = rt.StartInstance(ctx, instFC.ID); err == nil || !strings.Contains(err.Error(), "US") {
		t.Fatalf("expected StartInstance blocked by Fail-Closed country mismatch, got %v", err)
	}

	// 4. agy CLI 查额自动注入代理环境变量（带密码走本地回环桥，零明文凭据）与 direct 模式剥离代理键
	rt.providers.Antigravity.AgyBinaryOverride = fakeAG
	var capturedEnv, capturedRemove []string
	rt.providers.Antigravity.AgyRunner = func(_ context.Context, _ string, args []string, _ string, extraEnv []string, removeEnv []string) (process.CaptureResult, error) {
		capturedEnv = append([]string(nil), extraEnv...)
		capturedRemove = append([]string(nil), removeEnv...)
		if len(args) > 0 && args[0] == "--version" {
			return process.CaptureResult{ExitCode: 0, Stdout: []byte("agy 1.5.30")}, nil
		}
		return process.CaptureResult{ExitCode: 1, Stderr: []byte("mock stop")}, nil
	}
	_, _ = rt.fetchAntigravityQuotaViaCLI(ctx, agAcc)
	envJoined := strings.Join(capturedEnv, "\n")
	if !strings.Contains(envJoined, "HTTPS_PROXY=http://127.0.0.1:") || !strings.Contains(envJoined, "https_proxy=http://127.0.0.1:") {
		t.Fatalf("expected agy CLI to receive local loopback proxy bridge env, got: %s", envJoined)
	}
	if strings.Contains(envJoined, "u1:p1") {
		t.Fatalf("agy CLI env leaked upstream proxy credentials: %s", envJoined)
	}

	// 切换为 direct 模式后，agy CLI 不应再注入代理，且 removeEnv 必须包含 HTTP_PROXY / https_proxy
	_, _ = rt.SetAccountProxyBinding(ctx, PlatformAntigravity, "ag_acc_1", ProxyBindingConfig{Mode: ProxyModeDirect})
	_, _ = rt.fetchAntigravityQuotaViaCLI(ctx, agAcc)
	if strings.Contains(strings.Join(capturedEnv, "\n"), "HTTP_PROXY=") {
		t.Fatalf("direct mode should not inject HTTP_PROXY into agy CLI: %v", capturedEnv)
	}
	remJoined := strings.Join(capturedRemove, ",")
	if !strings.Contains(remJoined, "HTTP_PROXY") || !strings.Contains(remJoined, "https_proxy") {
		t.Fatalf("direct mode must strip host proxy env vars, got removeEnv=%s", remJoined)
	}
}
