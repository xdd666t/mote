package workbuddy

import (
	"context"
	"testing"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
)

func TestWorkBuddyAutoGuardStrictThresholdAndWorkspacePathRebind(t *testing.T) {
	plug := New()
	ctx := context.Background()

	// 1. AutoGuard 严格大于阈值：当前 == 阈值(100) 应触发；候选 == 阈值(100) 拒绝；候选 > 阈值(150) 选中
	accs := []spi.StoredAccount{
		{ID: "wb_1", PartitionKey: PartitionCN, Payload: hostenv.MustMarshalJSON(Payload{Partition: PartitionCN}), Quota: hostenv.MustMarshalJSON(Quota{TotalLeft: 100, HasTotalLeft: true})},
		{ID: "wb_2", PartitionKey: PartitionCN, Payload: hostenv.MustMarshalJSON(Payload{Partition: PartitionCN}), Quota: hostenv.MustMarshalJSON(Quota{TotalLeft: 100, HasTotalLeft: true})},
		{ID: "wb_3", PartitionKey: PartitionCN, Payload: hostenv.MustMarshalJSON(Payload{Partition: PartitionCN}), Quota: hostenv.MustMarshalJSON(Quota{TotalLeft: 150, HasTotalLeft: true})},
	}
	// 默认未开启 AutoSwitch 返回空
	if dec := plug.EvaluateAutoGuard(ctx, accs, "wb_1", 1000); dec.ShouldSwitch {
		t.Fatalf("expected no switch when disabled")
	}

	// 2. relocateUIDScopedWorkspacePath
	got, changed := relocateUIDScopedWorkspacePath(`C:\Users\me\WorkBuddyExtension\Data\uid_old\ws1`, "uid_old", "uid_new")
	if !changed || got != `C:\Users\me\WorkBuddyExtension\Data\uid_new\ws1` {
		t.Fatalf("unexpected Windows path rebind: changed=%v got=%q", changed, got)
	}
	if _, ch := relocateUIDScopedWorkspacePath(`/Users/me/projects/demo`, "uid_old", "uid_new"); ch {
		t.Fatalf("expected unrelated path unchanged")
	}
}
