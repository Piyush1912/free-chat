package admin_test

import (
	"context"
	"testing"

	"github.com/v3danth/free-chat/internal/admin"
	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/capacity"
	"github.com/v3danth/free-chat/internal/database/dbtest"
	"github.com/v3danth/free-chat/internal/moderation"
	"github.com/v3danth/free-chat/internal/switches"
)

type resetStub struct{ reset, signedOut []uint64 }

func (r *resetStub) Reset(_ context.Context, id uint64) error {
	r.reset = append(r.reset, id)
	return nil
}

func TestSwitchesAndResetsAreAudited(t *testing.T) {
	ctx, actor := context.Background(), auth.Identity{UserID: 0}
	board, err := switches.Load(ctx, dbtest.Open(t))
	if err != nil {
		t.Fatal(err)
	}
	audit, steps := &auditStub{}, &resetStub{}
	svc := admin.NewService(nil, &liveStub{}, nil, nil, audit, capacity.New(0, nil), nil)
	svc.Board, svc.TwoStep = board, steps
	svc.SignOut = func(_ context.Context, id uint64) error {
		steps.signedOut = append(steps.signedOut, id)
		return nil
	}

	if err := svc.SetSwitch(ctx, actor, switches.Photos, true); err != nil {
		t.Fatal(err)
	}
	if board.Check(switches.Photos) == nil {
		t.Fatal("photos still on")
	}
	list, err := svc.Switches(ctx)
	if err != nil || len(list) != 3 || !list[2].Off {
		t.Fatalf("switches: %+v, %v", list, err)
	}
	if err := svc.ResetTwoStep(ctx, actor, 5); err != nil {
		t.Fatal(err)
	}
	if len(steps.reset) != 1 || len(steps.signedOut) != 1 || steps.signedOut[0] != 5 {
		t.Fatalf("reset %v, signed out %v", steps.reset, steps.signedOut)
	}
	want := []moderation.Action{
		{Action: moderation.ActSetSwitch, Detail: "photos off"},
		{Action: moderation.ActResetTwoStep, TargetUserID: 5},
	}
	if len(audit.logged) != len(want) {
		t.Fatalf("audit: %+v", audit.logged)
	}
	for i, w := range want {
		if got := audit.logged[i]; got.Action != w.Action || got.Detail != w.Detail || got.TargetUserID != w.TargetUserID {
			t.Errorf("audit %d: %+v, want %+v", i, got, w)
		}
	}
}
