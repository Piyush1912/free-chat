package chat

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strconv"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"

	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/user"
)

func TestCardUpdateApply(t *testing.T) {
	photo, key := uint64(5), "key"
	current := user.User{
		Kind:     user.KindMember,
		Profile:  user.Profile{Tags: []string{"night owl"}, About: "cannot sleep", Location: "Pune"},
		PhotoID:  &photo,
		PhotoKey: &key,
	}
	removed := current
	removed.PhotoKey = nil
	guest := current
	guest.Kind = user.KindGuest

	tests := []struct {
		name      string
		body      string
		from      user.User
		wantP     user.Profile
		wantPhoto *uint64
		wantErr   bool
	}{
		{"photo only keeps the card", `{"photo_id": 9}`, current,
			user.Profile{Tags: []string{"night owl"}, About: "cannot sleep", Location: "Pune"}, ptr(9), false},
		{"tags only keeps the photo", `{"tags": ["flirt", "music"]}`, current,
			user.Profile{Tags: []string{"flirt", "music"}, About: "cannot sleep", Location: "Pune"}, ptr(5), false},
		{"null clears the photo", `{"photo_id": null}`, current, current.Profile, nil, false},
		{"empty strings clear text", `{"about": "", "location": ""}`, current,
			user.Profile{Tags: []string{"night owl"}}, ptr(5), false},
		{"a removed photo is dropped", `{}`, removed, current.Profile, nil, false},
		{"bad photo id", `{"photo_id": "x"}`, current, user.Profile{}, nil, true},
		{"bad tags", `{"tags": ["a", "b", "c", "d"]}`, current, user.Profile{}, nil, true},
		{"guests cannot set a photo", `{"photo_id": 9}`, guest, user.Profile{}, nil, true},
		{"guests can clear one", `{"photo_id": null}`, guest, guest.Profile, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var req cardUpdate
			if err := json.Unmarshal([]byte(tt.body), &req); err != nil {
				t.Fatal(err)
			}
			p, photo, err := req.apply(tt.from)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if !reflect.DeepEqual(p, tt.wantP) {
				t.Errorf("profile = %+v, want %+v", p, tt.wantP)
			}
			if (photo == nil) != (tt.wantPhoto == nil) || (photo != nil && *photo != *tt.wantPhoto) {
				t.Errorf("photo = %v, want %v", photo, tt.wantPhoto)
			}
		})
	}
}

func ptr(v uint64) *uint64 { return &v }

// TestBusyServerTurnsNewcomersAway checks that while the shared sender is
// behind, a new socket gets 503 with a Retry-After and no upgrade, and the
// people already connected stay.
func TestBusyServerTurnsNewcomersAway(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	h.hub.senderLag = func() time.Duration { return 2 * admitLag }

	s, err := h.auth.CreateGuest(context.Background(), auth.GuestSignup{
		Profile: user.Profile{Name: "ravi", Gender: user.GenderOther, Age: 22}, Entry: auth.Entry{AcceptTerms: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, res, err := gws.DefaultDialer.Dial(h.wsURL+s.Token, nil)
	if err == nil || res == nil || res.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("dial while busy: err=%v res=%v, want 503", err, res)
	}
	if wait, _ := strconv.Atoi(res.Header.Get("Retry-After")); wait < 2 || wait > 6 {
		t.Errorf("Retry-After = %q, want 2 to 6 seconds", res.Header.Get("Retry-After"))
	}
	if h.hub.stats.busyRefusals.Load() != 1 {
		t.Errorf("busy refusals = %d", h.hub.stats.busyRefusals.Load())
	}

	h.hub.senderLag = func() time.Duration { return 0 }
	h.connect(s.User.ID, s.Token) // caught up: admitted
	if ev := asha.expect("presence"); ev["event"] != "join" {
		t.Fatalf("asha should still be here and see ravi join: %v", ev)
	}
}
