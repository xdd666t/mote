package codebuddy

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mote/backend/internal/ai/hostenv"
	airuntime "mote/backend/internal/ai/runtime"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/platform"
)

func newTestRuntime(t *testing.T, cnURL, glURL string) (*Plugin, *airuntime.Runtime) {
	t.Helper()
	dir := t.TempDir()
	vault, err := persistence.OpenSecretVault(filepath.Join(dir, "vault.key"))
	if err != nil {
		t.Fatal(err)
	}
	plug := New()
	plug.CNBaseURL = cnURL
	plug.GlobalBaseURL = glURL
	rt, err := airuntime.NewRuntimeWithHome(dir, foundation.AppPaths{DataDir: dir}, nil, vault, nil, nil, plug)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		plug.ClearPendingOAuth()
		rt.Close()
	})
	return plug, rt
}

func TestCodeBuddyDualPartitionIsolationCheckinAndSwitch(t *testing.T) {
	cnSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/plugin/accounts":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{"accounts": []any{map[string]any{"uid": "uid_cn_1", "email": "cn@tencent.com", "nickname": "CN Dev", "lastLogin": true}}},
			})
		case "/v2/billing/meter/get-user-resource":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{"resources": []any{map[string]any{
					"PackageCode": "TCACA_code_002", "PackageName": "CodeBuddy Pro",
					"CycleCapacitySize": 1000, "CycleCapacityUsed": 200, "CycleCapacityRemain": 800,
				}}},
			})
		case "/v2/billing/meter/checkin-activity-status":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{"today_checked_in": false, "active": true, "streak_days": 3, "daily_credit": 50},
			})
		case "/v2/billing/meter/daily-checkin":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{"success": true, "credit": 50, "streak_days": 4, "message": "签到成功"},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer cnSrv.Close()

	glSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/plugin/accounts":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{"accounts": []any{map[string]any{"uid": "uid_gl_1", "email": "gl@global.dev", "nickname": "GL Dev", "lastLogin": true}}},
			})
		case "/v2/billing/meter/get-user-resource":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{"resources": []any{map[string]any{
					"PackageCode": "TCACA_code_001", "PackageName": "Free",
					"CycleCapacitySize": 500, "CycleCapacityUsed": 250, "CycleCapacityRemain": 250,
				}}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer glSrv.Close()

	plug, rt := newTestRuntime(t, cnSrv.URL, glSrv.URL)
	ctx := context.Background()

	// 1. 分别导入 CN 与 Global 账号并验证分区隔离
	if added, _, err := plug.ImportTokens(ctx, "cn_tok_abc", PartitionCN); err != nil || added != 1 {
		t.Fatalf("import CN failed: added=%d err=%v", added, err)
	}
	if added, _, err := plug.ImportTokens(ctx, "gl_tok_xyz", PartitionGlobal); err != nil || added != 1 {
		t.Fatalf("import Global failed: added=%d err=%v", added, err)
	}
	accs, _ := rt.Repo.ListAccounts(ctx, PlatformID)
	if len(accs) != 2 {
		t.Fatalf("expected 2 accounts, got %d", len(accs))
	}
	var cnAcc, glAcc spi.StoredAccount
	for _, a := range accs {
		if a.PartitionKey == PartitionCN {
			cnAcc = a
		} else if a.PartitionKey == PartitionGlobal {
			glAcc = a
		}
	}
	cnProj := plug.ProjectAccount(cnAcc, time.Now().UnixMilli())
	glProj := plug.ProjectAccount(glAcc, time.Now().UnixMilli())
	if !cnProj.CanCheckin || cnProj.RemainingPct == nil || *cnProj.RemainingPct != 80 {
		t.Fatalf("unexpected CN projection: %+v", cnProj)
	}
	if glProj.CanCheckin || glProj.RemainingPct == nil || *glProj.RemainingPct != 50 {
		t.Fatalf("unexpected GL projection: %+v", glProj)
	}

	// 2. CN 每日签到成功，Global 拒绝签到
	st, err := plug.PerformCheckin(ctx, cnAcc)
	if err != nil || !st.CheckedInToday {
		t.Fatalf("CN checkin failed: st=%+v err=%v", st, err)
	}
	if _, err = plug.PerformCheckin(ctx, glAcc); err == nil {
		t.Fatal("expected Global checkin to fail")
	}

	// 3. 切号加密写入 state.vscdb 并回读（CN 目录隔离）
	if platform.SupportsDPAPI() {
		cnRoot := plug.dataRootForPartition(PartitionCN)
		if err = os.MkdirAll(filepath.Dir(hostenv.VSCodeStateDBPath(cnRoot)), 0o755); err != nil {
			t.Fatal(err)
		}
		dpapiBlob, dpErr := platform.DPAPIProtect([]byte("0123456789abcdef0123456789abcdef"))
		if dpErr != nil {
			t.Fatal(dpErr)
		}
		lsRaw, _ := json.Marshal(map[string]any{
			"os_crypt": map[string]any{"encrypted_key": base64.StdEncoding.EncodeToString(append([]byte("DPAPI"), dpapiBlob...))},
		})
		if err = os.WriteFile(filepath.Join(cnRoot, "Local State"), lsRaw, 0o600); err != nil {
			t.Fatal(err)
		}
		restart := false
		if _, err = plug.SwitchAccount(ctx, cnAcc, spi.SwitchOptions{RestartClient: &restart}); err != nil {
			t.Fatalf("SwitchAccount CN: %v", err)
		}
		imported, impErr := plug.ImportLocal(ctx, PartitionCN)
		if impErr != nil || len(imported) != 1 || imported[0].Identity != "cn@tencent.com" {
			t.Fatalf("ImportLocal CN failed: err=%v imported=%+v", impErr, imported)
		}
	}

	// 4. 多开实例防跨区混写门禁
	if _, err = plug.PrepareInstanceLaunch(ctx, spi.InstanceLaunchPrepReq{
		Instance:     spi.ManagedInstance{ProfileDir: t.TempDir(), TargetVariant: PartitionGlobal},
		BoundAccount: &cnAcc,
	}); err == nil {
		t.Fatal("expected cross-partition instance launch to fail")
	}
}
