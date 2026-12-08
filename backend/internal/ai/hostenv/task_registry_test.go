package hostenv

import (
	"context"
	"testing"
)

func TestTaskRegistryCancelsAllInstancesAndUnregisters(t *testing.T) {
	var reg TaskRegistry
	ctx1, done1 := reg.Register(context.Background(), "job")
	ctx2, done2 := reg.Register(context.Background(), "job")
	ctxOther, doneOther := reg.Register(context.Background(), "other")
	defer doneOther()

	if !reg.Cancel("job") {
		t.Fatal("Cancel should report running tasks")
	}
	if ctx1.Err() == nil || ctx2.Err() == nil {
		t.Fatal("all instances under the same id must be cancelled")
	}
	if ctxOther.Err() != nil {
		t.Fatal("other ids must not be cancelled")
	}
	done1()
	done2()
	if reg.Cancel("job") {
		t.Fatal("finished tasks must be unregistered")
	}
	if reg.Cancel("missing") {
		t.Fatal("unknown id must report false")
	}
}
