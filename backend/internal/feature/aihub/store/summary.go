package store

import "mote/backend/internal/feature/aihub/model"

func ComputeSummary(
	codex []model.CodexAccountRecord,
	ag []model.AntigravityAccountRecord,
	wb []model.WorkBuddyAccountRecord,
	trae []model.TraeAccountRecord,
	qoder []model.QoderAccountRecord,
	kiro []model.KiroAccountRecord,
	cursor []model.CursorAccountRecord,
	clients []model.PlatformClientStatus,
	recycledCount int,
) model.QuotaSummary {
	s := model.QuotaSummary{
		TotalAccounts:    len(codex) + len(ag) + len(wb) + len(trae) + len(qoder) + len(kiro) + len(cursor),
		CodexCount:       len(codex),
		AntigravityCount: len(ag),
		WorkBuddyCount:   len(wb),
		TraeCount:        len(trae),
		QoderCount:       len(qoder),
		KiroCount:        len(kiro),
		CursorCount:      len(cursor),
		RecycledCount:    recycledCount,
	}
	for _, c := range clients {
		if c.Detected {
			s.DetectedClients++
		}
	}
	for _, a := range codex {
		if a.RequiresReauth || a.Disabled || a.DeviceRestricted {
			s.NeedsReauthAccounts++
		}
		if a.Quota != nil && ((a.Quota.HourlyPresent && a.Quota.HourlyPercentage <= 20) || (a.Quota.WeeklyPresent && a.Quota.WeeklyPercentage <= 20)) {
			s.LowQuotaAccounts++
		} else if !a.RequiresReauth && !a.Disabled && !a.DeviceRestricted {
			s.HealthyAccounts++
		}
	}
	for _, a := range ag {
		if a.RequiresReauth || a.Disabled || (a.Quota != nil && a.Quota.IsForbidden) {
			s.NeedsReauthAccounts++
		}
		low := false
		if a.Quota != nil {
			for _, b := range a.Quota.Buckets {
				if b.Percentage <= 20 {
					low = true
					break
				}
			}
		}
		if low {
			s.LowQuotaAccounts++
		} else if !a.RequiresReauth && !a.Disabled && (a.Quota == nil || !a.Quota.IsForbidden) {
			s.HealthyAccounts++
		}
	}
	for _, a := range wb {
		if a.Checkin != nil && a.Checkin.CheckedInToday {
			s.WorkBuddyCheckedIn++
		}
		if a.RequiresReauth {
			s.NeedsReauthAccounts++
		}
		if a.Quota != nil {
			if a.Quota.HasTotalLeft {
				s.WorkBuddyTotalLeft += a.Quota.TotalLeft
			}
			s.WorkBuddyExpiring += a.Quota.Expiring24h
			if !a.Quota.Unlimited && (!a.Quota.DosageNormal || (a.Quota.HasTotalLeft && a.Quota.TotalLeft <= 10)) {
				s.LowQuotaAccounts++
				continue
			}
		}
		if !a.RequiresReauth {
			s.HealthyAccounts++
		}
	}
	for _, a := range trae {
		if a.Checkin != nil && a.Checkin.CheckedInToday {
			s.TraeCheckedIn++
		}
		if a.RequiresReauth {
			s.NeedsReauthAccounts++
		}
		if a.Quota != nil && a.Quota.HasUsage && (a.Quota.UsageExhausted || a.Quota.RemainingPercent <= 20) {
			s.LowQuotaAccounts++
		} else if !a.RequiresReauth {
			s.HealthyAccounts++
		}
	}
	for _, a := range qoder {
		if a.Checkin != nil && a.Checkin.CheckedInToday {
			s.QoderCheckedIn++
		}
		if a.RequiresReauth {
			s.NeedsReauthAccounts++
		}
		if a.Quota != nil && a.Quota.HasUsage && a.Quota.RemainingPercent <= 20 {
			s.LowQuotaAccounts++
		} else if !a.RequiresReauth {
			s.HealthyAccounts++
		}
	}
	for _, a := range kiro {
		if a.RequiresReauth || a.IsBanned {
			s.NeedsReauthAccounts++
		}
		if a.Quota != nil && a.Quota.HasCredits && a.Quota.RemainingPercent <= 20 {
			s.LowQuotaAccounts++
		} else if !a.RequiresReauth && !a.IsBanned {
			s.HealthyAccounts++
		}
	}
	for _, a := range cursor {
		if a.RequiresReauth || a.IsBanned {
			s.NeedsReauthAccounts++
		}
		if a.Quota != nil && a.Quota.HasUsage && a.Quota.RemainingPercent <= 20 {
			s.LowQuotaAccounts++
		} else if !a.RequiresReauth && !a.IsBanned {
			s.HealthyAccounts++
		}
	}
	return s
}
