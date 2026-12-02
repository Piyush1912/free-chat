package admin

import (
	"net/http"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/httpx"
	"github.com/v3danth/free-chat/internal/rooms"
	"github.com/v3danth/free-chat/internal/user"
)

// Routes:
//
//	GET  /admin/overview  moderators and admins
//	GET  /admin/mutes     moderators and admins; who is muted, and until when
//	GET  /admin/staff     admin only
//	POST /admin/staff     admin only; creates a moderator or admin account
//	/admin/rooms          admin only; see roomRoutes
func Routes(mux *http.ServeMux, svc *Service, authSvc *auth.Service, ipOf httpx.IPResolver) {
	mod := func(fn auth.AuthedHandler) http.Handler { return authSvc.RequireRole(ipOf, user.RoleModerator, fn) }
	admin := func(fn auth.AuthedHandler) http.Handler { return authSvc.RequireRole(ipOf, user.RoleAdmin, fn) }

	mux.Handle("GET /admin/overview", mod(func(w http.ResponseWriter, r *http.Request, _ auth.Identity) {
		o, err := svc.Overview(r.Context())
		if err != nil {
			httpx.Error(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, o)
	}))

	mux.Handle("GET /admin/mutes", mod(func(w http.ResponseWriter, r *http.Request, _ auth.Identity) {
		mutes, err := svc.Mutes(r.Context())
		if err != nil {
			httpx.Error(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, mutes)
	}))

	mux.Handle("GET /admin/staff", admin(func(w http.ResponseWriter, r *http.Request, _ auth.Identity) {
		staff, err := svc.Staff(r.Context())
		if err != nil {
			httpx.Error(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, staff)
	}))

	mux.Handle("POST /admin/staff", admin(func(w http.ResponseWriter, r *http.Request, actor auth.Identity) {
		in, err := parseNewStaff(w, r)
		if err != nil {
			httpx.Error(w, err)
			return
		}
		m, err := svc.CreateStaff(r.Context(), actor, in)
		if err != nil {
			httpx.Error(w, err)
			return
		}
		httpx.JSON(w, http.StatusCreated, m)
	}))

	roomRoutes(mux, svc, admin)
}

var errRole = apperr.New(apperr.Invalid, "role must be moderator or admin")

type newStaffRequest struct {
	auth.RegisterRequest
	Role string `json:"role"`
}

func parseNewStaff(w http.ResponseWriter, r *http.Request) (NewStaff, error) {
	req, err := httpx.DecodeJSON[newStaffRequest](w, r)
	if err != nil {
		return NewStaff{}, err
	}
	role, ok := user.ParseRole(req.Role)
	if !ok {
		return NewStaff{}, errRole
	}
	reg, err := req.Parse()
	return NewStaff{Registration: reg, Role: role}, err
}

// roomRoutes:
//
//	GET    /admin/rooms       admin only; open rooms and who is in each
//	POST   /admin/rooms       admin only; {name} opens a room
//	PATCH  /admin/rooms/{id}  admin only; {name} renames it
//	DELETE /admin/rooms/{id}  admin only; closes it (not the main room)
func roomRoutes(mux *http.ServeMux, svc *Service, admin func(auth.AuthedHandler) http.Handler) {
	mux.Handle("GET /admin/rooms", admin(func(w http.ResponseWriter, r *http.Request, _ auth.Identity) {
		list, err := svc.Rooms(r.Context())
		if err != nil {
			httpx.Error(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, list)
	}))

	mux.Handle("POST /admin/rooms", admin(func(w http.ResponseWriter, r *http.Request, actor auth.Identity) {
		name, err := roomName(w, r)
		if err != nil {
			httpx.Error(w, err)
			return
		}
		room, err := svc.OpenRoom(r.Context(), actor, name)
		if err != nil {
			httpx.Error(w, err)
			return
		}
		httpx.JSON(w, http.StatusCreated, room)
	}))

	mux.Handle("PATCH /admin/rooms/{id}", admin(func(w http.ResponseWriter, r *http.Request, actor auth.Identity) {
		id, err := httpx.PathID(r)
		if err != nil {
			httpx.Error(w, err)
			return
		}
		name, err := roomName(w, r)
		if err != nil {
			httpx.Error(w, err)
			return
		}
		room, err := svc.RenameRoom(r.Context(), actor, id, name)
		if err != nil {
			httpx.Error(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, room)
	}))

	mux.Handle("DELETE /admin/rooms/{id}", admin(func(w http.ResponseWriter, r *http.Request, actor auth.Identity) {
		id, err := httpx.PathID(r)
		if err != nil {
			httpx.Error(w, err)
			return
		}
		if err := svc.CloseRoom(r.Context(), actor, id); err != nil {
			httpx.Error(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}

// roomName reads {name} and checks it.
func roomName(w http.ResponseWriter, r *http.Request) (string, error) {
	req, err := httpx.DecodeJSON[struct {
		Name string `json:"name"`
	}](w, r)
	if err != nil {
		return "", err
	}
	return rooms.ParseName(req.Name)
}
