package desktophost

import (
	"context"
	"testing"

	"mote/backend/internal/core/contract"
)

func TestFreebiesSessionHelpers(t *testing.T) {
	if got := sanitizeFreebiesSessionName("my site / acc#1"); got != "freebies_my_site_acc_1" {
		t.Fatalf("unexpected sanitized session name: %s", got)
	}
	if !isAllowedExternalNavURL("https://example.com/checkin") {
		t.Fatal("https should be allowed")
	}
	if isAllowedExternalNavURL("file:///C:/Windows/win.ini") || isAllowedExternalNavURL("javascript:alert(1)") || isAllowedExternalNavURL("mygo://app") {
		t.Fatal("dangerous schemes must be blocked")
	}

	hdr := buildCookieHeader([]contract.FreebiesCookie{
		{Name: "b", Value: "2", Path: "/"},
		{Name: "a", Value: "1", Path: "/"},
		{Name: "a", Value: "override", Path: "/api"},
	})
	if hdr != "a=override; b=2" {
		t.Fatalf("unexpected cookie header: %s", hdr)
	}

	if got := rootMatchDomain("sub.api.example.com"); got != "example.com" {
		t.Fatalf("unexpected rootMatchDomain: %s", got)
	}
}

func TestFreebiesSessionManagerHeadless(t *testing.T) {
	mgr := NewFreebiesSessionManager(true)
	if err := mgr.OpenLoginWindow(contract.FreebiesLoginSessionReq{
		SessionName: "acc_1",
		StartURL:    "javascript:alert(1)",
	}); err == nil {
		t.Fatal("expected invalid URL error")
	}
	if err := mgr.OpenLoginWindow(contract.FreebiesLoginSessionReq{
		SessionName: "acc_1",
		StartURL:    "https://example.com/login",
	}); err != nil {
		t.Fatalf("unexpected open error: %v", err)
	}
	capRes, err := mgr.CaptureSession(context.Background(), contract.FreebiesCaptureReq{
		SessionName: "acc_1",
		TargetURL:   "https://example.com/login",
	})
	if err != nil || capRes.CurrentURL != "https://example.com/login" || !capRes.WindowOpen {
		t.Fatalf("unexpected capture result: %+v err=%v", capRes, err)
	}
	inspRes, err := mgr.InspectLoginSession(context.Background(), contract.FreebiesCaptureReq{
		SessionName: "acc_1",
		TargetURL:   "https://example.com/login",
	})
	if err != nil || !inspRes.WindowOpen {
		t.Fatalf("unexpected inspect result: %+v err=%v", inspRes, err)
	}
	visRes, err := mgr.RunPageVisitCheckin(context.Background(), contract.FreebiesPageVisitReq{
		SessionName: "acc_1",
		URL:         "https://example.com/checkin",
	})
	if err != nil || visRes.Status != "ok" {
		t.Fatalf("unexpected visit result: %+v err=%v", visRes, err)
	}
	if err := mgr.ClearSessionData("acc_1"); err != nil {
		t.Fatalf("unexpected clear error: %v", err)
	}
	mgr.CloseAll()
}

func TestClassifyVisitReport(t *testing.T) {
	res := classifyVisitReport(domProbeReport{
		URL:        "https://example.com/wallet",
		Title:      "钱包",
		TextSample: "签到成功！获得 +100 积分",
	}, contract.FreebiesPageVisitReq{
		SuccessKeywords: []string{"签到成功"},
		RewardRegex:     `\+(\d+\s*积分)`,
	})
	if res.Status != "ok" || res.RewardText != "100 积分" {
		t.Fatalf("unexpected classify result: %+v", res)
	}

	already := classifyVisitReport(domProbeReport{
		URL:        "https://example.com/wallet",
		TextSample: "今日已签到，明天再来",
	}, contract.FreebiesPageVisitReq{
		AlreadyKeywords: []string{"今日已签到"},
	})
	if already.Status != "already" {
		t.Fatalf("expected already, got %+v", already)
	}
}
