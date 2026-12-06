package twostep

import (
	"context"
	"net/http"

	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/httpx"
)

// SignOut ends every session a user holds (auth.Service.Logout).
type SignOut func(ctx context.Context, userID uint64) error

// Status is whether the caller's second step is on.
type Status struct {
	On bool `json:"on"`
}

// Routes:
//
//	GET  /staff/two-step        staff; {on}
//	POST /staff/two-step/start  staff; a new secret and its setup link
//	POST /staff/two-step/on     staff; {code} turns it on and signs out
//	                            every session, so the next sign-in uses it
//
// These use auth.RequireStaff, the one gate that lets staff in before
// their second step is on.
func Routes(mux *http.ServeMux, svc *Service, authSvc *auth.Service, ipOf httpx.IPResolver, signOut SignOut) {
	staff := func(fn auth.AuthedHandler) http.Handler { return authSvc.RequireStaff(ipOf, fn) }

	mux.Handle("GET /staff/two-step", staff(func(w http.ResponseWriter, r *http.Request, id auth.Identity) {
		on, err := svc.IsOn(r.Context(), id.UserID)
		httpx.Reply(w, http.StatusOK, Status{On: on}, err)
	}))

	mux.Handle("POST /staff/two-step/start", staff(func(w http.ResponseWriter, r *http.Request, id auth.Identity) {
		setup, err := svc.Start(r.Context(), id.UserID, accountName(id))
		httpx.Reply(w, http.StatusOK, setup, err)
	}))

	mux.Handle("POST /staff/two-step/on", staff(func(w http.ResponseWriter, r *http.Request, id auth.Identity) {
		req, err := httpx.DecodeJSON[struct {
			Code string `json:"code"`
		}](w, r)
		if err == nil {
			err = svc.TurnOn(r.Context(), id.UserID, req.Code)
		}
		if err == nil {
			err = signOut(r.Context(), id.UserID)
		}
		httpx.NoContent(w, err)
	}))
}

// accountName is the label under the code in the app: the email, which
// staff sign in with, or the name if there is none.
func accountName(id auth.Identity) string {
	if id.User.Email != nil {
		return *id.User.Email
	}
	return id.Name
}
