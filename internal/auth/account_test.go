package auth_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/httpx"
	"github.com/v3danth/free-chat/internal/user"
	"github.com/v3danth/free-chat/internal/user/usertest"
)

// fakeRemover deletes from the in-memory users, as janitor.Accounts does
// from the database.
type fakeRemover struct {
	users   *usertest.Memory
	removed []uint64
}

func (f *fakeRemover) Remove(_ context.Context, id uint64) error {
	f.removed = append(f.removed, id)
	f.users.Delete(id)
	return nil
}

// accountServer serves the account calls over a fresh service.
type accountServer struct {
	t       *testing.T
	svc     *auth.Service
	users   *usertest.Memory
	remover *fakeRemover
	mux     *http.ServeMux
}

func newAccountServer(t *testing.T) *accountServer {
	svc, users, _ := newService()
	mux := http.NewServeMux()
	auth.Routes(mux, svc, httpx.NewIPResolver(false, nil))
	remover := &fakeRemover{users: users}
	auth.AccountRoutes(mux, svc, remover, httpx.NewIPResolver(false, nil))
	return &accountServer{t: t, svc: svc, users: users, remover: remover, mux: mux}
}

// call sends body to method path as the holder of token and decodes the
// answer into a map (nil for an empty answer).
func (a *accountServer) call(method, path, token, body string) (int, map[string]any) {
	a.t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.RemoteAddr = "203.0.113.9:5555"
	a.mux.ServeHTTP(rec, req)
	var out map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			a.t.Fatalf("%s %s: %v in %s", method, path, err, rec.Body)
		}
	}
	return rec.Code, out
}

func (a *accountServer) guest(name string) auth.Session {
	a.t.Helper()
	s, err := a.svc.CreateGuest(context.Background(), auth.GuestSignup{Profile: profile(name), Origin: home, Entry: agreed})
	if err != nil {
		a.t.Fatal(err)
	}
	return s
}

func (a *accountServer) member(name, email string) auth.Session {
	a.t.Helper()
	ctx := context.Background()
	if _, err := a.svc.Register(ctx, auth.Registration{Profile: profile(name), Email: email, Password: "hunter22!", Origin: home, Entry: agreed}); err != nil {
		a.t.Fatal(err)
	}
	s, err := a.svc.Login(ctx, auth.Credentials{Email: email, Password: "hunter22!", Origin: home, AcceptTerms: true})
	if err != nil {
		a.t.Fatal(err)
	}
	return s
}

// A guest who signs up keeps their id, name and card, and their token
// still works; they can sign in with the new email after.
func TestUpgradeKeepsTheGuest(t *testing.T) {
	a := newAccountServer(t)
	g := a.guest("ravi")
	code, self := a.call(http.MethodPost, "/auth/upgrade", g.Token, `{"email":" Ravi@Example.com ","password":"hunter22!"}`)
	if code != http.StatusOK || self["id"] != float64(g.User.ID) || self["kind"] != "member" || self["name"] != "ravi" || self["email"] != "ravi@example.com" {
		t.Fatalf("upgrade = %d %v", code, self)
	}
	ctx := context.Background()
	if u, err := a.svc.Resume(ctx, g.Token, home); err != nil || u.Kind != user.KindMember {
		t.Fatalf("the guest token after upgrade: %+v, %v", u, err)
	}
	if s, err := a.svc.Login(ctx, auth.Credentials{Email: "ravi@example.com", Password: "hunter22!", Origin: home, AcceptTerms: true}); err != nil || s.User.ID != g.User.ID {
		t.Fatalf("login after upgrade: %+v, %v", s.User, err)
	}
	if code, _ := a.call(http.MethodPost, "/auth/upgrade", g.Token, `{"email":"other@example.com","password":"hunter22!"}`); code != http.StatusConflict {
		t.Fatalf("upgrading a member = %d, want 409", code)
	}
}

func TestUpgradeRefusals(t *testing.T) {
	a := newAccountServer(t)
	a.member("asha", "asha@example.com")
	g := a.guest("kit")
	for _, tc := range []struct {
		body string
		code int
		msg  string
	}{
		{`{"email":"asha@example.com","password":"hunter22!"}`, http.StatusConflict, user.ErrEmailTaken.Msg},
		{`{"email":"not an email","password":"hunter22!"}`, http.StatusBadRequest, ""},
		{`{"email":"kit@example.com","password":"short"}`, http.StatusBadRequest, ""},
	} {
		code, out := a.call(http.MethodPost, "/auth/upgrade", g.Token, tc.body)
		if code != tc.code || (tc.msg != "" && out["error"] != tc.msg) {
			t.Errorf("%s: %d %v, want %d %q", tc.body, code, out, tc.code, tc.msg)
		}
	}
}

// A guest who took a member's name while that member was away cannot
// make it theirs for good.
func TestUpgradeRefusesAMembersName(t *testing.T) {
	a := newAccountServer(t)
	a.member("asha", "asha@example.com")
	g := a.guest("Asha")
	if code, out := a.call(http.MethodPost, "/auth/upgrade", g.Token, `{"email":"g@example.com","password":"hunter22!"}`); code != http.StatusConflict || out["error"] != user.ErrNameTaken.Msg {
		t.Fatalf("upgrade with a member's name = %d %v", code, out)
	}
}

// A new password needs the old one, ends every session, and hands back a
// fresh token.
func TestChangePassword(t *testing.T) {
	a := newAccountServer(t)
	m := a.member("asha", "asha@example.com")
	if code, out := a.call(http.MethodPost, "/me/password", m.Token, `{"old_password":"wrong-one","new_password":"newpass99"}`); code != http.StatusForbidden {
		t.Fatalf("wrong old password = %d %v, want 403", code, out)
	}
	if code, _ := a.call(http.MethodPost, "/me/password", m.Token, `{"old_password":"hunter22!","new_password":"short"}`); code != http.StatusBadRequest {
		t.Fatalf("a short new password = %d, want 400", code)
	}
	code, out := a.call(http.MethodPost, "/me/password", m.Token, `{"old_password":"hunter22!","new_password":"newpass99"}`)
	if code != http.StatusOK || out["token"] == "" || out["user"].(map[string]any)["id"] != float64(m.User.ID) {
		t.Fatalf("change = %d %v", code, out)
	}
	ctx := context.Background()
	if _, err := a.svc.Resume(ctx, m.Token, home); !errors.Is(err, auth.ErrSessionEnded) {
		t.Fatalf("old token after a password change: %v, want session ended", err)
	}
	if _, err := a.svc.Resume(ctx, out["token"].(string), home); err != nil {
		t.Fatalf("new token: %v", err)
	}
	if _, err := a.svc.Login(ctx, auth.Credentials{Email: "asha@example.com", Password: "newpass99", Origin: home, AcceptTerms: true}); err != nil {
		t.Fatalf("login with the new password: %v", err)
	}
	g := a.guest("kit")
	if code, _ := a.call(http.MethodPost, "/me/password", g.Token, `{"old_password":"x","new_password":"newpass99"}`); code != http.StatusForbidden {
		t.Fatalf("a guest changing a password = %d, want 403", code)
	}
}

// Deleting needs the account's own name typed (case does not matter), and
// ends the session.
func TestDeleteAccount(t *testing.T) {
	a := newAccountServer(t)
	g := a.guest("Ravi")
	if code, _ := a.call(http.MethodDelete, "/me", g.Token, `{"name":"rav"}`); code != http.StatusBadRequest || len(a.remover.removed) != 0 {
		t.Fatalf("a wrong name = %d, removed %v", code, a.remover.removed)
	}
	if code, _ := a.call(http.MethodDelete, "/me", g.Token, `{"name":"rAVI"}`); code != http.StatusNoContent {
		t.Fatalf("delete = %d", code)
	}
	if len(a.remover.removed) != 1 || a.remover.removed[0] != g.User.ID {
		t.Fatalf("removed %v", a.remover.removed)
	}
	if _, err := a.svc.Resume(context.Background(), g.Token, home); !errors.Is(err, auth.ErrSessionEnded) {
		t.Fatalf("token after delete: %v", err)
	}
	m := a.member("asha", "asha@example.com")
	if code, _ := a.call(http.MethodDelete, "/me", m.Token, `{"name":"asha"}`); code != http.StatusNoContent {
		t.Fatalf("a member deleting = %d", code)
	}
	if _, err := a.svc.Register(context.Background(), auth.Registration{Profile: profile("asha"), Email: "asha@example.com", Password: "hunter22!", Origin: home, Entry: agreed}); err != nil {
		t.Fatalf("the name and email must be free again: %v", err)
	}
}
