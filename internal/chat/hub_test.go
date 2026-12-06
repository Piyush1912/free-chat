package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"

	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/fanout"
	"github.com/v3danth/free-chat/internal/filter"
	"github.com/v3danth/free-chat/internal/geo"
	"github.com/v3danth/free-chat/internal/httpx"
	"github.com/v3danth/free-chat/internal/id"
	"github.com/v3danth/free-chat/internal/letters"
	"github.com/v3danth/free-chat/internal/media"
	"github.com/v3danth/free-chat/internal/mediaticket"
	"github.com/v3danth/free-chat/internal/message"
	"github.com/v3danth/free-chat/internal/ratelimit"
	"github.com/v3danth/free-chat/internal/rooms"
	"github.com/v3danth/free-chat/internal/user"
	"github.com/v3danth/free-chat/internal/user/usertest"
)

var testTickets = mediaticket.NewSigner(strings.Repeat("t", 32), time.Hour, time.Hour)

// --- in-memory dependencies ---

type memWriter struct {
	mu   sync.Mutex
	msgs []message.Message
}

func (w *memWriter) Enqueue(m message.Message) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.msgs = append(w.msgs, m)
	return true
}

type ownImages struct{}

// Every image id is owned by the user with the same id.
func (ownImages) Attach(_ context.Context, mediaID, owner uint64) (media.Attachment, error) {
	if mediaID != owner {
		return media.Attachment{}, media.ErrNotOwner
	}
	return media.AttachmentOf(mediaID, "key", 0), nil
}

type memBlocks struct {
	mu    sync.Mutex
	pairs map[[2]uint64]bool
}

func (b *memBlocks) Between(_ context.Context, u uint64) (map[uint64]struct{}, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	set := map[uint64]struct{}{}
	for p := range b.pairs {
		if p[0] == u {
			set[p[1]] = struct{}{}
		}
		if p[1] == u {
			set[p[0]] = struct{}{}
		}
	}
	return set, nil
}

func (b *memBlocks) Add(_ context.Context, x, y uint64) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	added := !b.pairs[[2]uint64{x, y}]
	b.pairs[[2]uint64{x, y}] = true
	return added, nil
}

func (b *memBlocks) Remove(_ context.Context, x, y uint64) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.pairs, [2]uint64{x, y})
	return nil
}

// memLetters keeps letters in memory and refuses a second pending one per
// pair, like the MySQL store.
type memLetters struct {
	mu   sync.Mutex
	sent []letters.Letter
}

func (m *memLetters) Send(_ context.Context, l letters.Letter) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, old := range m.sent {
		if old.SenderID == l.SenderID && old.RecipientID == l.RecipientID {
			return letters.ErrPending
		}
	}
	m.sent = append(m.sent, l)
	return nil
}

type noBans struct{}

func (noBans) IsIPBanned(context.Context, []byte) (bool, error) { return false, nil }

// --- harness ---

type harness struct {
	t       *testing.T
	hub     *Hub
	auth    *auth.Service
	users   *usertest.Memory
	writer  *memWriter
	letters *memLetters
	wsURL   string
	// peers keeps every connected test person reachable until the test
	// ends. A peer a test no longer mentions would otherwise be garbage
	// collected, which closes its socket: the server then sees that
	// person leave mid-test (TestGracePeriodsLeakNoGoroutines flaked on
	// exactly that, about once in six full runs).
	peers []*peer
}

// testSendModes are DRIFT_TEST_SEND's values: set it to run every hub test
// on the shared sender ("ring" or "writes").
var testSendModes = map[string]fanout.Mode{"ring": fanout.Ring, "writes": fanout.Writes}

func newHarness(t *testing.T) *harness {
	return newHarnessWithGrace(t, 0)
}

// newHarnessWithGrace sets RejoinGrace, so a test can watch a grace period
// end without waiting the default.
func newHarnessWithGrace(t *testing.T, grace time.Duration) *harness {
	users := usertest.NewMemory()
	words := filter.NewLive(filter.New(100, []filter.Rule{{Word: "darn", Action: filter.Mask}, {Word: "scam", Action: filter.Block}}))
	writer := &memWriter{}
	box := &memLetters{}
	seed := message.NewRoom(1, 1, 999, "earlier", "before you came", 0)
	hub := NewHub(Deps{
		Writer: writer, IDs: &id.Generator{}, Media: ownImages{}, Users: users, Mutes: users,
		Blocks:       &memBlocks{pairs: map[[2]uint64]bool{}},
		Limiter:      ratelimit.New(ratelimit.Config{Rate: 50, Window: time.Minute}),
		KnockLimiter: ratelimit.New(ratelimit.Config{Rate: 3, Window: time.Minute}),
		Filter:       words, HistoryLimit: 20,
		Letters: box, LetterDelay: time.Hour,
		Tickets: testTickets, RejoinGrace: grace,
		Fanout: os.Getenv("DRIFT_TEST_SEND") != "", FanoutMode: testSendModes[os.Getenv("DRIFT_TEST_SEND")],
		EpollReads: os.Getenv("DRIFT_TEST_SEND") != "", // on Linux the shared-sender runs read through epoll
	}, []rooms.Room{{ID: rooms.Main, Slug: "main", Name: "Main Room"}},
		map[uint64][]message.Entry{1: {{Message: seed}}})
	authSvc := auth.NewService(users, auth.NewTokens("secret-secret-secret-secret-secret"), noBans{}, hub, geo.None{}, words, auth.Guards{}, "k")

	mux := http.NewServeMux()
	Routes(mux, hub, authSvc, users, httpx.NewIPResolver(false, nil))
	srv := httptest.NewServer(mux)
	t.Cleanup(func() { hub.Close(); srv.Close() })
	return &harness{t: t, hub: hub, auth: authSvc, users: users, writer: writer, letters: box,
		wsURL: "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?token="}
}

type peer struct {
	t       *testing.T
	id      uint64
	conn    *gws.Conn
	token   string
	url     string
	pending [][]byte // frames from a batched message not read yet
}

func (h *harness) join(name string) *peer {
	h.t.Helper()
	return h.joinAbout(name, "")
}

// joinTags joins a guest whose card has tags.
func (h *harness) joinTags(name string, tags []string) *peer {
	h.t.Helper()
	s, err := h.auth.CreateGuest(context.Background(), auth.GuestSignup{
		Profile: user.Profile{Name: name, Gender: user.GenderOther, Age: 22, Tags: tags}, Entry: auth.Entry{AcceptTerms: true},
	})
	if err != nil {
		h.t.Fatal(err)
	}
	return h.connect(s.User.ID, s.Token)
}

// joinAbout joins a guest whose card says about, for tests that need
// bigger cards.
func (h *harness) joinAbout(name, about string) *peer {
	h.t.Helper()
	s, err := h.auth.CreateGuest(context.Background(), auth.GuestSignup{
		Profile: user.Profile{Name: name, Gender: user.GenderOther, Age: 22, About: about}, Entry: auth.Entry{AcceptTerms: true},
	})
	if err != nil {
		h.t.Fatal(err)
	}
	return h.connect(s.User.ID, s.Token)
}

func (h *harness) connect(id uint64, token string) *peer {
	h.t.Helper()
	conn, _, err := gws.DefaultDialer.Dial(h.wsURL+token, nil)
	if err != nil {
		h.t.Fatal(err)
	}
	p := &peer{t: h.t, id: id, conn: conn, token: token, url: h.wsURL}
	h.peers = append(h.peers, p)
	p.expect("hello")
	return p
}

// joinMember registers a member, optionally with settings, and connects.
func (h *harness) joinMember(name string, settings user.Settings) *peer {
	h.t.Helper()
	ctx := context.Background()
	email := name + "@example.com"
	u, err := h.auth.Register(ctx, auth.Registration{
		Profile: user.Profile{Name: name, Gender: user.GenderFemale, Age: 25}, Email: email, Password: "password1",
		Entry: auth.Entry{AcceptTerms: true},
	})
	if err != nil {
		h.t.Fatal(err)
	}
	if settings.KnocksFrom == "" {
		settings.KnocksFrom = user.KnocksAnyone
	}
	if err := h.users.UpdateSettings(ctx, u.ID, settings); err != nil {
		h.t.Fatal(err)
	}
	s, err := h.auth.Login(ctx, auth.Credentials{Email: email, Password: "password1", AcceptTerms: true})
	if err != nil {
		h.t.Fatal(err)
	}
	return h.connect(s.User.ID, s.Token)
}

// reconnect opens a second socket with the same session, as a browser does
// after a dropped connection, and returns its hello.
func (p *peer) reconnect() map[string]any {
	p.t.Helper()
	conn, _, err := gws.DefaultDialer.Dial(p.url+p.token, nil)
	if err != nil {
		p.t.Fatal(err)
	}
	p.conn, p.pending = conn, nil
	return p.expect("hello")
}

func (p *peer) send(frame map[string]any) {
	p.t.Helper()
	if err := p.conn.WriteJSON(frame); err != nil {
		p.t.Fatal(err)
	}
}

// expect skips frames until one of type typ arrives.
func (p *peer) expect(typ string) map[string]any {
	p.t.Helper()
	for {
		if f := p.next(typ); f["type"] == typ {
			return f
		}
	}
}

// next is the next frame, whatever its type; waitingFor names what the
// test is waiting for if none comes.
func (p *peer) next(waitingFor string) map[string]any {
	p.t.Helper()
	if len(p.pending) == 0 {
		if err := p.conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
			p.t.Fatal(err)
		}
		_, msg, err := p.conn.ReadMessage()
		if err != nil {
			p.t.Fatalf("waiting for %q: %v", waitingFor, err)
		}
		p.pending = bytes.Split(msg, []byte{'\n'})
	}
	f, err := decodeFrame(p.pending[0])
	if err != nil {
		p.t.Fatalf("frame %q: %v", p.pending[0], err)
	}
	p.pending = p.pending[1:]
	return f
}

func (p *peer) expectError(code string) {
	p.t.Helper()
	if e := p.expect("error"); e["code"] != code {
		p.t.Fatalf("want error %s, got %v", code, e)
	}
}

// --- tests ---

func TestGuestNameIsHeldOnlyWhileOnline(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	if !h.hub.IsNameOnline("ASHA") {
		t.Fatal("a connected guest's name must read as online, ignoring case")
	}
	if _, err := h.auth.CreateGuest(context.Background(), auth.GuestSignup{
		Profile: user.Profile{Name: "asha", Gender: user.GenderOther, Age: 22}, Entry: auth.Entry{AcceptTerms: true},
	}); !errors.Is(err, auth.ErrNameInUse) {
		t.Fatalf("joining as someone online: want ErrNameInUse, got %v", err)
	}

	if err := asha.conn.Close(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for h.hub.IsNameOnline("asha") {
		if time.Now().After(deadline) {
			t.Fatal("name still held after the guest left")
		}
		time.Sleep(10 * time.Millisecond)
	}
	h.join("asha")
	if _, err := h.auth.Resume(context.Background(), asha.token, auth.Origin{}); !errors.Is(err, auth.ErrNameClaimed) {
		t.Fatalf("old owner after the name moved on: want ErrNameClaimed, got %v", err)
	}
}

func TestRoomPresenceAndHistory(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ravi := h.join("ravi")
	if ev := asha.expect("presence"); ev["event"] != "join" || ev["user"].(map[string]any)["name"] != "ravi" {
		t.Fatalf("presence = %v", ev)
	}

	ravi.send(map[string]any{"type": "chat", "room_id": 99, "content": "hi"})
	ravi.expectError("FORBIDDEN") // only rooms you are in

	// Everyone is put in the main room on arrival; joining again sends its
	// history again.
	for _, p := range []*peer{asha, ravi} {
		p.send(map[string]any{"type": "join", "room_id": 1})
		hist := p.expect("history")["messages"].([]any)
		if len(hist) != 1 || hist[0].(map[string]any)["content"] != "before you came" {
			t.Fatalf("history served from memory: %v", hist)
		}
	}

	// A masked word asks the sender first; confirming sends it, masked.
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "darn it"})
	ravi.expectError("RECONSIDER")
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "darn it", "confirm": true})
	for _, p := range []*peer{asha, ravi} {
		if got := p.expect("chat"); got["content"] != "d*** it" || got["name"] != "ravi" || got["filtered"] != true || got["gender"] != nil {
			t.Fatalf("broadcast = %v", got)
		}
	}
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "total scam"})
	ravi.expectError("INVALID")

	if err := ravi.conn.Close(); err != nil {
		t.Fatal(err)
	}
	if ev := asha.expect("presence"); ev["event"] != "leave" {
		t.Fatalf("leave = %v", ev)
	}
}

func TestKnockOpensDoorAndReveals(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ravi := h.join("ravi")

	// A knock cannot carry a photo.
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "media_id": ravi.id})
	ravi.expectError("FORBIDDEN")

	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "hello there"})
	if got := asha.expect("dm"); got["knock"] != true || got["content"] != "hello there" {
		t.Fatalf("knock = %v", got)
	}
	ravi.expect("dm") // echo

	// No second message until she replies.
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "hello??"})
	ravi.expectError("FORBIDDEN")

	asha.send(map[string]any{"type": "dm", "to": ravi.id, "content": "hi!"})
	if d := ravi.expect("door"); d["with"].(map[string]any)["name"] != "asha" {
		t.Fatalf("door for ravi = %v", d)
	}
	asha.expect("door")

	// Door open: words flow, photos wait for the reveal ladder.
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "media_id": ravi.id})
	ravi.expectError("FORBIDDEN")
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "glad you answered"})
	asha.expect("dm")

	h.writer.mu.Lock()
	defer h.writer.mu.Unlock()
	if len(h.writer.msgs) != 3 {
		t.Fatalf("every delivered DM is logged, got %d", len(h.writer.msgs))
	}
}

func TestBlockIsMutualAndSilent(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ravi := h.join("ravi")

	asha.send(map[string]any{"type": "block", "user_id": ravi.id})
	if ev := ravi.expect("presence"); ev["event"] != "leave" || uint64(ev["user_id"].(float64)) != asha.id {
		t.Fatalf("blocked user should see asha leave: %v", ev)
	}
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "hey"})
	ravi.expectError("NOT_FOUND") // indistinguishable from offline
}

func TestModerationHooks(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ravi := h.join("ravi")
	joinRoom(asha, ravi)

	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "spam spam"})
	msgID := uint64(asha.expect("chat")["id"].(float64))
	h.hub.RemoveMessage(message.Message{ID: msgID, RoomID: 1})
	if ev := asha.expect("removed"); uint64(ev["message_id"].(float64)) != msgID {
		t.Fatalf("removed = %v", ev)
	}

	h.hub.Mute(ravi.id, time.Now().Add(time.Minute))
	ravi.expect("notice")
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "hello"})
	ravi.expectError("FORBIDDEN")

	h.hub.Kick(ravi.id, "kicked", "bye", time.Time{})
	if n := ravi.expect("notice"); n["code"] != "kicked" {
		t.Fatalf("notice = %v", n)
	}
	if ev := asha.expect("presence"); ev["event"] != "leave" {
		t.Fatalf("kicked user leaves: %v", ev)
	}
}

func TestHelloRestoresDoorsAfterReconnect(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ravi := h.join("ravi")
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "hello there"})
	asha.expect("dm")
	ravi.expect("dm")

	doors := ravi.reconnect()["doors"].([]any)
	if len(doors) != 1 {
		t.Fatalf("doors after reconnect = %v", doors)
	}
	d := doors[0].(map[string]any)
	if uint64(d["with"].(float64)) != asha.id || d["open"] != false || d["knocked_by_me"] != true {
		t.Fatalf("pending knock not reported: %v", d)
	}
}

// joinRoom has each peer join room 1 and drains its history.
func joinRoom(peers ...*peer) {
	for _, p := range peers {
		p.t.Helper()
		p.send(map[string]any{"type": "join", "room_id": 1})
		p.expect("history")
	}
}

// openDoor has from knock and to answer, and drains the frames it causes.
func openDoor(from, to *peer) {
	from.t.Helper()
	from.send(map[string]any{"type": "dm", "to": to.id, "content": "hi"})
	to.expect("dm")
	from.expect("dm")
	to.send(map[string]any{"type": "dm", "to": from.id, "content": "hey"})
	from.expect("door")
	to.expect("door")
}

func TestKnockPolicyIsTheRecipientsChoice(t *testing.T) {
	h := newHarness(t)
	quiet := h.joinMember("quiet", user.Settings{KnocksFrom: user.KnocksNobody})
	picky := h.joinMember("picky", user.Settings{KnocksFrom: user.KnocksMembers})
	guest := h.join("guest")
	member := h.joinMember("member", user.Settings{})

	guest.send(map[string]any{"type": "dm", "to": quiet.id, "content": "hi"})
	guest.expectError("FORBIDDEN")
	guest.send(map[string]any{"type": "dm", "to": picky.id, "content": "hi"})
	if e := guest.expect("error"); e["error"] != errMembersOnly.Msg {
		t.Fatalf("guest knocking a members-only card: %v", e)
	}
	member.send(map[string]any{"type": "dm", "to": picky.id, "content": "hi"})
	if got := picky.expect("dm"); got["knock"] != true {
		t.Fatalf("a member may knock: %v", got)
	}
}

// joinGuest joins a guest with gender g and settings s, for tests that
// need someone other than the default "other" guest.
func (h *harness) joinGuest(name string, g user.Gender, s user.Settings) *peer {
	h.t.Helper()
	ctx := context.Background()
	sess, err := h.auth.CreateGuest(ctx, auth.GuestSignup{
		Profile: user.Profile{Name: name, Gender: g, Age: 30}, Entry: auth.Entry{AcceptTerms: true},
	})
	if err != nil {
		h.t.Fatal(err)
	}
	if s.KnocksFrom == "" {
		s.KnocksFrom = user.KnocksAnyone
	}
	if err := h.users.UpdateSettings(ctx, sess.User.ID, s); err != nil {
		h.t.Fatal(err)
	}
	return h.connect(sess.User.ID, sess.Token)
}

// "Only women" and "only men" check the knocker's stored gender: a man who
// hides his gender is still a man, and everyone else is refused under both.
func TestGenderKnockPolicies(t *testing.T) {
	h := newHarness(t)
	women := h.joinMember("women", user.Settings{KnocksFrom: user.KnocksWomen})
	men := h.joinGuest("men", user.GenderFemale, user.Settings{KnocksFrom: user.KnocksMen})
	hiddenMan := h.joinGuest("hidden", user.GenderMale, user.Settings{HideGender: true})
	woman := h.joinGuest("woman", user.GenderFemale, user.Settings{})
	couple := h.joinGuest("pair", user.GenderCouple, user.Settings{})

	hiddenMan.send(map[string]any{"type": "dm", "to": women.id, "content": "hi"})
	if e := hiddenMan.expect("error"); e["code"] != "FORBIDDEN" || e["error"] != errWomenOnly.Msg {
		t.Fatalf("a man hiding his gender knocking women-only: %v", e)
	}
	couple.send(map[string]any{"type": "dm", "to": women.id, "content": "hi"})
	couple.expectError("FORBIDDEN")
	couple.send(map[string]any{"type": "dm", "to": men.id, "content": "hi"})
	if e := couple.expect("error"); e["error"] != errMenOnly.Msg {
		t.Fatalf("a couple knocking men-only: %v", e)
	}
	woman.send(map[string]any{"type": "dm", "to": women.id, "content": "hi"})
	if got := women.expect("dm"); got["knock"] != true {
		t.Fatalf("a woman may knock women-only: %v", got)
	}
	hiddenMan.send(map[string]any{"type": "dm", "to": men.id, "content": "hi"})
	if got := men.expect("dm"); got["knock"] != true {
		t.Fatalf("a man may knock men-only, hidden gender or not: %v", got)
	}
}

// The public rooms are text only: a photo, GIF or voice note sent to one is
// refused before it is stored or seen.
func TestRoomsAreTextOnly(t *testing.T) {
	h := newHarness(t)
	ravi := h.join("ravi")
	ravi.send(map[string]any{"type": "chat", "room_id": rooms.Main, "content": "look", "media_id": ravi.id})
	if e := ravi.expect("error"); e["code"] != "UNSUPPORTED" || e["error"] != errRoomText.Msg {
		t.Fatalf("an image in a room: %v", e)
	}
	h.writer.mu.Lock()
	defer h.writer.mu.Unlock()
	for _, m := range h.writer.msgs {
		if m.MediaID != 0 {
			t.Fatalf("a room image was stored: %+v", m)
		}
	}
}

func TestKnocksAreRateLimitedPerSender(t *testing.T) {
	h := newHarness(t)
	sender := h.join("sender")
	others := []*peer{h.join("a1"), h.join("a2"), h.join("a3"), h.join("a4")}
	for _, p := range others[:3] {
		sender.send(map[string]any{"type": "dm", "to": p.id, "content": "hi"})
		p.expect("dm")
	}
	sender.send(map[string]any{"type": "dm", "to": others[3].id, "content": "hi"})
	sender.expectError("RATE_LIMITED")
}

func TestRevealLadderSharesPhotosOnlyWhenBothAsk(t *testing.T) {
	h := newHarness(t)
	ravi := h.join("ravi")
	asha := h.joinMember("asha", user.Settings{HideGender: true})

	if p := ravi.expect("presence"); p["user"].(map[string]any)["gender"] != nil {
		t.Fatalf("a hidden gender reached a stranger: %v", p)
	}
	ravi.send(map[string]any{"type": "closer", "user_id": asha.id})
	ravi.expectError("FORBIDDEN") // no open chat yet

	openDoor(ravi, asha)
	if h.hub.PhotosShared(asha.id, ravi.id) {
		t.Fatal("an open door alone must not share photos")
	}

	ravi.send(map[string]any{"type": "closer", "user_id": asha.id})
	if got := asha.expect("closer"); got["asked_by_them"] != true || got["close"] == true || got["peer"] != nil {
		t.Fatalf("one side asking = %v", got)
	}
	ravi.expect("closer")
	asha.send(map[string]any{"type": "closer", "user_id": ravi.id})
	got := ravi.expect("closer")
	peerCard := got["peer"].(map[string]any)
	if got["close"] != true || peerCard["gender"] != "female" {
		t.Fatalf("both asking = %v", got)
	}
	if !h.hub.PhotosShared(asha.id, ravi.id) {
		t.Fatal("photos are shared once both asked")
	}
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "media_id": ravi.id})
	dm := asha.expect("dm")
	img, _ := dm["image"].(map[string]any)
	if img == nil || img["thumb_url"] == nil {
		t.Fatalf("photo once close = %v", dm)
	}
	if img["media_id"] != float64(ravi.id) {
		t.Fatalf("the image must name its media id, so it can be reported: %v", img)
	}
	if tk := ticketOf(t, img["url"].(string)); !tk.Admits(asha.id) || !tk.Admits(ravi.id) || tk.Admits(asha.id+ravi.id) || tk.Once {
		t.Fatalf("a private photo's ticket must admit the two of them only: %+v", tk)
	}
	if peerCard["photo_url"] != nil {
		if tk := ticketOf(t, peerCard["photo_url"].(string)); !tk.Admits(ravi.id) || tk.Admits(asha.id) {
			t.Fatalf("a revealed photo must open for its viewer only: %+v", tk)
		}
	}

	ravi.expect("dm") // echo
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "media_id": ravi.id, "view_once": true})
	once := asha.expect("dm")["image"].(map[string]any)
	if once["once"] != true || once["thumb_url"] != nil || !ticketOf(t, once["url"].(string)).Once {
		t.Fatalf("a view-once photo must be sealed, with no thumbnail: %v", once)
	}
}

// ticketOf reads the ticket out of an image URL.
func ticketOf(t *testing.T, url string) mediaticket.Ticket {
	t.Helper()
	parts := strings.Split(url, "/") // "", media, t, <ticket>, <variant>
	if len(parts) != 5 || parts[2] != "t" {
		t.Fatalf("not a ticket URL: %q", url)
	}
	tk, err := testTickets.Parse(parts[3], time.Now())
	if err != nil {
		t.Fatalf("ticket in %q: %v", url, err)
	}
	return tk
}

func TestTomorrowIsPassedOnInAnOpenChat(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ravi := h.join("ravi")
	openDoor(ravi, asha)
	ravi.send(map[string]any{"type": "tomorrow", "user_id": asha.id})
	if got := asha.expect("tomorrow"); uint64(got["from"].(float64)) != ravi.id {
		t.Fatalf("tomorrow = %v", got)
	}
}

func TestLettersNeedMembersAndArriveLater(t *testing.T) {
	h := newHarness(t)
	asha := h.joinMember("asha", user.Settings{})
	ravi := h.joinMember("ravi", user.Settings{})
	guest := h.join("guest")

	ravi.send(map[string]any{"type": "letter", "to": asha.id, "content": "dear asha"})
	ravi.expectError("FORBIDDEN") // no open chat
	openDoor(guest, asha)
	guest.send(map[string]any{"type": "letter", "to": asha.id, "content": "dear asha"})
	guest.expectError("FORBIDDEN") // guests cannot write letters

	openDoor(ravi, asha)
	ravi.send(map[string]any{"type": "letter", "to": asha.id, "content": "dear asha"})
	if sent := ravi.expect("letter_sent"); int64(sent["deliver_at"].(float64)) < time.Now().Add(50*time.Minute).Unix() {
		t.Fatalf("letter should take LetterDelay: %v", sent)
	}
	ravi.send(map[string]any{"type": "letter", "to": asha.id, "content": "another"})
	ravi.expectError("CONFLICT")

	h.letters.mu.Lock()
	l := h.letters.sent[0]
	h.letters.mu.Unlock()
	if !h.hub.DeliverLetter(l) {
		t.Fatal("an online recipient takes the letter")
	}
	if got := asha.expect("letter"); got["content"] != "dear asha" || got["name"] != "ravi" {
		t.Fatalf("letter = %v", got)
	}
}

func TestReportersAreThanked(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	h.hub.ThankReporters([]uint64{asha.id, 12345})
	if n := asha.expect("notice"); n["code"] != "report_actioned" {
		t.Fatalf("notice = %v", n)
	}
}

func TestKnockSurvivesReloadUntilDeclined(t *testing.T) {
	h := newHarness(t)
	asha, ravi := h.join("asha"), h.join("ravi")
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "hello there"})
	ravi.expect("dm")
	asha.expect("dm")

	d := asha.reconnect()["doors"].([]any)[0].(map[string]any)
	knock, _ := d["knock"].(map[string]any)
	if knock == nil || knock["content"] != "hello there" || uint64(knock["from"].(float64)) != ravi.id {
		t.Fatalf("hello must replay the waiting knock: %v", d)
	}

	ravi.send(map[string]any{"type": "decline", "user_id": asha.id})
	ravi.expectError("NOT_FOUND") // only the person knocked may decline

	asha.send(map[string]any{"type": "decline", "user_id": ravi.id})
	if ev := asha.expect("door_closed"); ev["by_me"] != true || ev["reason"] != "declined" {
		t.Fatalf("decliner: %v", ev)
	}
	if ev := ravi.expect("door_closed"); ev["by_me"] != nil || uint64(ev["with"].(float64)) != asha.id {
		t.Fatalf("knocker: %v", ev)
	}
	if doors := asha.reconnect()["doors"].([]any); len(doors) != 0 {
		t.Fatalf("a declined door must be gone: %v", doors)
	}
	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "please?"})
	if e := ravi.expect("error"); e["error"] != errDeclined.Msg {
		t.Fatalf("a declined knocker must not knock again: %v", e)
	}
	// She may still knock on him.
	asha.send(map[string]any{"type": "dm", "to": ravi.id, "content": "actually, hi"})
	if got := ravi.expect("dm"); got["knock"] != true {
		t.Fatalf("decliner knocking: %v", got)
	}
}

func TestOpenDoorCannotBeDeclined(t *testing.T) {
	h := newHarness(t)
	asha, ravi := h.join("asha"), h.join("ravi")
	openDoor(ravi, asha)
	asha.send(map[string]any{"type": "decline", "user_id": ravi.id})
	asha.expectError("NOT_FOUND")
}

// patchMe sends a card edit as p and returns the Self it answers with.
func patchMe(t *testing.T, h *harness, p *peer, body string) map[string]any {
	t.Helper()
	base := "http" + strings.TrimPrefix(strings.TrimSuffix(h.wsURL, "/ws?token="), "ws")
	req, err := http.NewRequest(http.MethodPatch, base+"/me", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var self map[string]any
	if err := json.NewDecoder(res.Body).Decode(&self); err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("PATCH /me %s: %d %v", body, res.StatusCode, self)
	}
	return self
}

func TestEditingSettingsKeepsTheCardAndTheOtherWayRound(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ravi := h.join("ravi")
	asha.expect("presence") // ravi arriving

	if self := patchMe(t, h, ravi, `{"knocks_from":"members"}`); self["knocks_from"] != "members" {
		t.Fatalf("setting not applied: %v", self)
	}
	if ev := asha.expect("presence"); ev["user"].(map[string]any)["knocks_from"] != "members" {
		t.Fatalf("others must see the new setting: %v", ev)
	}
	self := patchMe(t, h, ravi, `{"tags":["just talk"],"about":"hi"}`)
	if self["knocks_from"] != "members" || self["about"] != "hi" {
		t.Fatalf("a card edit must keep settings: %v", self)
	}
	u, err := h.users.GetByID(context.Background(), ravi.id)
	if err != nil || u.Settings.KnocksFrom != user.KnocksMembers || u.Profile.About != "hi" {
		t.Fatalf("stored: %+v, %v", u, err)
	}
}

// The same line a fourth time in a row is not sent, and mutes the sender
// for spamMute, saved so reconnecting does not lift it.
func TestRepeatSpamMutes(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ravi := h.join("ravi")
	asha.expect("presence")
	joinRoom(asha, ravi)
	for i := range repeatLimit {
		// Case and punctuation do not make a line new.
		ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": []string{"buy now", "Buy now!", "BUY NOW"}[i%3]})
		asha.expect("chat")
		ravi.expect("chat")
	}
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "buy now"})
	if n := ravi.expect("notice"); n["code"] != "muted" || n["until"] == nil {
		t.Fatalf("notice = %v", n)
	}
	ravi.expectError("FORBIDDEN")
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "something else"})
	ravi.expectError("FORBIDDEN")
	u, err := h.users.GetByID(context.Background(), ravi.id)
	if err != nil || u.MutedUntil == nil || time.Until(*u.MutedUntil) < spamMute-time.Minute {
		t.Fatalf("saved mute = %v, %v", u.MutedUntil, err)
	}
}

func TestRepeatRun(t *testing.T) {
	t0 := time.Unix(1_800_000_000, 0)
	at := func(d time.Duration) time.Time { return t0.Add(d) }
	room := destination{room: 1}
	line := func(s string) (uint64, bool) { return lineHash(room, s), len(s) >= pitchLen }
	next := func(r repeatRun, s string, when time.Time) (repeatRun, int) {
		h, long := line(s)
		return r.next(h, long, when)
	}
	pitch := "hot singles near you message me now"
	r, _ := next(repeatRun{}, "lol", at(0))
	if _, n := next(r, "lol", at(time.Minute)); n != 2 {
		t.Fatalf("a short line again in a row: copies = %d, want 2", n)
	}
	r, _ = next(r, "ok", at(time.Second))
	if _, n := next(r, "lol", at(2*time.Second)); n != 1 {
		t.Error("a short line with another between starts a new run")
	}
	r, _ = next(repeatRun{}, pitch, at(0))
	r, _ = next(r, "lonely tonight message me now", at(time.Second))
	r, _ = next(r, "free pics for you message me now", at(2*time.Second))
	if _, n := next(r, pitch, at(3*time.Second)); n != 2 {
		t.Errorf("a long line is a copy of any recent one: copies = %d, want 2", n)
	}
	if _, n := next(r, pitch, at(repeatWindow+time.Second)); n != 1 {
		t.Error("a line long after the last copy starts a new run")
	}
	if lineHash(destination{room: 1}, pitch) == lineHash(destination{user: 1}, pitch) {
		t.Error("the same words to a room and to a person must be different lines")
	}
}

func TestLineShapeIgnoresNumbers(t *testing.T) {
	if a, b := lineShape("Lonely tonight? message me now 12"), lineShape("lonely TONIGHT, message me now 7!"); a != b {
		t.Fatalf("%q != %q", a, b)
	}
}

// A spammer rotating a few pitches with a changing number is muted, as a
// plain repeater is (cmd/spambot's "reworded lines").
func TestReworderPitchesMute(t *testing.T) {
	h := newHarness(t)
	ravi := h.join("ravi")
	joinRoom(ravi)
	pitches := []string{"Hot singles near you, message me now", "Lonely tonight? message me now", "Free pics for you, message me now", "Bored? Lets talk, message me now", "Want some fun? message me now"}
	for i := range len(pitches) * repeatLimit {
		ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": fmt.Sprintf("%s %d", pitches[i%len(pitches)], i)})
		ravi.expect("chat")
	}
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": pitches[0] + " 99"})
	if n := ravi.expect("notice"); n["code"] != "muted" {
		t.Fatalf("notice = %v", n)
	}
}

// A link is refused with a warning; the third mutes the sender.
func TestLinksWarnThenMute(t *testing.T) {
	h := newHarness(t)
	ravi := h.join("ravi")
	joinRoom(ravi)
	for i := range linkStrikes - 1 {
		ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": fmt.Sprintf("see pics%d.com", i)})
		if e := ravi.expect("error"); e["error"] != errLink.Msg {
			t.Fatalf("link %d: %v", i, e)
		}
	}
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "join t.me/pics"})
	if n := ravi.expect("notice"); n["code"] != "muted" {
		t.Fatalf("notice = %v", n)
	}
	ravi.expectError("FORBIDDEN")
}

// Other apps' names are hidden in the room and in private chats, until
// both people choose to get closer.
func TestAppNamesHiddenUntilClose(t *testing.T) {
	h := newHarness(t)
	ravi := h.join("ravi")
	asha := h.join("asha")
	ravi.expect("presence")
	openDoor(ravi, asha)

	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "add my insta"})
	if got := asha.expect("dm")["content"]; got != "add my [hidden]" {
		t.Fatalf("before close: %v", got)
	}
	ravi.expect("dm")
	ravi.send(map[string]any{"type": "closer", "user_id": asha.id})
	asha.expect("closer")
	ravi.expect("closer")
	asha.send(map[string]any{"type": "closer", "user_id": ravi.id})
	asha.expect("closer")
	ravi.expect("closer")

	ravi.send(map[string]any{"type": "dm", "to": asha.id, "content": "add my insta"})
	if got := asha.expect("dm")["content"]; got != "add my insta" {
		t.Fatalf("after close: %v", got)
	}
}

// A signed-in request from someone online is answered from the hub's live
// copy; once they leave, the table is read again.
func TestResumeUsesTheLiveCopyWhileOnline(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ctx := context.Background()
	// Write the table behind the hub's back: only Resume's source can tell.
	if err := h.users.UpdateCard(ctx, asha.id, nil, "written to the table", "", nil); err != nil {
		t.Fatal(err)
	}
	u, err := h.auth.Resume(ctx, asha.token, auth.Origin{})
	if err != nil || u.Profile.About == "written to the table" {
		t.Fatalf("online: about = %q, %v; want the live copy", u.Profile.About, err)
	}
	if err := asha.conn.Close(); err != nil {
		t.Fatal(err)
	}
	for range 100 {
		if _, online := h.hub.OnlineUser(asha.id); !online {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if u, err := h.auth.Resume(ctx, asha.token, auth.Origin{}); err != nil || u.Profile.About != "written to the table" {
		t.Fatalf("offline: about = %q, %v; want the table's row", u.Profile.About, err)
	}
}

// The capacity monitor's counts follow what happens.
func TestCounts(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	h.join("ravi")
	joinRoom(asha)
	asha.send(map[string]any{"type": "chat", "room_id": 1, "content": "hi"})
	asha.expect("chat")
	c := h.hub.Counts()
	if c.Online != 2 || c.Connects != 2 || c.Lines != 1 || c.SlowDrops != 0 || c.StoreDrops != 0 {
		t.Fatalf("counts = %+v", c)
	}
}

// A burst past BurstLimiter is refused even under the per-minute limit,
// and hello tells the client the pace so it can hold lines back itself.
func TestBurstLimit(t *testing.T) {
	h := newHarness(t)
	h.hub.BurstLimiter = ratelimit.New(ratelimit.Config{Rate: 2, Window: time.Minute})
	ravi := h.join("ravi")
	joinRoom(ravi)
	for _, line := range []string{"first line", "second line"} {
		ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": line})
		ravi.expect("chat")
	}
	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "third line"})
	ravi.expectError("RATE_LIMITED")
	if pace := h.hub.paceView(); pace == nil || pace.Lines != 2 || pace.Seconds != 60 {
		t.Fatalf("pace = %+v", pace)
	}
}

func TestSpamMutesGrowLonger(t *testing.T) {
	t0 := time.Unix(1_800_000_000, 0)
	var s spamStrikes
	var got []time.Duration
	for i := range 4 {
		s = s.next(t0.Add(time.Duration(i) * time.Hour))
		got = append(got, spamMutes[s.muteIndex()].length)
	}
	want := []time.Duration{spamMute, time.Hour, 24 * time.Hour, 24 * time.Hour}
	if !slices.Equal(got, want) {
		t.Fatalf("mutes = %v, want %v", got, want)
	}
	if s = s.next(t0.Add(3*time.Hour + spamMemory)); s.count != 1 {
		t.Errorf("a day without spam starts over: count = %d", s.count)
	}
}

// People on either side of a block never see each other's room lines,
// while everyone else does. On the shared sender this is the room log's
// skip list (docs/perf/design-room-log.md).
func TestBlockedPeopleDoNotSeeEachOthersRoomLines(t *testing.T) {
	h := newHarness(t)
	asha, ravi, mira := h.join("asha"), h.join("ravi"), h.join("mira")
	joinRoom(asha, ravi, mira)
	asha.send(map[string]any{"type": "block", "user_id": ravi.id})
	// Wait for this very notice, asha leaving ravi's view: an earlier one
	// (mira arriving) does not mean the block has happened.
	for {
		if ev := ravi.expect("presence"); ev["event"] == "leave" && ev["user_id"] == float64(asha.id) {
			break
		}
	}

	ravi.send(map[string]any{"type": "chat", "room_id": 1, "content": "from ravi"})
	if ev := mira.expect("chat"); ev["content"] != "from ravi" {
		t.Fatalf("mira got %v", ev)
	}
	asha.send(map[string]any{"type": "chat", "room_id": 1, "content": "from asha"})
	if ev := mira.expect("chat"); ev["content"] != "from asha" {
		t.Fatalf("mira got %v", ev)
	}
	mira.send(map[string]any{"type": "chat", "room_id": 1, "content": "from mira"})
	// In order, each one's next line is mira's: the blocked line never came.
	for _, p := range []*peer{asha, ravi} {
		for {
			ev := p.expect("chat")
			if ev["content"] == "from mira" {
				break
			}
			if s := ev["content"]; s == "from ravi" || s == "from asha" {
				if uint64(ev["sender_id"].(float64)) != p.id {
					t.Fatalf("%v saw a blocked person's line: %v", p.id, ev)
				}
			}
		}
	}
}

// A guest who becomes a member is a member on everyone's list at once,
// without reconnecting.
func TestUpgradeShowsOnTheCardAtOnce(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ravi := h.join("ravi")
	asha.expect("presence") // ravi arriving
	ctx := context.Background()
	u, ok := h.hub.OnlineUser(ravi.id)
	if !ok {
		t.Fatal("ravi is not online")
	}
	if _, err := h.auth.Upgrade(ctx, auth.IdentityOf(u), auth.Upgrade{Email: "ravi@example.com", Password: "hunter22!"}, auth.Origin{}); err != nil {
		t.Fatal(err)
	}
	ev := asha.expect("presence")
	if flags := ev["user"].(map[string]any)["flags"].(float64); int(flags)&cardMember == 0 {
		t.Fatalf("card after upgrade: %v", ev)
	}
}

// removeFromMemory deletes accounts from the test users, as
// janitor.Accounts deletes them from the database.
type removeFromMemory struct{ users *usertest.Memory }

func (r removeFromMemory) Remove(_ context.Context, id uint64) error {
	r.users.Delete(id)
	return nil
}

// Deleting an account ends the live session: everyone sees them leave and
// the name is free.
func TestDeletedAccountLeaves(t *testing.T) {
	h := newHarness(t)
	asha := h.join("asha")
	ravi := h.join("ravi")
	asha.expect("presence") // ravi arriving
	u, _ := h.hub.OnlineUser(ravi.id)
	if err := h.auth.DeleteAccount(context.Background(), auth.IdentityOf(u), "RAVI", removeFromMemory{h.users}); err != nil {
		t.Fatal(err)
	}
	for {
		if ev := asha.expect("presence"); ev["event"] == "leave" && ev["user_id"] == float64(ravi.id) {
			break
		}
	}
	for h.hub.IsNameOnline("ravi") {
		time.Sleep(time.Millisecond)
	}
}
