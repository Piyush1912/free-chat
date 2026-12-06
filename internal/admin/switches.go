package admin

import (
	"context"
	"net/http"

	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/httpx"
	"github.com/v3danth/free-chat/internal/moderation"
	"github.com/v3danth/free-chat/internal/switches"
)

// SwitchBoard pauses ways in during an attack (internal/switches).
type SwitchBoard interface {
	States(ctx context.Context) ([]switches.State, error)
	Set(ctx context.Context, n switches.Name, off bool, actorID uint64) error
}

// TwoStepReset clears a staff member's second step, for a lost phone.
type TwoStepReset interface {
	Reset(ctx context.Context, userID uint64) error
}

// Switches lists every switch.
func (s *Service) Switches(ctx context.Context) ([]switches.State, error) {
	return s.Board.States(ctx)
}

// SetSwitch turns n off or on and writes it to the audit log, so the team
// can see who paused sign-ups and when.
func (s *Service) SetSwitch(ctx context.Context, actor auth.Identity, n switches.Name, off bool) error {
	if err := s.Board.Set(ctx, n, off, actor.UserID); err != nil {
		return err
	}
	detail := string(n) + " on"
	if off {
		detail = string(n) + " off"
	}
	return s.audit.Log(ctx, moderation.Action{ActorID: actor.UserID, Action: moderation.ActSetSwitch, Detail: detail})
}

// ResetTwoStep removes userID's second step and ends their sessions; they
// set it up again at their next sign-in.
func (s *Service) ResetTwoStep(ctx context.Context, actor auth.Identity, userID uint64) error {
	if err := s.TwoStep.Reset(ctx, userID); err != nil {
		return err
	}
	if err := s.SignOut(ctx, userID); err != nil {
		return err
	}
	return s.audit.Log(ctx, moderation.Action{ActorID: actor.UserID, Action: moderation.ActResetTwoStep, TargetUserID: userID})
}

// switchRoutes:
//
//	GET  /admin/switches                   moderators and admins
//	PUT  /admin/switches/{name}            moderators and admins; {off}
//	POST /admin/users/{id}/two-step/reset  admin only
//
// Moderators may flip switches: a spam wave at night must not wait for
// the admin to wake up.
func switchRoutes(mux *http.ServeMux, svc *Service, mod, admin func(auth.AuthedHandler) http.Handler) {
	mux.Handle("GET /admin/switches", mod(func(w http.ResponseWriter, r *http.Request, _ auth.Identity) {
		list, err := svc.Switches(r.Context())
		httpx.ReplyList(w, list, err)
	}))

	mux.Handle("PUT /admin/switches/{name}", mod(func(w http.ResponseWriter, r *http.Request, actor auth.Identity) {
		n, err := switches.Parse(r.PathValue("name"))
		if err != nil {
			httpx.Error(w, err)
			return
		}
		req, err := httpx.DecodeJSON[struct {
			Off bool `json:"off"`
		}](w, r)
		if err == nil {
			err = svc.SetSwitch(r.Context(), actor, n, req.Off)
		}
		httpx.NoContent(w, err)
	}))

	mux.Handle("POST /admin/users/{id}/two-step/reset", admin(func(w http.ResponseWriter, r *http.Request, actor auth.Identity) {
		id, err := httpx.PathID(r)
		if err == nil {
			err = svc.ResetTwoStep(r.Context(), actor, id)
		}
		httpx.NoContent(w, err)
	}))
}
