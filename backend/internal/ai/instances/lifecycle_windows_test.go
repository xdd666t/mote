package instances

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"

	"mote/backend/internal/ai/fingerprint"
	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/proxy"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/store"
	"mote/backend/internal/core/foundation"
)

func TestAuditWindows(t *testing.T) {
	if os.Getenv("MOTE_AUDIT_CHILD") == "1" {
		time.Sleep(12 * time.Second)
		return
	}
	ctx := context.Background()
	r, e := store.NewRepository(nil, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	dir := t.TempDir()
	env := &hostenv.Env{AppPaths: foundation.AppPaths{DataDir: dir}, Home: dir, Isolated: true, ProcLauncher: hostenv.OSClientLauncher{}}
	s := NewService(r, env, proxy.NewService(r, env, nil, nil), fingerprint.NewService(r, nil), stubResolver{p: stubInstPlugin{}})
	i, e := s.Upsert(ctx, spi.ManagedInstanceInput{Platform: "alpha", Name: "audit"})
	if e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestAuditWindows$")
	cmd.Env = append(os.Environ(), "MOTE_AUDIT_CHILD=1")
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	i.LastPID = uint32(cmd.Process.Pid)
	if e = r.SaveInstance(ctx, i); e != nil {
		t.Fatal(e)
	}
	i, _, _ = r.GetInstance(ctx, i.ID)
	if pid := s.ResolveLivePID(i); pid == i.LastPID {
		t.Errorf("real non-Alpha test child PID %d attributed to Alpha", pid)
	}
}
