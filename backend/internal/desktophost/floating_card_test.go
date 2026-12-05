package desktophost

import (
	"testing"

	"mote/backend/internal/core/contract"
)

func boolPtr(v bool) *bool       { return &v }
func floatPtr(v float64) *float64 { return &v }

func TestFloatingCardManagerOpacityAndHoverRestore(t *testing.T) {
	mgr := NewFloatingCardManager(true)

	st := mgr.FloatingCardState()
	if st.Opacity != 1.0 {
		t.Fatalf("expected default opacity 1.0, got %v", st.Opacity)
	}
	if mgr.EffectiveOpacity() != 1.0 {
		t.Fatalf("expected default effective opacity 1.0, got %v", mgr.EffectiveOpacity())
	}

	// 调节透明度到 72%，并 clamped 到 [0.50, 1.0]
	st = mgr.SetFloatingCardOptions(contract.FloatingCardOptions{Opacity: floatPtr(0.72)})
	if st.Opacity != 0.72 || mgr.EffectiveOpacity() != 0.72 {
		t.Fatalf("expected opacity=0.72 effective=0.72, got state=%v effective=%v", st.Opacity, mgr.EffectiveOpacity())
	}

	// 鼠标移入临时恢复 100%，但不能覆盖用户配置的 0.72
	st = mgr.SetFloatingCardOptions(contract.FloatingCardOptions{HoverOpaque: boolPtr(true)})
	if st.Opacity != 0.72 {
		t.Fatalf("hoverOpaque must not overwrite configured opacity, got %v", st.Opacity)
	}
	if mgr.EffectiveOpacity() != 1.0 {
		t.Fatalf("expected effective opacity 1.0 while hovering, got %v", mgr.EffectiveOpacity())
	}

	// 鼠标移出后恢复 0.72
	st = mgr.SetFloatingCardOptions(contract.FloatingCardOptions{HoverOpaque: boolPtr(false)})
	if st.Opacity != 0.72 || mgr.EffectiveOpacity() != 0.72 {
		t.Fatalf("expected restored opacity 0.72 after hover leave, got state=%v effective=%v", st.Opacity, mgr.EffectiveOpacity())
	}

	// 边界裁剪验证
	st = mgr.SetFloatingCardOptions(contract.FloatingCardOptions{Opacity: floatPtr(0.2)})
	if st.Opacity != 0.50 {
		t.Fatalf("expected opacity clamped to 0.50, got %v", st.Opacity)
	}
	st = mgr.SetFloatingCardOptions(contract.FloatingCardOptions{Opacity: floatPtr(1.4)})
	if st.Opacity != 1.0 {
		t.Fatalf("expected opacity clamped to 1.0, got %v", st.Opacity)
	}

	// 隐藏/重开复位 hoverOpaque
	mgr.SetFloatingCardOptions(contract.FloatingCardOptions{Opacity: floatPtr(0.75), HoverOpaque: boolPtr(true)})
	if _, err := mgr.ToggleFloatingCard("http://127.0.0.1:0", boolPtr(false)); err != nil {
		t.Fatalf("toggle hide failed: %v", err)
	}
	if mgr.EffectiveOpacity() != 0.75 {
		t.Fatalf("expected hoverOpaque reset on hide, got effective=%v", mgr.EffectiveOpacity())
	}
}
