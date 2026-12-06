package qoder

import (
	"testing"

	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

func TestQoderDriverDescriptorAndChannelIsolation(t *testing.T) {
	drv := NewDriver(providers.Deps{})
	if drv.ID() != model.PlatformQoder || drv.Descriptor().ID != model.PlatformQoder {
		t.Fatalf("unexpected qoder descriptor: %+v", drv.Descriptor())
	}
	cnInfo := map[string]any{"email": "u@cn.test", "login_source": "qoder_cn"}
	if err := ValidateChannelMarker(cnInfo, nil, model.QoderChannelGlobal); err == nil {
		t.Fatalf("expected CN marker rejected on Global channel")
	}
	if err := ValidateChannelMarker(cnInfo, nil, model.QoderChannelCN); err != nil {
		t.Fatalf("expected CN marker accepted on CN channel, got %v", err)
	}
}
