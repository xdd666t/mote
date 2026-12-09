package geminidesktop

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mote/backend/internal/ai/hostenv"
	airuntime "mote/backend/internal/ai/runtime"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/persistence"
)

func TestProbeMacOSBundleOAuthClientSupportsUserAppsAndCustomPath(t *testing.T) {
	home := t.TempDir()
	resDir := filepath.Join(home, "Applications", "Gemini.app", "Contents", "Resources")
	if err := os.MkdirAll(resDir, 0o755); err != nil {
		t.Fatal(err)
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
  <key>CLIENT_ID</key>
  <string>1234567890-abcdef.apps.googleusercontent.com</string>
</dict></plist>`
	if err := os.WriteFile(filepath.Join(resDir, "GoogleService-Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, ok := probeMacOSBundleOAuthClient(home, true, "")
	if !ok || cfg.ClientID != "1234567890-abcdef.apps.googleusercontent.com" {
		t.Fatalf("expected ~/Applications Gemini.app plist match, got ok=%v cfg=%+v", ok, cfg)
	}

	customRoot := t.TempDir()
	customRes := filepath.Join(customRoot, "Gemini Custom.app", "Contents", "Resources")
	if err := os.MkdirAll(customRes, 0o755); err != nil {
		t.Fatal(err)
	}
	customPlist := `<plist><dict><key>CLIENT_ID</key><string>99999-custom.apps.googleusercontent.com</string></dict></plist>`
	if err := os.WriteFile(filepath.Join(customRes, "GoogleService-Info.plist"), []byte(customPlist), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg2, ok2 := probeMacOSBundleOAuthClient(home, true, filepath.Join(customRoot, "Gemini Custom.app", "Contents", "MacOS", "Gemini"))
	if !ok2 || cfg2.ClientID != "99999-custom.apps.googleusercontent.com" {
		t.Fatalf("expected custom Gemini.app plist match, got ok=%v cfg=%+v", ok2, cfg2)
	}

	// 验证 REVERSED_CLIENT_ID 排在 CLIENT_ID 前时仍能准确解析 CLIENT_ID
	reversedFirst := `<plist><dict>
  <key>REVERSED_CLIENT_ID</key><string>com.googleusercontent.apps.11111-wrongorder</string>
  <key>CLIENT_ID</key><string>22222-exactorder.apps.googleusercontent.com</string>
</dict></plist>`
	if got := parseGoogleServicePlistXML(reversedFirst); got != "22222-exactorder.apps.googleusercontent.com" {
		t.Fatalf("expected exact CLIENT_ID when REVERSED_CLIENT_ID appears first, got %q", got)
	}

	// 验证仅存在 Info.plist REVERSED_CLIENT_ID URL Scheme 时也能反推出 CLIENT_ID
	infoOnlyRoot := t.TempDir()
	infoContents := filepath.Join(infoOnlyRoot, "Google Gemini.app", "Contents")
	if err := os.MkdirAll(infoContents, 0o755); err != nil {
		t.Fatal(err)
	}
	infoPlist := `<plist><dict><key>CFBundleURLTypes</key><array><dict><key>CFBundleURLSchemes</key><array><string>com.googleusercontent.apps.7777777777-infoparse1234567890abcdef</string></array></dict></array></dict></plist>`
	if err := os.WriteFile(filepath.Join(infoContents, "Info.plist"), []byte(infoPlist), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg3, ok3 := probeMacOSBundleOAuthClient(home, true, filepath.Join(infoOnlyRoot, "Google Gemini.app"))
	if !ok3 || cfg3.ClientID != "7777777777-infoparse1234567890abcdef.apps.googleusercontent.com" {
		t.Fatalf("expected Info.plist REVERSED_CLIENT_ID fallback match, got ok=%v cfg=%+v", ok3, cfg3)
	}
}

func TestBinaryScanOAuthCandidatesMultiRetryAndOAuthClientsJSON(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	_ = os.MkdirAll(dataDir, 0o755)
	vault, err := persistence.OpenSecretVault(filepath.Join(dataDir, "vault.key"))
	if err != nil {
		t.Fatal(err)
	}

	// 1. 验证 Contents/MacOS 二进制与 plist 跨文件发现 + 多候选重试 + 锁定缓存
	appRoot := filepath.Join(tmp, "Gemini.app")
	macOSDir := filepath.Join(appRoot, "Contents", "MacOS")
	resDir := filepath.Join(appRoot, "Contents", "Resources")
	_ = os.MkdirAll(macOSDir, 0o755)
	_ = os.MkdirAll(resDir, 0o755)
	_ = os.WriteFile(filepath.Join(appRoot, "Contents", "Info.plist"), []byte("<plist><dict></dict></plist>"), 0o644)

	wrongCID := "1111111111-wrongclient1234567890abcdef.apps.googleusercontent.com"
	rightCID := "839509190550-rightclient1234567890abcdef.apps.googleusercontent.com"
	rightSecret := "GOCSPX" + "-" + strings.Repeat("a", 28)

	// Info/GoogleService-Info.plist 放 decoy ClientID；Contents/MacOS/Gemini 放真实 ClientID + ClientSecret
	_ = os.WriteFile(
		filepath.Join(resDir, "GoogleService-Info.plist"),
		[]byte("<plist><dict><key>CLIENT_ID</key><string>"+wrongCID+"</string></dict></plist>"),
		0o644,
	)
	binBlob := append([]byte("\x00\x01binary-hdr\x00"+wrongCID+"\x00"), []byte("cfg:"+rightCID+"\x00sec:"+rightSecret+"\x00")...)
	_ = os.WriteFile(filepath.Join(macOSDir, "Gemini"), binBlob, 0o755)

	var attempts int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		cid := r.FormValue("client_id")
		csec := r.FormValue("client_secret")
		if cid == rightCID && csec == rightSecret {
			_, _ = w.Write([]byte(`{"access_token":"at-ok","expires_in":3600}`))
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid_client"}`))
	}))
	defer srv.Close()

	plug := New()
	plug.TokenURL = srv.URL
	rt, err := airuntime.NewRuntimeWithHome(tmp, foundation.AppPaths{DataDir: dataDir}, nil, vault, nil, nil, plug)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { rt.Close() })

	// 通过 CustomClientPaths 指定临时 Gemini.app
	ctx := context.Background()
	gs := rt.Repo.GetGlobalSettings(ctx)
	if gs.CustomClientPaths == nil {
		gs.CustomClientPaths = map[string]string{}
	}
	gs.CustomClientPaths[PlatformID] = filepath.Join(macOSDir, "Gemini")
	if err := rt.Repo.SaveGlobalSettings(ctx, gs); err != nil {
		t.Fatal(err)
	}

	tok, err := plug.refreshAccessToken(ctx, Credentials{RefreshToken: "1//rt-test"})
	if err != nil || tok.AccessToken != "at-ok" {
		t.Fatalf("expected multi-candidate refresh to succeed, tok=%+v err=%v", tok, err)
	}
	if attempts < 2 {
		t.Fatalf("expected retry across wrong/right candidates, got attempts=%d", attempts)
	}

	// 验证已锁定缓存，再次刷新只发 1 次请求
	before := attempts
	tok2, err := plug.refreshAccessToken(context.Background(), Credentials{RefreshToken: "1//rt-test"})
	if err != nil || tok2.AccessToken != "at-ok" || attempts != before+1 {
		t.Fatalf("expected locked discovery cache to hit in 1 request, attempts=%d->%d err=%v", before, attempts, err)
	}

	// 2. 验证 oauth_clients.json 读取
	extDir := t.TempDir()
	extSec := "GOCSPX" + "-" + strings.Repeat("b", 28)
	_ = os.WriteFile(filepath.Join(extDir, "oauth_clients.json"), []byte(`{"geminidesktop":{"client_id":"99999999-ext.apps.googleusercontent.com","client_secret":"`+extSec+`"}}`), 0o644)
	pExt := New()
	pExt.Init(spi.RuntimeServices{Host: &hostenv.Env{AppPaths: foundation.AppPaths{DataDir: extDir}, Home: extDir, Isolated: true}})
	cands, err := pExt.resolveOAuthCandidates(context.Background(), Credentials{})
	if err != nil || cands.primary().ClientID != "99999999-ext.apps.googleusercontent.com" || cands.primary().ClientSecret != extSec {
		t.Fatalf("expected oauth_clients.json match, got cands=%+v err=%v", cands, err)
	}

	// 3. 验证默认无配置且无 CustomClientPaths 时优先使用内置桌面端 OAuth 客户端（带解码 Secret），
	//    即使本机 ~/Applications/Gemini.app 含其他内部 ClientID 且无明文 GOCSPX，也不会误发 403 restricted_client 或缺 secret。
	macDecoyHome := t.TempDir()
	decoyRes := filepath.Join(macDecoyHome, "Applications", "Gemini.app", "Contents", "Resources")
	_ = os.MkdirAll(decoyRes, 0o755)
	_ = os.WriteFile(
		filepath.Join(decoyRes, "GoogleService-Info.plist"),
		[]byte(`<plist><dict><key>CLIENT_ID</key><string>839509190550-2rlon2is770e9fuk252ven6rdneak3gm.apps.googleusercontent.com</string></dict></plist>`),
		0o644,
	)
	var gotCID, gotSec string
	defaultSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCID = r.FormValue("client_id")
		gotSec = r.FormValue("client_secret")
		if gotCID == defaultDesktopOAuthClientID && strings.HasPrefix(gotSec, "GOCSPX-") && len(gotSec) == 35 {
			_, _ = w.Write([]byte(`{"access_token":"at-builtin","expires_in":3600}`))
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_request","error_description":"client_secret is missing."}`))
	}))
	defer defaultSrv.Close()

	pBuiltin := New()
	pBuiltin.TokenURL = defaultSrv.URL
	pBuiltin.Init(spi.RuntimeServices{
		Host: &hostenv.Env{
			AppPaths: foundation.AppPaths{DataDir: t.TempDir()},
			Home:     macDecoyHome,
			Isolated: true,
			Client:   defaultSrv.Client(),
		},
	})
	session, err := pBuiltin.StartOAuth(context.Background(), spi.StartOAuthReq{})
	if err != nil {
		t.Fatalf("StartOAuth with builtin fallback failed: %v", err)
	}
	if !strings.Contains(session.AuthURL, "client_id="+defaultDesktopOAuthClientID) {
		t.Fatalf("expected StartOAuth AuthURL to use builtin desktop client_id, got %s", session.AuthURL)
	}
	pBuiltin.ClearPendingOAuth()

	tokBuiltin, err := pBuiltin.refreshAccessToken(context.Background(), Credentials{RefreshToken: "1//rt-builtin"})
	if err != nil || tokBuiltin.AccessToken != "at-builtin" {
		t.Fatalf("expected refreshAccessToken with builtin secret to succeed, tok=%+v err=%v cid=%q secLen=%d", tokBuiltin, err, gotCID, len(gotSec))
	}
}
