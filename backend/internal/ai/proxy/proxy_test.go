package proxy

import (
	"context"
	"testing"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/store"
)

func TestProxyServiceCRUDAndResolution(t *testing.T) {
	ctx := context.Background()
	repo, err := store.NewRepository(nil, nil)
	if err != nil {
		t.Fatalf("NewRepository: %v", err)
	}
	defer repo.Close()
	svc := NewService(repo, &hostenv.Env{Isolated: true}, nil, nil)
	defer svc.Bridges.StopAll()
	defer svc.Pool.CloseAll()

	view, err := svc.UpsertProfile(ctx, spi.ProxyProfileInput{
		Name:            "Tokyo",
		RawURL:          "socks5h://u1:s3cr3t@127.0.0.1:1080",
		ExpectedCountry: "jp",
	})
	if err != nil {
		t.Fatalf("UpsertProfile failed: %v", err)
	}
	if !view.HasPassword || view.ExpectedCountry != "JP" {
		t.Fatalf("unexpected view: %+v", view)
	}
	if err = svc.SetAccountBinding(ctx, "alpha", "acc1", spi.ProxyBindingConfig{
		Mode:      spi.ProxyModeProfile,
		ProfileID: view.ID,
	}); err != nil {
		t.Fatalf("SetAccountBinding failed: %v", err)
	}
	spec := svc.ResolveEffectiveForAccount("alpha", "acc1")
	if spec.Mode != spi.ProxyModeCustom || spec.Password != "s3cr3t" || !spec.NeedsLocalBridge() {
		t.Fatalf("unexpected resolved spec: %+v", spec)
	}
	if err = svc.DeleteProfile(ctx, view.ID); err != nil {
		t.Fatalf("DeleteProfile failed: %v", err)
	}
	if len(svc.ListProfiles(ctx)) != 0 {
		t.Fatalf("expected empty profile list after delete")
	}
}
