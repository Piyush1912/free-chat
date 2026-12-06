package auth_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/database/dbtest"
	"github.com/v3danth/free-chat/internal/filter"
	"github.com/v3danth/free-chat/internal/switches"
	"github.com/v3danth/free-chat/internal/user"
	"github.com/v3danth/free-chat/internal/user/usertest"
)

// fakeTwoStep has the second step on for the ids in on; "111111" is the
// only good code.
type fakeTwoStep struct{ on map[uint64]bool }

func (f fakeTwoStep) IsOn(_ context.Context, id uint64) (bool, error) { return f.on[id], nil }
func (f fakeTwoStep) Check(_ context.Context, _ uint64, code string) error {
	if code != "111111" {
		return errors.New("wrong code")
	}
	return nil
}

func newGuardedService(g auth.Guards) (*auth.Service, *usertest.Memory) {
	repo := usertest.NewMemory()
	words := filter.NewLive(filter.New(1000, nil))
	return auth.NewService(repo, auth.NewTokens(secret), fakeIPBans{}, fakePresence{}, fakeGeo{}, words, g, secret), repo
}

func TestStaffSignInAsksForTheCode(t *testing.T) {
	ctx := context.Background()
	steps := fakeTwoStep{on: map[uint64]bool{}}
	svc, _ := newGuardedService(auth.Guards{TwoStep: steps})
	mod, err := svc.CreateStaff(ctx, auth.Registration{Profile: profile("mod_sam"), Email: "sam@example.com", Password: "a-good-password"}, user.RoleModerator)
	if err != nil {
		t.Fatal(err)
	}
	creds := auth.Credentials{Email: "sam@example.com", Password: "a-good-password", Origin: home, AcceptTerms: true}

	if _, err := svc.Login(ctx, creds); err != nil {
		t.Fatalf("staff without two-step on cannot sign in to set it up: %v", err)
	}
	steps.on[mod.ID] = true
	if _, err := svc.Login(ctx, creds); !errors.Is(err, auth.ErrCodeNeeded) {
		t.Fatalf("no code: %v, want ErrCodeNeeded", err)
	}
	creds.Code = "222222"
	if _, err := svc.Login(ctx, creds); err == nil {
		t.Fatal("wrong code signed in")
	}
	creds.Code = "111111"
	if _, err := svc.Login(ctx, creds); err != nil {
		t.Fatalf("good code: %v", err)
	}
	// A wrong password never reaches the code check, so it does not say
	// whether the password was right.
	creds.Password, creds.Code = "wrong-password", ""
	if _, err := svc.Login(ctx, creds); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("wrong password: %v", err)
	}
}

func TestStaffToolsWaitForTheSecondStep(t *testing.T) {
	ctx := context.Background()
	steps := fakeTwoStep{on: map[uint64]bool{}}
	svc, _ := newGuardedService(auth.Guards{TwoStep: steps, StaffTwoStep: true})
	mod, err := svc.CreateStaff(ctx, auth.Registration{Profile: profile("mod_kim"), Email: "kim@example.com", Password: "a-good-password"}, user.RoleModerator)
	if err != nil {
		t.Fatal(err)
	}
	s, err := svc.Login(ctx, auth.Credentials{Email: "kim@example.com", Password: "a-good-password", Origin: home, AcceptTerms: true})
	if err != nil {
		t.Fatal(err)
	}
	ok := func(w http.ResponseWriter, _ *http.Request, _ auth.Identity) { w.WriteHeader(http.StatusNoContent) }
	ip := func(*http.Request) string { return home.IP }
	call := func(h http.Handler) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Bearer "+s.Token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	rec := call(svc.RequireRole(ip, user.RoleModerator, ok))
	var body struct{ Code string }
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != http.StatusForbidden || body.Code != "two_step_needed" {
		t.Fatalf("staff tool before two-step: %d %s", rec.Code, rec.Body)
	}
	if rec := call(svc.RequireStaff(ip, ok)); rec.Code != http.StatusNoContent {
		t.Fatalf("setup route: %d", rec.Code)
	}
	if rec := call(svc.RequireRole(ip, user.RoleUser, ok)); rec.Code != http.StatusNoContent {
		t.Fatalf("plain signed-in route: %d", rec.Code)
	}
	steps.on[mod.ID] = true
	if rec := call(svc.RequireRole(ip, user.RoleModerator, ok)); rec.Code != http.StatusNoContent {
		t.Fatalf("staff tool after two-step: %d", rec.Code)
	}
}

func TestSwitchesPauseTheWaysIn(t *testing.T) {
	ctx := context.Background()
	board, err := switches.Load(ctx, dbtest.Open(t))
	if err != nil {
		t.Fatal(err)
	}
	svc, _ := newGuardedService(auth.Guards{Switches: board})
	isPaused := func(err error) bool {
		e, ok := apperr.As(err)
		return ok && e.Kind == apperr.Paused
	}

	_ = board.Set(ctx, switches.Guests, true, 0)
	if _, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("nova_1"), Origin: home, Entry: agreed}); !isPaused(err) {
		t.Fatalf("guest while paused: %v", err)
	}
	if _, err := svc.Register(ctx, auth.Registration{Profile: profile("nova_2"), Email: "nova@gmail.com", Password: "a-good-password", Origin: home, Entry: agreed}); err != nil {
		t.Fatalf("accounts must stay open while only guests are paused: %v", err)
	}

	_ = board.Set(ctx, switches.Guests, false, 0)
	_ = board.Set(ctx, switches.Signups, true, 0)
	if _, err := svc.Register(ctx, auth.Registration{Profile: profile("nova_3"), Email: "nova3@gmail.com", Password: "a-good-password", Origin: home, Entry: agreed}); !isPaused(err) {
		t.Fatalf("account while paused: %v", err)
	}
	guest, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("nova_4"), Origin: home, Entry: agreed})
	if err != nil {
		t.Fatalf("guest while only accounts are paused: %v", err)
	}
	up := auth.Upgrade{Email: "nova4@gmail.com", Password: "a-good-password"}
	if _, err := svc.Upgrade(ctx, auth.IdentityOf(guest.User), up, home); !isPaused(err) {
		t.Fatalf("saving a guest card while accounts are paused: %v", err)
	}
	if _, err := svc.Login(ctx, auth.Credentials{Email: "nova@gmail.com", Password: "a-good-password", Origin: home, AcceptTerms: true}); err != nil {
		t.Fatalf("members must still sign in: %v", err)
	}
}
