package auth

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/httpx"
	"github.com/v3danth/free-chat/internal/switches"
	"github.com/v3danth/free-chat/internal/user"
)

// Self-service account changes: a guest becoming a member without losing
// their card or chats, a member changing their password, and anyone
// deleting their account.

var (
	errAlreadyMember = apperr.New(apperr.Conflict, "you already have an account")
	errGuestPassword = apperr.New(apperr.Forbidden, "only members have a password")
	errOldPassword   = apperr.New(apperr.Forbidden, "your current password is not right")
	errConfirmName   = apperr.New(apperr.Invalid, "type your name exactly to delete your account")
)

// AccountRemover deletes an account and everything that hangs off it
// (janitor.Accounts): the row, its images on disk, its room lines.
type AccountRemover interface {
	Remove(ctx context.Context, userID uint64) error
}

// AccountRoutes are the signed-in account calls. They sit beside Routes
// because deleting needs the remover, which the sign-in calls do not.
func AccountRoutes(mux *http.ServeMux, svc *Service, accounts AccountRemover, ipOf httpx.IPResolver) {
	mux.Handle("POST /auth/upgrade", svc.RequireBearer(ipOf, func(w http.ResponseWriter, r *http.Request, id Identity) {
		in, err := decodeParsed(w, r, upgradeRequest.parse)
		if err != nil {
			httpx.Error(w, err)
			return
		}
		u, err := svc.Upgrade(r.Context(), id, in, Origin{IP: ipOf(r)})
		if err != nil {
			httpx.Error(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, user.ToSelf(u))
	}))

	mux.Handle("POST /me/password", svc.RequireBearer(ipOf, func(w http.ResponseWriter, r *http.Request, id Identity) {
		in, err := decodeParsed(w, r, passwordRequest.parse)
		if err != nil {
			httpx.Error(w, err)
			return
		}
		s, err := svc.ChangePassword(r.Context(), id, in)
		if err != nil {
			httpx.Error(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, toSessionView(s))
	}))

	mux.Handle("DELETE /me", svc.RequireBearer(ipOf, func(w http.ResponseWriter, r *http.Request, id Identity) {
		in, err := httpx.DecodeJSON[deleteRequest](w, r)
		if err != nil {
			httpx.Error(w, err)
			return
		}
		httpx.NoContent(w, svc.DeleteAccount(r.Context(), id, in.Name, accounts))
	}))
}

// decodeParsed reads a JSON body and validates it at the boundary.
func decodeParsed[Req, In any](w http.ResponseWriter, r *http.Request, parse func(Req) (In, error)) (In, error) {
	req, err := httpx.DecodeJSON[Req](w, r)
	if err != nil {
		var zero In
		return zero, err
	}
	return parse(req)
}

// --- inbound ---

type upgradeRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// Upgrade is a validated guest-to-member request.
type Upgrade struct {
	Email    string
	Password string
}

func (r upgradeRequest) parse() (Upgrade, error) {
	email, err := parseEmail(r.Email)
	if err != nil {
		return Upgrade{}, err
	}
	if err := checkPassword(r.Password); err != nil {
		return Upgrade{}, err
	}
	return Upgrade{Email: email, Password: r.Password}, nil
}

type passwordRequest struct {
	Old string `json:"old_password"`
	New string `json:"new_password"`
}

// PasswordChange is a validated password change. Old is only compared,
// so it is not held to the length rule: a wrong one gets the wrong-password
// answer, not a format error.
type PasswordChange struct {
	Old string
	New string
}

func (r passwordRequest) parse() (PasswordChange, error) {
	if err := checkPassword(r.New); err != nil {
		return PasswordChange{}, err
	}
	return PasswordChange(r), nil
}

type deleteRequest struct {
	Name string `json:"name"`
}

// --- service ---

// Upgrade turns the signed-in guest into a member, keeping the same id, so
// their name, card, open chats and karma carry over. The token stays valid:
// it names the account and its version, not the kind. Upgrades share the
// sign-up limit, since a taken email is reported here as at register.
func (s *Service) Upgrade(ctx context.Context, id Identity, in Upgrade, origin Origin) (user.User, error) {
	if id.Kind != user.KindGuest {
		return user.User{}, errAlreadyMember
	}
	if err := s.guards.Switches.Check(switches.Signups); err != nil {
		return user.User{}, err
	}
	if err := s.checkEmailProvider(in.Email); err != nil {
		return user.User{}, err
	}
	if err := s.allowNewMember(s.HashIP(origin.IP)); err != nil {
		return user.User{}, err
	}
	hash, err := hashPassword(in.Password)
	if err != nil {
		return user.User{}, err
	}
	if err := s.users.UpgradeGuest(ctx, id.UserID, in.Email, hash); err != nil {
		return user.User{}, err
	}
	u, err := s.users.GetByID(ctx, id.UserID)
	if err != nil {
		return user.User{}, fmt.Errorf("read upgraded user %d: %w", id.UserID, err)
	}
	// The live copy must say member too: Resume answers from it, and
	// everyone online sees the card's member flag.
	s.presence.UpdateUser(u)
	slog.Info("guest became member", "user", u.ID)
	return u, nil
}

// ChangePassword checks the current password, stores the new one and ends
// every session, so whoever knew the old password is out. The caller gets
// a fresh token and reconnects with it; attempts count against the same
// per-network and per-email limits as sign-in, so a stolen token cannot
// be used to guess the password.
func (s *Service) ChangePassword(ctx context.Context, id Identity, in PasswordChange) (Session, error) {
	if id.Kind != user.KindMember {
		return Session{}, errGuestPassword
	}
	u, err := s.users.GetByID(ctx, id.UserID)
	if err != nil {
		return Session{}, fmt.Errorf("read user %d: %w", id.UserID, err)
	}
	if !s.allowPasswordTry(u) {
		return Session{}, ErrTooManyLogins
	}
	if u.PasswordHash == nil || bcrypt.CompareHashAndPassword([]byte(*u.PasswordHash), []byte(in.Old)) != nil {
		return Session{}, errOldPassword
	}
	hash, err := hashPassword(in.New)
	if err != nil {
		return Session{}, err
	}
	if err := s.users.SetPassword(ctx, u.ID, hash); err != nil {
		return Session{}, fmt.Errorf("set password of user %d: %w", u.ID, err)
	}
	s.presence.SignOut(u.ID)
	if u, err = s.users.GetByID(ctx, u.ID); err != nil {
		return Session{}, fmt.Errorf("read user %d: %w", id.UserID, err)
	}
	slog.Info("password changed", "user", u.ID)
	return s.session(u)
}

// allowPasswordTry counts one password check against u's email limit. The
// network limit is left to sign-in: the caller is already signed in.
func (s *Service) allowPasswordTry(u user.User) bool {
	if u.Email == nil {
		return false
	}
	return s.loginsByEmail.Allow(bucket(s.HashIP("email:" + *u.Email)))
}

// DeleteAccount removes the signed-in account for good once the person
// types their own name, so a tap by mistake or a borrowed phone cannot do
// it. The live session ends first, so nothing new is written for an
// account being removed; the name is free again once the row is gone.
func (s *Service) DeleteAccount(ctx context.Context, id Identity, typedName string, accounts AccountRemover) error {
	if !strings.EqualFold(strings.TrimSpace(typedName), id.Name) {
		return errConfirmName
	}
	s.presence.SignOut(id.UserID)
	if err := accounts.Remove(ctx, id.UserID); err != nil {
		return fmt.Errorf("remove account %d: %w", id.UserID, err)
	}
	slog.Info("account deleted", "user", id.UserID)
	return nil
}

// hashPassword is the one place passwords are hashed, so sign-up, upgrade
// and password changes always use the same cost.
func hashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(hash), nil
}
