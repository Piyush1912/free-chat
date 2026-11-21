package moderation

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/v3danth/free-chat/internal/user"
)

// A ban body that leaves the length out used to read as minutes 0, which
// meant forever. The length must now be spelled out.
func TestBanNeedsAnExplicitLength(t *testing.T) {
	tests := []struct {
		body string
		want int
	}{
		{`null`, http.StatusBadRequest},
		{`{}`, http.StatusBadRequest},
		{`{"minutes": 0}`, http.StatusBadRequest},
		{`{"minutes": 60, "permanent": true}`, http.StatusBadRequest},
		{`{"minutes": -5}`, http.StatusBadRequest},
		{`{"minutes": 60}`, http.StatusNoContent},
		{`{"permanent": true}`, http.StatusNoContent},
	}
	for _, tt := range tests {
		f := newFixture(t)
		mod := f.person(t, "mod", user.KindMember, user.RoleModerator)
		target := f.person(t, "guest", user.KindGuest, user.RoleUser)
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tt.body))
		r.SetPathValue("id", strconv.FormatUint(target.UserID, 10))
		w := httptest.NewRecorder()
		handler{svc: f.svc}.ban(w, r, mod)
		if w.Code != tt.want {
			t.Errorf("ban %s = %d, want %d", tt.body, w.Code, tt.want)
		}
	}
}

func TestMuteRefusesPermanent(t *testing.T) {
	f := newFixture(t)
	mod := f.person(t, "mod", user.KindMember, user.RoleModerator)
	target := f.person(t, "guest", user.KindGuest, user.RoleUser)
	for _, body := range []string{`{}`, `{"permanent": true}`} {
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		r.SetPathValue("id", strconv.FormatUint(target.UserID, 10))
		w := httptest.NewRecorder()
		handler{svc: f.svc}.mute(w, r, mod)
		if w.Code != http.StatusBadRequest {
			t.Errorf("mute %s = %d, want 400", body, w.Code)
		}
	}
}
