package main

import (
	"testing"
	"time"
)

func knockFrom(from, to uint64) frame {
	return frame{"type": "dm", "from": float64(from), "to": float64(to), "content": "hi", "knock": true}
}

func TestAnswerKnockCoversEveryOutcome(t *testing.T) {
	w := world{Me: 1, Chats: map[uint64]chat{}}
	for _, tc := range []struct {
		roll int
		want string
	}{{0, "dm"}, {replyToKnockPct, "decline"}, {99, "knock ignored"}} {
		got, moves := react(w, knockFrom(2, 1), tc.roll)
		if got.Chats[2].Phase != "incoming" || len(moves) != 1 || moves[0].Tally != tc.want {
			t.Errorf("roll %d: phase %q moves %+v, want %s", tc.roll, got.Chats[2].Phase, moves, tc.want)
		}
	}
	if len(w.Chats) != 0 {
		t.Fatal("react must not change the world it was given")
	}
}

func TestBotAsksCloserOnceTheChatHasGoneBackAndForth(t *testing.T) {
	w := world{Me: 1, Chats: map[uint64]chat{2: {Phase: "open", Said: askCloserAfter, Heard: askCloserAfter - 1}}}
	_, moves := react(w, frame{"type": "dm", "from": float64(2), "to": float64(1), "content": "hey"}, 10)
	if len(moves) != 2 || moves[1].Tally != "closer" {
		t.Fatalf("want a reply then a closer request, got %+v", moves)
	}
}

func TestHelloRestoresDoors(t *testing.T) {
	w, moves := react(world{}, frame{
		"type": "hello", "you": map[string]any{"id": float64(1)},
		"people": []any{[]any{float64(2), "Asha"}},
		"doors":  []any{map[string]any{"with": float64(2), "knocked_by_me": true}},
	}, 0)
	if w.Me != 1 || w.Online[2] != "Asha" || w.Chats[2].Phase != "outgoing" {
		t.Fatalf("world from hello: %+v", w)
	}
	if len(moves) != 1 || moves[0].Frame["type"] != "join" {
		t.Fatalf("hello must join the room: %+v", moves)
	}
}

func TestKnockablePrefersThePersonTesting(t *testing.T) {
	w := world{Me: 1, Online: map[uint64]string{2: "Bot", 3: "Vedant"}, Chats: map[uint64]chat{}}
	if id, ok := knockable(w, "Vedant"); !ok || id != 3 {
		t.Fatalf("got %d %v, want the target", id, ok)
	}
	w.Chats = map[uint64]chat{3: {Phase: "outgoing"}}
	if id, _ := knockable(w, "Vedant"); id != 2 {
		t.Fatalf("already knocking the target: got %d, want another person", id)
	}
}

func TestBotsMentionThePersonTestingInTheRoom(t *testing.T) {
	// Everyone the bot could knock is busy, so its move is a room line.
	w := world{Me: 1, Online: map[uint64]string{3: "Vedant"}, Chats: map[uint64]chat{3: {Phase: "open"}}}
	moves := initiative(w, "Vedant", 40)
	if len(moves) != 1 || moves[0].Tally != "mention" {
		t.Fatalf("want a mention, got %+v", moves)
	}
	if text, _ := moves[0].Frame["content"].(string); text[:7] != "@Vedant" {
		t.Fatalf("mention text: %q", text)
	}
}

func TestBotsReportOnlyWhatTheySaw(t *testing.T) {
	seen := world{Me: 1, Seen: roomLine{ID: 50, Sender: 2}}
	for _, tc := range []struct {
		name   string
		w      world
		roll   int
		want   string // target type, or "" for no report
		target uint64
	}{
		{"nothing seen yet", world{Me: 1}, 99, "", 0},
		{"below the odds", seen, 99 - reportPct, "", 0},
		{"reports the line", seen, 100 - reportPct, "message", 50},
		{"top roll reports the sender", seen, 99, "user", 2},
	} {
		r, ok := reportable(tc.w, tc.roll)
		if ok != (tc.want != "") || r.TargetType != tc.want || r.TargetID != tc.target {
			t.Errorf("%s: got %+v ok=%v, want %q %d", tc.name, r, ok, tc.want, tc.target)
		}
	}
}

func TestOwnRoomLinesAreNotReportable(t *testing.T) {
	w := world{Me: 1}
	w, _ = react(w, frame{"type": "chat", "id": float64(7), "sender_id": float64(1)}, 0)
	if w.Seen.ID != 0 {
		t.Fatalf("a bot's own line was kept to report: %+v", w.Seen)
	}
	w, _ = react(w, frame{"type": "chat", "id": float64(8), "sender_id": float64(3)}, 0)
	if w.Seen != (roomLine{ID: 8, Sender: 3}) {
		t.Fatalf("seen = %+v, want line 8 from 3", w.Seen)
	}
}

func TestBotsPostPicturesToTheRoom(t *testing.T) {
	for _, tc := range []struct {
		roll int
		want string
	}{
		{roomPictureFrom - 1, "room line"},
		{85, "room view-once image"}, // 85 % onceEvery == 1
		{86, "room image"},
		{93, "room bad image"}, // 93 % badEvery == 3
		{100 - reportPct, "room line"},
	} {
		moves := initiative(world{Me: 1}, "", tc.roll)
		if len(moves) != 1 || moves[0].Tally != tc.want {
			t.Errorf("roll %d: got %+v, want %s", tc.roll, moves, tc.want)
		}
	}
}

func TestPicturesInPrivateOnlyOnceClose(t *testing.T) {
	msg := frame{"type": "dm", "from": float64(2), "to": float64(1), "content": "hey"}
	for _, tc := range []struct {
		name  string
		close bool
		roll  int
		want  string
	}{
		{"not close yet", false, 0, "dm"},
		{"close, picture roll", true, 0, "dm image"},
		{"close, view-once roll", true, 4, "dm view-once image"},
		{"close, words roll", true, 1, "dm"},
	} {
		w := world{Me: 1, Chats: map[uint64]chat{2: {Phase: "open", Close: tc.close}}}
		_, moves := react(w, msg, tc.roll)
		if len(moves) == 0 || moves[0].Tally != tc.want {
			t.Errorf("%s: got %+v, want %s", tc.name, moves, tc.want)
		}
		if p := moves[0].Picture; p != nil && p.To != 2 {
			t.Errorf("%s: picture goes to %d, want 2", tc.name, p.To)
		}
	}
}

func TestCloserEventOpensPhotos(t *testing.T) {
	w := world{Me: 1, Chats: map[uint64]chat{2: {Phase: "open", Asked: true}}}
	w, _ = react(w, frame{"type": "closer", "with": float64(2), "asked_by_me": true, "asked_by_them": true, "close": true}, 99)
	if !w.Chats[2].Close {
		t.Fatalf("chat after both asked: %+v", w.Chats[2])
	}
}

func TestPictureFrameNamesItsPlace(t *testing.T) {
	room := pictureFrame(picture{Once: true}, 9)
	if room["type"] != "chat" || room["room_id"] != 1 || room["media_id"] != uint64(9) || room["view_once"] != true {
		t.Errorf("room frame: %v", room)
	}
	dm := pictureFrame(picture{To: 4}, 9)
	if dm["type"] != "dm" || dm["to"] != uint64(4) || dm["view_once"] != false {
		t.Errorf("dm frame: %v", dm)
	}
}

func TestReconnectDelayGrowsToACeilingWithJitter(t *testing.T) {
	for _, tc := range []struct {
		attempt, roll int
		want          time.Duration
	}{
		{0, 0, 250 * time.Millisecond},
		{0, 99, 497500 * time.Microsecond},
		{1, 0, 500 * time.Millisecond},
		{4, 0, 4 * time.Second},
		{5, 0, 7500 * time.Millisecond},
		{60, 99, 14925 * time.Millisecond},
	} {
		if got := reconnectDelay(tc.attempt, tc.roll); got != tc.want {
			t.Errorf("attempt %d roll %d: got %v, want %v", tc.attempt, tc.roll, got, tc.want)
		}
	}
}

func TestMemberEmailIsPlainAndPerRun(t *testing.T) {
	if got := memberEmail("Sam and Alex", "ab12"); got != "samandalex.bot.ab12@localhost.test" {
		t.Fatalf("got %q", got)
	}
}

func TestCastPutsNamedPersonasFirst(t *testing.T) {
	got, err := castOf([]string{"theo", "Mira"}, 3, []int{1, 5, 0, 7})
	if err != nil || len(got) != 3 || personas[got[0]].Name != "Theo" || personas[got[1]].Name != "Mira" || got[2] != 5 {
		t.Fatalf("got %v %v, want Theo, Mira, then the first unused shuffled", got, err)
	}
	if _, err := castOf([]string{"Nobody"}, 1, nil); err == nil {
		t.Fatal("an unknown name must be an error")
	}
}

// TestPeopleFrameBeforeHello checks a bot keeps the list that arrives in
// the people frame when hello follows without one.
func TestPeopleFrameBeforeHello(t *testing.T) {
	w, _ := react(world{}, frame{"type": "people", "people": []any{[]any{float64(1), "Me"}, []any{float64(2), "Asha"}}}, 0)
	w, _ = react(w, frame{"type": "hello", "you": map[string]any{"id": float64(1)}}, 0)
	if w.Me != 1 || w.Online[2] != "Asha" || len(w.Online) != 1 {
		t.Fatalf("world after people then hello: %+v", w)
	}
}
