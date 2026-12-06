package auth_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/filter"
	"github.com/v3danth/free-chat/internal/geo"
	"github.com/v3danth/free-chat/internal/httpx"
	"github.com/v3danth/free-chat/internal/pow"
	"github.com/v3danth/free-chat/internal/user"
	"github.com/v3danth/free-chat/internal/user/usertest"
)

const secret = "test-secret-test-secret-test-secret"

type fakeIPBans map[string]bool

func (f fakeIPBans) IsIPBanned(_ context.Context, h []byte) (bool, error) { return f[string(h)], nil }

type fakeGeo map[string]string

func (f fakeGeo) Country(ip string) string { return f[ip] }
func (fakeGeo) Place(string) geo.Place     { return geo.Place{} }

// fakePresence is the set of names connected right now, lower-cased.
type fakePresence map[string]bool

func (f fakePresence) IsNameOnline(name string) bool { return f[strings.ToLower(name)] }

func (fakePresence) OnlineUser(uint64) (user.User, bool) { return user.User{}, false }
func (fakePresence) SignOut(uint64)                      {}
func (fakePresence) UpdateUser(user.User)                {}

func newService() (*auth.Service, *usertest.Memory, fakeIPBans) {
	return newServiceWith(fakePresence{})
}

func newServiceWith(online fakePresence) (*auth.Service, *usertest.Memory, fakeIPBans) {
	repo := usertest.NewMemory()
	bans := fakeIPBans{}
	words := filter.NewLive(filter.New(1000, []filter.Rule{{Word: "scam", Action: filter.Block}}))
	return auth.NewService(repo, auth.NewTokens(secret), bans, online, fakeGeo{"203.0.113.9": "IN"}, words, auth.Guards{}, secret), repo, bans
}

var home = auth.Origin{IP: "203.0.113.9"}

func profile(name string) user.Profile {
	return user.Profile{Name: name, Gender: user.GenderOther, Age: 21}
}

func TestGuestJoinsWithCountryAndResumes(t *testing.T) {
	svc, _, _ := newService()
	ctx := context.Background()

	s, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("ravi"), Origin: home, Entry: agreed})
	if err != nil {
		t.Fatalf("CreateGuest: %v", err)
	}
	if s.User.Country != "IN" || s.User.Kind != user.KindGuest {
		t.Fatalf("unexpected user: %+v", s.User)
	}
	u, err := svc.Resume(ctx, s.Token, home)
	if err != nil || u.ID != s.User.ID {
		t.Fatalf("Resume: %+v, %v", u, err)
	}
}

func TestNameSomeoneOnlineUsesIsRefused(t *testing.T) {
	svc, _, _ := newServiceWith(fakePresence{"alice": true})
	ctx := context.Background()
	if _, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("Alice"), Origin: home, Entry: agreed}); !errors.Is(err, auth.ErrNameInUse) {
		t.Fatalf("guest: want ErrNameInUse, got %v", err)
	}
	reg := auth.Registration{Profile: profile("alice"), Email: "a@example.com", Password: "hunter22!", Origin: home, Entry: agreed}
	if _, err := svc.Register(ctx, reg); !errors.Is(err, auth.ErrNameInUse) {
		t.Fatalf("member: want ErrNameInUse, got %v", err)
	}
}

func TestClaimingALeftGuestNameEndsTheirSession(t *testing.T) {
	svc, _, _ := newService()
	ctx := context.Background()
	first, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("sam"), Origin: home, Entry: agreed})
	if err != nil {
		t.Fatalf("first guest: %v", err)
	}
	// sam left, so the name is free: whoever asks next gets it.
	second, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("SAM"), Origin: home, Entry: agreed})
	if err != nil {
		t.Fatalf("claim a left name: %v", err)
	}
	if _, err := svc.Resume(ctx, first.Token, home); !errors.Is(err, auth.ErrNameClaimed) {
		t.Fatalf("old owner: want ErrNameClaimed, got %v", err)
	}
	if _, err := svc.Resume(ctx, second.Token, home); err != nil {
		t.Fatalf("new owner keeps the session: %v", err)
	}
}

func TestRegisteringAGuestNameEndsTheGuestSession(t *testing.T) {
	svc, _, _ := newService()
	ctx := context.Background()
	guest, _ := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("kim"), Origin: home, Entry: agreed})
	reg := auth.Registration{Profile: profile("kim"), Email: "k@example.com", Password: "hunter22!", Origin: home, Entry: agreed}
	if _, err := svc.Register(ctx, reg); err != nil {
		t.Fatalf("Register: %v", err)
	}
	// A member, not a newer guest, holds the name: the guest just rejoins.
	if _, err := svc.Resume(ctx, guest.Token, home); !errors.Is(err, auth.ErrSessionEnded) {
		t.Fatalf("guest after member claim: want ErrSessionEnded, got %v", err)
	}
}

func TestBannedProfileWordsRejected(t *testing.T) {
	svc, _, _ := newService()
	p := profile("ravi")
	p.About = "total scam"
	if _, err := svc.CreateGuest(context.Background(), auth.GuestSignup{Profile: p, Origin: home, Entry: agreed}); err == nil {
		t.Fatal("blocked word in about must be rejected")
	}
}

func TestRegisterAndLogin(t *testing.T) {
	svc, _, _ := newService()
	ctx := context.Background()
	reg := auth.Registration{Profile: profile("alice"), Email: "a@example.com", Password: "hunter22!", Origin: home, Entry: agreed}

	if _, err := svc.Register(ctx, reg); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if _, err := svc.Register(ctx, auth.Registration{Profile: profile("ALICE"), Email: "b@example.com", Password: "hunter22!", Origin: home, Entry: agreed}); !errors.Is(err, user.ErrNameTaken) {
		t.Fatalf("member names are unique: %v", err)
	}
	if _, err := svc.Login(ctx, auth.Credentials{Email: reg.Email, Password: reg.Password, Origin: home, AcceptTerms: true}); err != nil {
		t.Fatalf("Login: %v", err)
	}
	for _, c := range []auth.Credentials{
		{Email: reg.Email, Password: "wrong-pass", Origin: home, AcceptTerms: true},
		{Email: "nobody@example.com", Password: reg.Password, Origin: home, AcceptTerms: true},
	} {
		if _, err := svc.Login(ctx, c); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("Login(%s): want ErrInvalidCredentials, got %v", c.Email, err)
		}
	}
}

func TestResumeRejectsEndedSessions(t *testing.T) {
	svc, repo, bans := newService()
	ctx := context.Background()
	s, _ := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("ghost"), Origin: home, Entry: agreed})

	// A ban revokes the token (version bump) and blocks the account.
	until := time.Now().Add(time.Hour)
	if err := repo.SetBan(ctx, s.User.ID, &until); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Resume(ctx, s.Token, home); !errors.Is(err, auth.ErrSessionEnded) {
		t.Fatalf("revoked token: want ErrSessionEnded, got %v", err)
	}

	// A banned network cannot resume or join, even with a fresh profile.
	s2, _ := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("other"), Origin: home, Entry: agreed})
	bans[string(svc.HashIP(home.IP))] = true
	if _, err := svc.Resume(ctx, s2.Token, home); !errors.Is(err, auth.ErrBanned) {
		t.Fatalf("banned IP resume: %v", err)
	}
	if _, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("new"), Origin: home, Entry: agreed}); !errors.Is(err, auth.ErrBanned) {
		t.Fatalf("banned IP join: %v", err)
	}

	repo.Delete(s2.User.ID)
	if _, err := svc.Resume(ctx, s2.Token, auth.Origin{IP: "198.51.100.1"}); !errors.Is(err, auth.ErrSessionEnded) {
		t.Fatalf("deleted account: %v", err)
	}
	if _, err := svc.Resume(ctx, "not-a-jwt", home); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("garbage token: %v", err)
	}
}

func TestEnsureAdminIsIdempotent(t *testing.T) {
	svc, repo, _ := newService()
	ctx := context.Background()
	for range 2 {
		if err := svc.EnsureAdmin(ctx, "me@example.com", "long-password", "admin"); err != nil {
			t.Fatalf("EnsureAdmin: %v", err)
		}
	}
	u, err := repo.GetByEmail(ctx, "me@example.com")
	if err != nil || u.Role != user.RoleAdmin || u.Kind != user.KindMember {
		t.Fatalf("admin = %+v, %v", u, err)
	}
}

// agreed is an entry form with the terms box ticked; these tests run
// without a proof of work (Guards{} has none).
var agreed = auth.Entry{AcceptTerms: true}

func TestGuestEndpointContract(t *testing.T) {
	svc, _, _ := newService()
	mux := http.NewServeMux()
	auth.Routes(mux, svc, httpx.NewIPResolver(false, nil))

	post := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/auth/guest", strings.NewReader(body))
		req.RemoteAddr = "203.0.113.9:5555"
		mux.ServeHTTP(rec, req)
		return rec
	}

	rec := post(`{"name":"rahul.k","gender":"male","age":30,"intent":"night_owl","location":"Delhi","accept_terms":true}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var got struct {
		Token string         `json:"token"`
		User  map[string]any `json:"user"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Token == "" || got.User["name"] != "rahul.k" || got.User["country"] != "IN" || got.User["location"] != "Delhi" {
		t.Fatalf("unexpected session view: %s", rec.Body)
	}
	for _, leaked := range []string{"password_hash", "ip_hash", "token_version"} {
		if _, ok := got.User[leaked]; ok {
			t.Fatalf("%s must never be serialized", leaked)
		}
	}

	for _, bad := range []string{`{`, `{"name":"x","gender":"male","age":30}`, `{"name":"bob","gender":"male","age":16}`} {
		if rec := post(bad); rec.Code != http.StatusBadRequest {
			t.Errorf("body %s: status = %d, want 400", bad, rec.Code)
		}
	}
}

func TestCreateStaff(t *testing.T) {
	svc, repo, _ := newService()
	ctx := context.Background()
	reg := auth.Registration{Profile: profile("mod_alex"), Email: "alex@example.com", Password: "a-good-password", Entry: agreed}

	if _, err := svc.CreateStaff(ctx, reg, user.RoleUser); err == nil {
		t.Fatal("a plain user role must be refused")
	}
	u, err := svc.CreateStaff(ctx, reg, user.RoleModerator)
	if err != nil || u.Role != user.RoleModerator || u.Kind != user.KindMember {
		t.Fatalf("CreateStaff: %+v, %v", u, err)
	}
	if _, err := svc.Login(ctx, auth.Credentials{Email: "alex@example.com", Password: "a-good-password", Origin: home, AcceptTerms: true}); err != nil {
		t.Fatalf("staff cannot log in: %v", err)
	}
	staff, _ := repo.ListStaff(ctx)
	if len(staff) != 1 || staff[0].ID != u.ID {
		t.Fatalf("ListStaff: %+v", staff)
	}
}

func TestLoginAttemptsAreLimited(t *testing.T) {
	svc, _, _ := newService()
	ctx := context.Background()
	if _, err := svc.Register(ctx, auth.Registration{Profile: profile("member1"), Email: "m@example.com", Password: "right-password", Origin: home, Entry: agreed}); err != nil {
		t.Fatal(err)
	}
	wrong := auth.Credentials{Email: "m@example.com", Password: "wrong-password", Origin: home, AcceptTerms: true}
	for i := range 8 {
		if _, err := svc.Login(ctx, wrong); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("attempt %d: %v", i+1, err)
		}
	}
	right := wrong
	right.Password = "right-password"
	if _, err := svc.Login(ctx, right); !errors.Is(err, auth.ErrTooManyLogins) {
		t.Fatalf("ninth attempt on one email must be refused, even with the right password: %v", err)
	}
	// Another email from the same IP still works (the IP limit is higher).
	if _, err := svc.Register(ctx, auth.Registration{Profile: profile("member2"), Email: "n@example.com", Password: "right-password", Origin: home, Entry: agreed}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Login(ctx, auth.Credentials{Email: "n@example.com", Password: "right-password", Origin: home, AcceptTerms: true}); err != nil {
		t.Fatalf("other email: %v", err)
	}
}

type fakeAnonymizers map[string]bool

func (f fakeAnonymizers) IsAnonymous(ip string) bool { return f[ip] }

// guardedService has a real proof of work (8 bits, fast to solve) and
// treats 198.51.100.7 as a VPN.
func guardedService() (*auth.Service, *usertest.Memory) {
	repo := usertest.NewMemory()
	words := filter.NewLive(filter.New(1000, nil))
	guards := auth.Guards{Anonymizers: fakeAnonymizers{"198.51.100.7": true}, Proofs: pow.NewIssuer([]byte("k"), 8, time.Minute)}
	return auth.NewService(repo, auth.NewTokens(secret), fakeIPBans{}, fakePresence{}, fakeGeo{}, words, guards, secret), repo
}

func solved(t *testing.T, svc *auth.Service) auth.Proof {
	t.Helper()
	c, err := svc.Challenge(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; ; n++ {
		if s := strconv.Itoa(n); pow.Solves(c.Token, s, c.Difficulty) {
			return auth.Proof{Challenge: c.Token, Nonce: s}
		}
	}
}

func TestEntryChecks(t *testing.T) {
	svc, repo := guardedService()
	ctx := context.Background()
	tests := []struct {
		name   string
		entry  func() auth.Entry
		origin auth.Origin
		want   error
	}{
		{"terms not ticked", func() auth.Entry { return auth.Entry{Proof: solved(t, svc)} }, home, auth.ErrTerms},
		{"no proof", func() auth.Entry { return auth.Entry{AcceptTerms: true} }, home, pow.ErrMissing},
		{"honeypot filled", func() auth.Entry { return auth.Entry{AcceptTerms: true, Proof: solved(t, svc), Honeypot: "x"} }, home, pow.ErrInvalid},
		{"VPN", func() auth.Entry { return auth.Entry{AcceptTerms: true, Proof: solved(t, svc)} }, auth.Origin{IP: "198.51.100.7"}, auth.ErrAnonymous},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("g" + strconv.Itoa(i)), Origin: tt.origin, Entry: tt.entry()})
			if !errors.Is(err, tt.want) {
				t.Fatalf("CreateGuest = %v, want %v", err, tt.want)
			}
		})
	}

	proof := solved(t, svc)
	s, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("ok"), Origin: home, Entry: auth.Entry{AcceptTerms: true, Proof: proof}})
	if err != nil {
		t.Fatalf("good entry: %v", err)
	}
	if u, _ := repo.GetByID(ctx, s.User.ID); u.TermsVersion != user.TermsVersion {
		t.Errorf("terms version = %q, want %q", u.TermsVersion, user.TermsVersion)
	}
	if _, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("again"), Origin: home, Entry: auth.Entry{AcceptTerms: true, Proof: proof}}); !errors.Is(err, pow.ErrInvalid) {
		t.Errorf("reused proof: %v, want ErrInvalid", err)
	}
	// A session that moves onto a VPN is refused on its next request.
	if _, err := svc.Resume(ctx, s.Token, auth.Origin{IP: "198.51.100.7"}); !errors.Is(err, auth.ErrAnonymous) {
		t.Errorf("Resume from VPN: %v, want ErrAnonymous", err)
	}
}

// BenchmarkResume is the whole check a signed-in request pays: the token,
// the account, the IP hash and the bans.
func BenchmarkResume(b *testing.B) {
	svc, _, _ := newService()
	ctx := context.Background()
	s, err := svc.CreateGuest(ctx, auth.GuestSignup{Profile: profile("bench"), Origin: home, Entry: auth.Entry{AcceptTerms: true}})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := svc.Resume(ctx, s.Token, home); err != nil {
			b.Fatal(err)
		}
	}
}
