package auth_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/filter"
	"github.com/v3danth/free-chat/internal/httpx"
	"github.com/v3danth/free-chat/internal/user/usertest"
)

// Rules the owner caught by hand on 2026-12-06, kept as tests: names have
// no spaces and only A-Z a-z 0-9 . _ -, and new accounts use a mainstream
// email provider (docs/signup-defenses.md).

// newRulesServer serves sign-up with the email provider rule on, over
// users, so a test can also look at accounts made before the rule.
func newRulesServer(users *usertest.Memory) (*auth.Service, *http.ServeMux) {
	words := filter.NewLive(filter.New(1000, nil))
	guards := auth.Guards{EmailDomains: auth.NewEmailDomains(nil)}
	svc := auth.NewService(users, auth.NewTokens(secret), fakeIPBans{}, fakePresence{}, fakeGeo{}, words, guards, secret)
	mux := http.NewServeMux()
	auth.Routes(mux, svc, httpx.NewIPResolver(false, nil))
	auth.AccountRoutes(mux, svc, &fakeRemover{users: users}, httpx.NewIPResolver(false, nil))
	return svc, mux
}

func post(mux *http.ServeMux, path, token, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.RemoteAddr = "203.0.113.9:5555"
	mux.ServeHTTP(rec, req)
	return rec
}

func TestSignupRefusesNamesWithSpacesOrOtherSigns(t *testing.T) {
	_, mux := newRulesServer(usertest.NewMemory())
	for _, name := range []string{"Ravi K", "ravi@home", "राहुल", "a", strings.Repeat("x", 33)} {
		for _, path := range []string{"/auth/guest", "/auth/register"} {
			body := `{"name":"` + name + `","gender":"male","age":30,"accept_terms":true,"email":"r@gmail.com","password":"hunter22!"}`
			if rec := post(mux, path, "", body); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "no spaces") {
				t.Errorf("%s with name %q = %d %s, want 400 about the name", path, name, rec.Code, rec.Body)
			}
		}
	}
	if rec := post(mux, "/auth/guest", "", `{"name":"ravi.k-99_x","gender":"male","age":30,"accept_terms":true}`); rec.Code != http.StatusCreated {
		t.Errorf("a name with . _ - = %d %s, want 201", rec.Code, rec.Body)
	}
}

func TestNewAccountsNeedAMainstreamEmail(t *testing.T) {
	svc, mux := newRulesServer(usertest.NewMemory())
	register := func(name, email string) *httptest.ResponseRecorder {
		return post(mux, "/auth/register", "", `{"name":"`+name+`","gender":"female","age":25,"accept_terms":true,"email":"`+email+`","password":"hunter22!"}`)
	}
	for _, email := range []string{"asha@mycompany.com", "asha@proton.me", "asha@gmail.com.evil.io"} {
		if rec := register("asha", email); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Gmail") {
			t.Errorf("register with %s = %d %s, want 400 naming the providers", email, rec.Code, rec.Body)
		}
	}
	if rec := register("asha", "Asha@Gmail.com"); rec.Code != http.StatusCreated {
		t.Fatalf("register with gmail = %d %s, want 201", rec.Code, rec.Body)
	}

	t.Run("save my card has the same rule", func(t *testing.T) {
		g, err := svc.CreateGuest(context.Background(), auth.GuestSignup{Profile: profile("bina"), Origin: home, Entry: agreed})
		if err != nil {
			t.Fatal(err)
		}
		if rec := post(mux, "/auth/upgrade", g.Token, `{"email":"bina@mycompany.com","password":"hunter22!"}`); rec.Code != http.StatusBadRequest {
			t.Errorf("upgrade with a private domain = %d %s, want 400", rec.Code, rec.Body)
		}
		if rec := post(mux, "/auth/upgrade", g.Token, `{"email":"bina@outlook.com","password":"hunter22!"}`); rec.Code != http.StatusOK {
			t.Errorf("upgrade with outlook = %d %s, want 200", rec.Code, rec.Body)
		}
	})
}

func TestAccountsFromBeforeTheEmailRuleStillSignIn(t *testing.T) {
	users := usertest.NewMemory()
	// Made by a server without the rule, over the same users.
	words := filter.NewLive(filter.New(1000, nil))
	before := auth.NewService(users, auth.NewTokens(secret), fakeIPBans{}, fakePresence{}, fakeGeo{}, words, auth.Guards{}, secret)
	ctx := context.Background()
	if _, err := before.Register(ctx, auth.Registration{Profile: profile("chen"), Email: "chen@mycompany.com", Password: "hunter22!", Origin: home, Entry: agreed}); err != nil {
		t.Fatal(err)
	}
	after, _ := newRulesServer(users)
	if _, err := after.Login(ctx, auth.Credentials{Email: "chen@mycompany.com", Password: "hunter22!", Origin: home, AcceptTerms: true}); err != nil {
		t.Fatalf("sign-in of an older private-domain account: %v", err)
	}
	if _, err := after.Register(ctx, auth.Registration{Profile: profile("dev"), Email: "dev@mycompany.com", Password: "hunter22!", Origin: home, Entry: agreed}); !errors.Is(err, auth.ErrEmailProvider) {
		t.Fatalf("new private-domain account: %v, want ErrEmailProvider", err)
	}
}
