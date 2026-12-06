package auth

import (
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/httpx"
	"github.com/v3danth/free-chat/internal/user"
)

func Routes(mux *http.ServeMux, svc *Service, ipOf httpx.IPResolver) {
	origin := func(r *http.Request) Origin { return Origin{IP: ipOf(r)} }

	mux.HandleFunc("GET /auth/challenge", httpx.NoStore(func(w http.ResponseWriter, _ *http.Request) {
		c, err := svc.Challenge(time.Now())
		httpx.Reply(w, http.StatusOK, c, err)
	}))

	// Sign-in answers carry a token and the account's own details.
	mux.Handle("POST /auth/guest", httpx.NoStore(httpx.Endpoint(http.StatusCreated,
		func(r *http.Request, in guestRequest) (GuestSignup, error) {
			p, err := in.Parse()
			return GuestSignup{Profile: p, Origin: origin(r), Entry: in.entry()}, err
		},
		svc.CreateGuest, toSessionView)))

	mux.Handle("POST /auth/register", httpx.NoStore(httpx.Endpoint(http.StatusCreated,
		func(r *http.Request, in RegisterRequest) (Registration, error) {
			reg, err := in.Parse()
			reg.Origin, reg.Entry = origin(r), in.entry()
			return reg, err
		},
		svc.Register, user.ToSelf)))

	mux.Handle("POST /auth/login", httpx.NoStore(httpx.Endpoint(http.StatusOK,
		func(r *http.Request, in loginRequest) (Credentials, error) {
			c, err := in.parse()
			c.Origin, c.AcceptTerms = origin(r), in.AcceptTerms
			return c, err
		},
		svc.Login, toSessionView)))

	// Leave ends every session the account has, not only this tab's.
	mux.Handle("POST /auth/logout", svc.RequireBearer(ipOf, func(w http.ResponseWriter, r *http.Request, id Identity) {
		httpx.NoContent(w, svc.Logout(r.Context(), id.UserID))
	}))
}

// AuthedHandler is a handler that only runs for a resumed, live identity.
type AuthedHandler func(http.ResponseWriter, *http.Request, Identity)

func (s *Service) RequireBearer(ipOf httpx.IPResolver, next AuthedHandler) http.HandlerFunc {
	return s.RequireRole(ipOf, user.RoleUser, next)
}

// RequireRole is the one gate every signed-in endpoint passes, so it also
// keeps their answers out of caches.
func (s *Service) RequireRole(ipOf httpx.IPResolver, min user.Role, next AuthedHandler) http.HandlerFunc {
	return s.requireRole(ipOf, min, min.AtLeast(user.RoleModerator), next)
}

// RequireStaff lets staff in before their second step is on: only the
// routes that turn it on use it.
func (s *Service) RequireStaff(ipOf httpx.IPResolver, next AuthedHandler) http.HandlerFunc {
	return s.requireRole(ipOf, user.RoleModerator, false, next)
}

func (s *Service) requireRole(ipOf httpx.IPResolver, min user.Role, needsTwoStep bool, next AuthedHandler) http.HandlerFunc {
	return httpx.NoStore(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || token == "" {
			httpx.Error(w, ErrInvalidToken)
			return
		}
		u, err := s.Resume(r.Context(), token, Origin{IP: ipOf(r)})
		if err != nil {
			httpx.Error(w, err)
			return
		}
		if !u.Role.AtLeast(min) {
			httpx.Error(w, errForbidden)
			return
		}
		if needsTwoStep {
			ready, err := s.isStaffReady(r.Context(), u)
			if err == nil && !ready {
				err = ErrTwoStepNeeded
			}
			if err != nil {
				httpx.Error(w, err)
				return
			}
		}
		next(w, r, IdentityOf(u))
	})
}

var errForbidden = apperr.New(apperr.Forbidden, "you do not have permission to do that")

// --- inbound ---

// entryRequest is the part of the entry form that is not the profile.
type entryRequest struct {
	AcceptTerms bool   `json:"accept_terms"`
	Proof       Proof  `json:"proof"`
	Website     string `json:"website"` // the hidden honeypot field
}

func (e entryRequest) entry() Entry {
	return Entry{AcceptTerms: e.AcceptTerms, Proof: e.Proof, Honeypot: e.Website}
}

type guestRequest struct {
	user.ProfileInput
	entryRequest
}

// RegisterRequest is the body of a member sign-up, also used by the admin
// to create staff accounts (which ignore the entry fields).
type RegisterRequest struct {
	user.ProfileInput
	entryRequest
	Email    string `json:"email"`
	Password string `json:"password"`
}

var (
	errEmail    = apperr.New(apperr.Invalid, "a valid email is required")
	errPassword = apperr.New(apperr.Invalid, "password must be 8-72 bytes")
)

func (r RegisterRequest) Parse() (Registration, error) {
	profile, err := r.ProfileInput.Parse()
	if err != nil {
		return Registration{}, err
	}
	email, err := parseEmail(r.Email)
	if err != nil {
		return Registration{}, err
	}
	if err := checkPassword(r.Password); err != nil {
		return Registration{}, err
	}
	return Registration{Profile: profile, Email: email, Password: r.Password}, nil
}

// checkPassword is the one password rule, for sign-up, upgrade and change.
// bcrypt only uses the first 72 bytes and rejects longer input.
func checkPassword(password string) error {
	if len(password) < 8 || len(password) > 72 {
		return errPassword
	}
	if isCommonPassword(password) {
		return errCommonPassword
	}
	return nil
}

type loginRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	AcceptTerms bool   `json:"accept_terms"`
	Code        string `json:"code"`
}

func (r loginRequest) parse() (Credentials, error) {
	email := strings.ToLower(strings.TrimSpace(r.Email))
	if email == "" || r.Password == "" {
		return Credentials{}, ErrInvalidCredentials
	}
	return Credentials{Email: email, Password: r.Password, Code: r.Code}, nil
}

func parseEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email || len(email) > 255 {
		return "", errEmail
	}
	return email, nil
}

// --- outbound ---

type sessionView struct {
	Token string    `json:"token"`
	User  user.Self `json:"user"`
}

func toSessionView(s Session) sessionView {
	return sessionView{Token: s.Token, User: user.ToSelf(s.User)}
}
