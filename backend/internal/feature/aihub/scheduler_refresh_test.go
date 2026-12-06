package aihub

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func seedCodexAccountForOrderTest(t *testing.T, rt *Runtime, id, email, token string, priority int) {
	t.Helper()
	accessSealed, err := rt.sealSecret(token)
	if err != nil {
		t.Fatalf("seal access token: %v", err)
	}
	refreshSealed, err := rt.sealSecret("rt_" + id)
	if err != nil {
		t.Fatalf("seal refresh token: %v", err)
	}
	rt.repo.Lock()
	rt.repo.StateLocked().CodexAccounts = append(rt.repo.StateLocked().CodexAccounts, storedCodexAccount{
		ID:                 id,
		Email:              email,
		DisplayName:        email,
		AuthMode:           "chatgpt",
		PlanType:           "pro",
		AccountID:          "acct_" + id,
		Priority:           priority,
		AccessTokenSealed:  accessSealed,
		RefreshTokenSealed: refreshSealed,
	})
	rt.repo.Unlock()
}

func TestRefreshAllWithOrder_VisibleFirstThenHiddenStrictlyInOrder(t *testing.T) {
	rt, _ := newTestRuntime(t)
	ctx := context.Background()

	var mu sync.Mutex
	var refreshedOrder []string
	var events []ProgressEvent

	rt.onBroadcast = func(topic string, payload any) {
		if topic != "aihub.progress" {
			return
		}
		if ev, ok := payload.(ProgressEvent); ok {
			mu.Lock()
			events = append(events, ev)
			mu.Unlock()
		}
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		mu.Lock()
		refreshedOrder = append(refreshedOrder, auth)
		mu.Unlock()

		// 让先发的请求更慢，确保如果不是严格顺序执行会乱序
		if auth == "tok_c3" {
			time.Sleep(15 * time.Millisecond)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"plan_type": "pro",
			"rate_limit": map[string]any{
				"primary_window": map[string]any{
					"used_percent":         20.0,
					"limit_window_seconds": 18000,
					"reset_at":             time.Now().Add(2 * time.Hour).Unix(),
				},
			},
		})
	}))
	defer srv.Close()
	rt.providers.Codex.UsageURL = srv.URL + "/wham/usage"

	seedCodexAccountForOrderTest(t, rt, "c1", "one@example.com", "tok_c1", 0)
	seedCodexAccountForOrderTest(t, rt, "c2", "two@example.com", "tok_c2", 1)
	seedCodexAccountForOrderTest(t, rt, "c3", "three@example.com", "tok_c3", 2)
	seedCodexAccountForOrderTest(t, rt, "c4", "four@example.com", "tok_c4", 3)

	// 前端当前筛选可见项为 [c3, c1]（反序），隐藏项为 [c2, c4]
	visibleKeys := []string{"codex:c3", "codex:c1", "codex:missing", "codex:c3"}
	_, err := rt.RefreshAllWithOrder(ctx, PlatformCodex, true, &visibleKeys)
	if err != nil {
		t.Fatalf("RefreshAllWithOrder failed: %v", err)
	}

	wantOrder := []string{"tok_c3", "tok_c1", "tok_c2", "tok_c4"}
	if !reflect.DeepEqual(refreshedOrder, wantOrder) {
		t.Fatalf("refresh order mismatch:\ngot:  %v\nwant: %v", refreshedOrder, wantOrder)
	}

	if len(events) < 4 {
		t.Fatalf("expected >=4 progress events, got %d", len(events))
	}
	first := events[0]
	if len(first.Tracks) != 2 || first.ActiveTrack != "visible" || first.CurrentKey != "codex:c3" {
		t.Fatalf("unexpected initial event: %+v", first)
	}
	if first.Tracks[0].Key != "visible" || first.Tracks[0].Status != "running" || first.Tracks[0].Total != 2 {
		t.Fatalf("unexpected initial visible track: %+v", first.Tracks[0])
	}
	if first.Tracks[1].Key != "hidden" || first.Tracks[1].Status != "pending" || first.Tracks[1].Total != 2 {
		t.Fatalf("unexpected initial hidden track: %+v", first.Tracks[1])
	}

	// 验证隐藏轨启动时，可见轨必须已经 100% 完成
	sawHiddenStart := false
	for _, ev := range events {
		if ev.ActiveTrack == "hidden" {
			sawHiddenStart = true
			if ev.Tracks[0].Status != "completed" || ev.Tracks[0].Completed != 2 {
				t.Fatalf("hidden track started before visible completed: %+v", ev)
			}
			break
		}
	}
	if !sawHiddenStart {
		t.Fatal("expected to observe hidden track running phase")
	}

	last := events[len(events)-1]
	if last.Status != "completed" || last.Completed != 4 || last.Total != 4 || last.Succeeded != 4 || last.Failed != 0 {
		t.Fatalf("unexpected final event: %+v", last)
	}
	if last.Tracks[0].Status != "completed" || last.Tracks[1].Status != "completed" {
		t.Fatalf("expected both tracks completed, got %+v", last.Tracks)
	}
}

func TestRefreshAllWithOrder_EdgeCases(t *testing.T) {
	rt, _ := newTestRuntime(t)
	ctx := context.Background()

	var mu sync.Mutex
	var events []ProgressEvent
	rt.onBroadcast = func(topic string, payload any) {
		if topic == "aihub.progress" {
			if ev, ok := payload.(ProgressEvent); ok {
				mu.Lock()
				events = append(events, ev)
				mu.Unlock()
			}
		}
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"plan_type": "pro"})
	}))
	defer srv.Close()
	rt.providers.Codex.UsageURL = srv.URL + "/wham/usage"

	seedCodexAccountForOrderTest(t, rt, "a1", "a1@example.com", "tok_a1", 0)
	seedCodexAccountForOrderTest(t, rt, "a2", "a2@example.com", "tok_a2", 1)

	// 1. 全部可见（无隐藏项）：hidden track 标记 skipped
	allVisible := []string{"codex:a2", "codex:a1"}
	if _, err := rt.RefreshAllWithOrder(ctx, PlatformCodex, true, &allVisible); err != nil {
		t.Fatalf("all visible refresh failed: %v", err)
	}
	last := events[len(events)-1]
	if len(last.Tracks) != 2 || last.Tracks[0].Status != "completed" || last.Tracks[1].Status != "skipped" || last.Tracks[1].Total != 0 {
		t.Fatalf("expected visible completed + hidden skipped, got %+v", last.Tracks)
	}

	// 2. 全部被筛选隐藏（visibleKeys 为空切片）：visible track 标记 skipped，hidden 立即运行
	events = nil
	noneVisible := []string{}
	if _, err := rt.RefreshAllWithOrder(ctx, PlatformCodex, true, &noneVisible); err != nil {
		t.Fatalf("all hidden refresh failed: %v", err)
	}
	if len(events) == 0 || events[0].ActiveTrack != "hidden" || events[0].Tracks[0].Status != "skipped" {
		t.Fatalf("expected immediate hidden track when visible empty, got %+v", events)
	}

	// 3. visibleKeys == nil（非 UI 手动调用）：不附带双轨
	events = nil
	if _, err := rt.RefreshAll(ctx, PlatformCodex, true); err != nil {
		t.Fatalf("legacy RefreshAll failed: %v", err)
	}
	if len(events) == 0 || len(events[0].Tracks) != 0 {
		t.Fatalf("expected legacy RefreshAll without dual tracks, got %+v", events)
	}
}
