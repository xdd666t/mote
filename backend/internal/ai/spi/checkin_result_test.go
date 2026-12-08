package spi

import (
	"errors"
	"testing"
)

func TestCheckinRecordSeparatesAlreadyFromFailed(t *testing.T) {
	var rec CheckinLogRecord

	rec.AppendResult("a", "A", CheckinState{CheckedInToday: true, LastMessage: "签到成功"}, nil)
	rec.AppendResult("b", "B", CheckinState{CheckedInToday: true, Already: true}, nil)
	rec.AppendAlready("c", "C", "")
	rec.AppendResult("d", "D", CheckinState{}, errors.New("HTTP 500"))
	rec.AppendResult("e", "E", CheckinState{LastMessage: "签到未完成 (code=1)"}, nil)

	if rec.SuccessCount != 1 || rec.AlreadyCheckedCount != 2 || rec.FailedCount != 2 {
		t.Fatalf("counts = ok %d / already %d / failed %d", rec.SuccessCount, rec.AlreadyCheckedCount, rec.FailedCount)
	}
	want := []string{CheckinStatusOK, CheckinStatusAlready, CheckinStatusAlready, CheckinStatusFailed, CheckinStatusFailed}
	for i, w := range want {
		if rec.Entries[i].Status != w {
			t.Fatalf("entry %d status = %q, want %q", i, rec.Entries[i].Status, w)
		}
	}
	if rec.Entries[2].Message != "今日已签到" {
		t.Fatalf("already message = %q", rec.Entries[2].Message)
	}

	ev := CheckinProgress("t1", "p", "cancelled", len(rec.Entries), 8, rec, "x")
	if ev.Kind != "batch_checkin" || ev.Status != "cancelled" || ev.Succeeded != 1 || ev.Already != 2 || ev.Failed != 2 || ev.Completed != 5 || ev.Total != 8 {
		t.Fatalf("unexpected progress event: %+v", ev)
	}
}
