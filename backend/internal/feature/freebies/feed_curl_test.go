package freebies

import (
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
)

const sampleAihotMD = `# 大模型免费额度与免费 API：Token 羊毛

- 网页版：https://aihot.news/free-tokens
- 更新：2026-12-07 09:20（北京时间）

## 每天都能领（2 个）

### 长亭 MonkeyCode 每日签到领 100 积分

- 提供方：长亭 MonkeyCode
- 能领多少：≈¥0.5（每天 · 100 积分）
- 怎么领：打开钱包手动签到领取。
- 能用在：DeepSeek V4 Pro、GLM-5.1
- 门槛：限产品内使用、需手动签到
- 有效期：长期有效
- 截止：2026-12-31 23:59（北京时间）
- 核实：2026-11-28 22:04
- 去领：https://monkeycode.example.com/checkin

### Cloudflare Workers AI 每天免费 1 万 Neurons

- 提供方：Cloudflare
- 能领多少：1 万 Neurons
- 怎么领：免费计划通过 REST API 调用。
- 能用在：Gemma 4 26B
- 门槛：免费计划超额即停
- 去领：https://developers.cloudflare.com/workers-ai/

## 每月都能领（1 个）

### 蚂蚁百灵每月 1 日送 10 元抵扣券

- 提供方：蚂蚁百灵
- 能领多少：¥10（每月 · 面值）
- 门槛：新计费平台
- 去领：https://developer.ant-ling.com/

## 回答提示

### 不应解析的提示标题
- 提供方：忽略
`

func TestParseAihotMarkdown(t *testing.T) {
	updated, items := ParseAihotMarkdown(DefaultAihotFeedID, sampleAihotMD)
	if updated != "2026-12-07 09:20（北京时间）" {
		t.Fatalf("unexpected sourceUpdated: %q", updated)
	}
	if len(items) != 3 {
		t.Fatalf("expected 3 items (excluding answer hint), got %d", len(items))
	}
	if items[0].Category != OfferCatDaily || items[0].CNYValue != 0.5 || items[0].DeadlineAt == 0 {
		t.Fatalf("unexpected item[0]: %+v", items[0])
	}
	if len(items[0].Thresholds) != 2 {
		t.Fatalf("expected 2 thresholds, got %v", items[0].Thresholds)
	}
	if items[2].Category != OfferCatMonthly || items[2].CNYValue != 10 {
		t.Fatalf("unexpected item[2]: %+v", items[2])
	}
}

func TestParseCurlCommandBashAndCmd(t *testing.T) {
	bashCurl := `curl 'https://relay.example.com/api/user/checkin' \
  -X POST \
  -H 'Accept: application/json' \
  -H 'Cookie: session=abc123; theme=dark' \
  -H 'Authorization: Bearer sk-secret-token' \
  -H 'New-Api-User: 42' \
  -H 'X-Custom-Token: tok999' \
  --data-raw '{"source":"web"}'`

	res, err := ParseCurlCommand(bashCurl)
	if err != nil {
		t.Fatalf("ParseCurlCommand bash failed: %v", err)
	}
	if res.HTTPConfig.Method != "POST" || res.HTTPConfig.URL != "https://relay.example.com/api/user/checkin" {
		t.Fatalf("unexpected http config: %+v", res.HTTPConfig)
	}
	if res.HTTPConfig.BalanceURL != "https://relay.example.com/api/user/self" {
		t.Fatalf("expected auto NewAPI balance URL, got %q", res.HTTPConfig.BalanceURL)
	}
	if res.ExtractedSecrets.Cookie != "session=abc123; theme=dark" || res.ExtractedSecrets.UserID != "42" {
		t.Fatalf("unexpected secrets: %+v", res.ExtractedSecrets)
	}
	if res.HTTPConfig.Headers["New-Api-User"] != "{{userId}}" || res.HTTPConfig.Headers["X-Custom-Token"] != "{{header:X-Custom-Token}}" {
		t.Fatalf("sensitive headers must become placeholders: %+v", res.HTTPConfig.Headers)
	}
	if _, leaked := res.HTTPConfig.Headers["Cookie"]; leaked {
		t.Fatal("Cookie header must not remain in reusable HTTPConfig")
	}

	cmdCurl := "curl ^\"https://api.example.com/sign^\" ^\n  -H ^\"Authorization: Bearer cmd-tok^\" ^\n  -d ^\"ok=1^\""
	cmdRes, err := ParseCurlCommand(cmdCurl)
	if err != nil {
		t.Fatalf("ParseCurlCommand cmd failed: %v", err)
	}
	if cmdRes.HTTPConfig.Method != "POST" || cmdRes.ExtractedSecrets.Authorization != "Bearer cmd-tok" {
		t.Fatalf("unexpected cmd parse: %+v", cmdRes)
	}
}

func TestFeedSyncGzipETagAndDiff(t *testing.T) {
	version := 1
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			w.WriteHeader(http.StatusNotAcceptable)
			return
		}
		etag := `"v1"`
		if version == 2 {
			etag = `"v2"`
		}
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("ETag", etag)
		gz := gzip.NewWriter(w)
		defer gz.Close()
		if version == 1 {
			_, _ = gz.Write([]byte(sampleAihotMD))
		} else {
			mod := strings.Replace(sampleAihotMD, "¥10", "¥20", 1) + "\n## 每天都能领（1 个）\n\n### 新羊毛每日送 50 积分\n- 提供方：NewCo\n- 能领多少：≈¥1\n- 去领：https://newco.example.com\n"
			_, _ = gz.Write([]byte(mod))
		}
	}))
	defer srv.Close()

	rt := newTestRuntime(t, nil, nil)
	ctx := context.Background()
	feed, err := rt.UpsertFeed(ctx, FeedSource{
		ID:          "test-feed",
		Name:        "Test Feed",
		Kind:        "custom_md",
		URL:         srv.URL,
		Enabled:     true,
		CooldownMin: 30,
	})
	if err != nil {
		t.Fatalf("UpsertFeed failed: %v", err)
	}

	// First fetch
	res1, err := rt.RefreshFeeds(ctx, feed.ID, true)
	if err != nil || len(res1) != 1 || res1[0].Status != "updated" || res1[0].Total != 3 {
		t.Fatalf("unexpected first sync: %+v err=%v", res1, err)
	}

	// Second fetch hits ETag 304
	res2, err := rt.RefreshFeeds(ctx, feed.ID, true)
	if err != nil || len(res2) != 1 || res2[0].Status != "not_modified" {
		t.Fatalf("expected 304 not_modified, got %+v err=%v", res2, err)
	}

	// Third fetch detects new + changed diff
	version = 2
	res3, err := rt.RefreshFeeds(ctx, feed.ID, true)
	if err != nil || len(res3) != 1 || res3[0].Added != 1 || res3[0].Changed != 1 {
		t.Fatalf("expected added=1 changed=1, got %+v err=%v", res3, err)
	}
}

func newTestRuntime(t *testing.T, host interface{}, aiProv interface{}) *Runtime {
	t.Helper()
	dir := t.TempDir()
	paths := foundation.AppPaths{
		DataDir:    dir,
		DBPath:     filepath.Join(dir, "mote.db"),
		TempDir:    filepath.Join(dir, "tmp"),
		RuntimeDir: filepath.Join(dir, "rt"),
	}
	store, err := persistence.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatalf("OpenStore failed: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	vault, err := persistence.OpenSecretVault(paths.DataDir)
	if err != nil {
		t.Fatalf("OpenSecretVault failed: %v", err)
	}
	deps := RuntimeDeps{
		Paths:  paths,
		Store:  store,
		Vault:  vault,
		Logger: logging.NewLogger(100),
	}
	if h, ok := host.(sessionHostIface); ok {
		deps.SessionHost = h
	}
	if a, ok := aiProv.(aiCheckinIface); ok {
		deps.AICheckins = a
	}
	rt, err := NewRuntime(deps)
	if err != nil {
		t.Fatalf("NewRuntime failed: %v", err)
	}
	t.Cleanup(func() { _ = rt.Shutdown(context.Background()) })
	// 缩短测试中调度抖动
	_, _ = rt.UpdatePolicy(context.Background(), PolicyConfig{
		AutoCheckinEnabled:   true,
		WindowStart:          "08:30",
		WindowEnd:            "10:30",
		MinJitterSec:         1,
		MaxJitterSec:         1,
		CircuitThreshold:     2,
		AutoRefreshFeedHours: 6,
		LogRetentionCount:    100,
	})
	_ = time.Second
	return rt
}
