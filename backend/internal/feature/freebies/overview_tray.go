package freebies

import (
	"context"
	"fmt"
	"math"
	"time"

	"mote/backend/internal/core/contract"
)

const (
	TrayActionOpenRadar      = "freebies:open"
	TrayActionCheckinAllDue  = "freebies:checkin_all"
	TrayActionRefreshFeedNow = "freebies:refresh_feeds"
)

var _ contract.TrayContributor = (*Runtime)(nil)

func (rt *Runtime) buildOverview(ctx context.Context, offers []OfferItem, tasks []CheckinTask, accs []AccountRecord, logs []CheckinLogEntry, keys []VaultKeyRecord) OverviewStats {
	now := time.Now()
	nowMs := now.UnixMilli()
	todayStr := now.In(beijingLocation()).Format("2006-01-02")

	taskMap := make(map[string]CheckinTask, len(tasks))
	for _, t := range tasks {
		taskMap[t.ID] = t
	}

	ov := OverviewStats{
		Date:        todayStr,
		AIPlatforms: []contract.AICheckinPlatformSummary{},
		Trend14d:    build14DayTrend(now, logs),
	}

	for _, acc := range accs {
		t, ok := taskMap[acc.TaskID]
		if !ok || !t.Enabled || !acc.Enabled {
			continue
		}
		ov.FreebiesTotalAccounts++
		logicalToday := logicalCheckinDate(now, t.ResetHour)
		if acc.LastCheckinDate == logicalToday && (acc.Status == StatusOK || acc.Status == StatusAlready) {
			ov.FreebiesDoneToday++
		} else {
			ov.FreebiesPendingToday++
		}
		if acc.Status == StatusNeedsHuman || rt.isHumanWaiting(acc.ID) {
			ov.FreebiesNeedsHuman++
		}
		if acc.CircuitOpen {
			ov.FreebiesCircuitOpen++
		}
	}

	if rt.aiCheckins != nil {
		aiList := rt.aiCheckins.SummarizeCheckins(ctx)
		if aiList != nil {
			ov.AIPlatforms = aiList
		}
	}

	ov.TotalAllAccounts = ov.FreebiesTotalAccounts
	ov.DoneAllToday = ov.FreebiesDoneToday
	ov.PendingAllToday = ov.FreebiesPendingToday
	for _, p := range ov.AIPlatforms {
		ov.TotalAllAccounts += p.TotalAccounts
		ov.DoneAllToday += p.CheckedInTodayCount
		ov.PendingAllToday += p.PendingCount
	}

	for _, o := range offers {
		if o.RemovedAt > 0 {
			continue
		}
		ov.ActiveOffersCount++
		ov.TotalCNYValue += o.CNYValue
		if o.DiffStatus == "new" {
			ov.NewOffersCount++
		}
		if o.ExpiringSoon {
			ov.ExpiringOffersCount++
		}
	}
	ov.TotalCNYValue = math.Round(ov.TotalCNYValue*10) / 10

	soonCutoff := nowMs + int64(7*24*time.Hour/time.Millisecond)
	ov.VaultKeysCount = len(keys)
	for _, k := range keys {
		if k.Status == "healthy" || k.Status == "expiring" {
			ov.VaultHealthyCount++
		}
		if k.ExpiresAt > nowMs && k.ExpiresAt <= soonCutoff {
			ov.VaultExpiringCount++
		}
	}
	return ov
}

func build14DayTrend(now time.Time, logs []CheckinLogEntry) []DailyTrendPoint {
	bj := now.In(beijingLocation())
	points := make([]DailyTrendPoint, 14)
	idxByDate := make(map[string]int, 14)
	for i := 0; i < 14; i++ {
		d := bj.AddDate(0, 0, -(13 - i)).Format("2006-01-02")
		points[i] = DailyTrendPoint{Date: d}
		idxByDate[d] = i
	}
	for _, l := range logs {
		if l.CreatedAt <= 0 {
			continue
		}
		d := time.UnixMilli(l.CreatedAt).In(beijingLocation()).Format("2006-01-02")
		idx, ok := idxByDate[d]
		if !ok {
			continue
		}
		switch l.Status {
		case StatusOK:
			points[idx].Success++
		case StatusAlready:
			points[idx].Already++
		default:
			points[idx].Failed++
		}
	}
	return points
}

// TrayContribution 向系统托盘贡献「羊毛雷达」实时签到进度与一键补签入口。
func (rt *Runtime) TrayContribution() contract.TrayContribution {
	if rt == nil || rt.repo == nil {
		return contract.TrayContribution{}
	}
	ctx := context.Background()
	tasks, _ := rt.repo.listTasks(ctx)
	accs, _ := rt.repo.listAccounts(ctx)
	ov := rt.buildOverview(ctx, nil, tasks, accs, nil, nil)

	label := "羊毛雷达"
	var tips []string
	if ov.TotalAllAccounts > 0 {
		label = fmt.Sprintf("羊毛雷达 (%d/%d 已签)", ov.DoneAllToday, ov.TotalAllAccounts)
		tips = append(tips, fmt.Sprintf("今日签到 %d/%d", ov.DoneAllToday, ov.TotalAllAccounts))
	}
	if ov.FreebiesNeedsHuman > 0 {
		label = fmt.Sprintf("羊毛雷达 (待人工 %d)", ov.FreebiesNeedsHuman)
		tips = append(tips, fmt.Sprintf("待人工验证 %d 项", ov.FreebiesNeedsHuman))
	}

	sub := []contract.TrayMenuItemSpec{
		{ID: "freebies-open", Label: "打开羊毛雷达工作台", ActionID: TrayActionOpenRadar},
		{ID: "freebies-checkin-all", Label: fmt.Sprintf("一键补签今日待签 (%d)", ov.PendingAllToday), ActionID: TrayActionCheckinAllDue},
		{ID: "freebies-refresh-feeds", Label: "立即同步全网羊毛情报", ActionID: TrayActionRefreshFeedNow},
	}

	return contract.TrayContribution{
		TooltipFragments: tips,
		Items: []contract.TrayMenuItemSpec{
			{ID: "freebies-sep", Separator: true},
			{ID: "freebies-root", Label: label, Submenu: sub},
		},
	}
}

func (rt *Runtime) HandleTrayAction(ctx context.Context, actionID string) (bool, error) {
	switch actionID {
	case TrayActionOpenRadar:
		if rt.navigateMain != nil {
			return true, rt.navigateMain("freebies", "overview")
		}
		return true, nil
	case TrayActionCheckinAllDue:
		go func() {
			runCtx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			_, _ = rt.RunAllDueCheckins(runCtx, "tray", true)
		}()
		return true, nil
	case TrayActionRefreshFeedNow:
		go func() {
			runCtx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			_, _ = rt.RefreshFeeds(runCtx, "", true)
		}()
		return true, nil
	default:
		return false, nil
	}
}
