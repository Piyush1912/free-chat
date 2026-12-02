package admin_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/admin"
	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/capacity"
	"github.com/v3danth/free-chat/internal/chat"
	"github.com/v3danth/free-chat/internal/database"
	"github.com/v3danth/free-chat/internal/id"
	"github.com/v3danth/free-chat/internal/moderation"
	"github.com/v3danth/free-chat/internal/rooms"
	"github.com/v3danth/free-chat/internal/user"
)

type liveStub struct{ opened, renamed, closed []uint64 }

func (*liveStub) Snapshot() chat.Snapshot          { return chat.Snapshot{Online: 3} }
func (l *liveStub) OpenRoom(r rooms.Room)          { l.opened = append(l.opened, r.ID) }
func (l *liveStub) RenameRoom(id uint64, _ string) { l.renamed = append(l.renamed, id) }
func (l *liveStub) RoomSizes() map[uint64]int      { return map[uint64]int{rooms.Main: 4} }
func (l *liveStub) CloseRoom(id uint64) (name string) {
	l.closed = append(l.closed, id)
	return "Cricket"
}

type creatorStub struct{ got user.Role }

func (c *creatorStub) CreateStaff(_ context.Context, reg auth.Registration, role user.Role) (user.User, error) {
	c.got = role
	return user.User{ID: 9, Kind: user.KindMember, Role: role, Profile: reg.Profile, Email: &reg.Email}, nil
}

type auditStub struct{ logged []moderation.Action }

func (a *auditStub) Log(_ context.Context, act moderation.Action) error {
	a.logged = append(a.logged, act)
	return nil
}

func TestCreateStaffIsAudited(t *testing.T) {
	creator, audit := &creatorStub{}, &auditStub{}
	svc := admin.NewService(nil, &liveStub{}, nil, creator, audit, capacity.New(0, nil), nil)
	reg := auth.Registration{Profile: user.Profile{Name: "mod_alex", Gender: user.GenderOther, Age: 30}, Email: "alex@example.com"}

	m, err := svc.CreateStaff(context.Background(), auth.Identity{UserID: 1}, admin.NewStaff{Registration: reg, Role: user.RoleModerator})
	if err != nil || m.Email != "alex@example.com" || m.Role != user.RoleModerator {
		t.Fatalf("CreateStaff: %+v, %v", m, err)
	}
	if len(audit.logged) != 1 || audit.logged[0].ActorID != 1 || audit.logged[0].TargetUserID != 9 {
		t.Fatalf("audit: %+v", audit.logged)
	}
}

// TestOverviewQueries runs the stats SQL against a real test database.
// It needs TEST_MYSQL_DATABASE (ending in _test) plus MYSQL_HOST, _PORT,
// _USER and _PASSWORD; `make test` passes them from .env.
func TestOverviewQueries(t *testing.T) {
	name := os.Getenv("TEST_MYSQL_DATABASE")
	if !strings.HasSuffix(name, "_test") {
		t.Skip("set TEST_MYSQL_DATABASE to a *_test database to run")
	}
	ctx := context.Background()
	db, err := database.Open(ctx, database.Config{
		Host: os.Getenv("MYSQL_HOST"), Port: os.Getenv("MYSQL_PORT"), User: os.Getenv("MYSQL_USER"),
		Password: os.Getenv("MYSQL_PASSWORD"), Name: name,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	exec := func(q string, args ...any) int64 {
		t.Helper()
		res, err := db.ExecContext(ctx, q, args...)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		n, _ := res.LastInsertId()
		return n
	}
	for _, table := range []string{"reports", "mod_actions", "messages", "blocks", "ip_bans", "media", "users"} {
		exec("DELETE FROM " + table)
	}

	member := exec(`INSERT INTO users (kind, name, gender, age, email, password_hash, country_code) VALUES ('member', 'm1', 'other', 30, 'm1@example.com', 'x', 'IN')`)
	guest := exec(`INSERT INTO users (kind, name, gender, age, country_code) VALUES ('guest', 'g1', 'male', 20, 'IN')`)
	exec(`INSERT INTO users (kind, name, gender, age, banned_until) VALUES ('guest', 'g2', 'female', 22, NOW() + INTERVAL 1 DAY)`)

	ids := &id.Generator{}
	roomMsg := ids.Next()
	exec(`INSERT INTO messages (id, room_id, sender_id, sender_name, body) VALUES (?, 1, ?, 'g1', 'hi')`, roomMsg, guest)
	exec(`INSERT INTO messages (id, recipient_id, sender_id, sender_name, body) VALUES (?, ?, ?, 'g1', 'psst')`, ids.Next(), member, guest)
	exec(`INSERT INTO reports (reporter_id, target_type, target_id, target_user_id, reason, evidence) VALUES (?, 'message', ?, ?, 'spam', '{}')`, member, roomMsg, guest)

	o, err := admin.NewService(db, &liveStub{}, nil, nil, nil, capacity.New(0, nil), nil).Overview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if o.Now.Online != 3 {
		t.Errorf("live snapshot not passed through: %+v", o.Now)
	}
	if p := o.People; p.Members != 1 || p.Guests24h != 2 || p.Members24h != 1 || p.Guests7d != 2 {
		t.Errorf("people: %+v", p)
	}
	last := o.Messages.PerHour[23]
	if o.Messages.Room24h != 1 || o.Messages.Private24h != 1 || last.Room != 1 || last.Private != 1 {
		t.Errorf("messages: %+v, last hour %+v", o.Messages, last)
	}
	if want := time.Now().UTC().Truncate(time.Hour).Unix(); last.Hour != want {
		t.Errorf("last bucket starts at %d, want %d", last.Hour, want)
	}
	if s := o.Safety; s.OpenReports != 1 || s.Reasons7d["spam"] != 1 || s.Banned != 1 {
		t.Errorf("safety: %+v", s)
	}
	if len(o.Countries) == 0 || o.Countries[0] != (admin.CountryCount{Country: "IN", Signups: 2}) {
		t.Errorf("countries: %+v", o.Countries)
	}
}

type roomStoreStub struct {
	live []rooms.Room
	err  error
}

func (s *roomStoreStub) Live(context.Context) ([]rooms.Room, error) { return s.live, s.err }
func (s *roomStoreStub) Open(_ context.Context, name string, _ uint64) (rooms.Room, error) {
	return rooms.Room{ID: 7, Slug: "cricket", Name: name}, s.err
}
func (s *roomStoreStub) Rename(_ context.Context, id uint64, name string) (rooms.Room, error) {
	return rooms.Room{ID: id, Name: name}, s.err
}
func (s *roomStoreStub) Close(context.Context, uint64) error { return s.err }

// TestRoomChangesReachTheHub checks each room change is saved, shown live
// and audited, and that a refused change touches neither the hub nor the log.
func TestRoomChangesReachTheHub(t *testing.T) {
	ctx, actor := context.Background(), auth.Identity{UserID: 1}
	live, audit, store := &liveStub{}, &auditStub{}, &roomStoreStub{live: []rooms.Room{{ID: rooms.Main, Name: "Main Room"}}}
	svc := admin.NewService(nil, live, nil, nil, audit, capacity.New(0, nil), store)

	list, err := svc.Rooms(ctx)
	if err != nil || len(list) != 1 || list[0].People != 4 {
		t.Fatalf("Rooms = %+v, %v", list, err)
	}
	if r, err := svc.OpenRoom(ctx, actor, "Cricket"); err != nil || r.ID != 7 {
		t.Fatalf("OpenRoom = %+v, %v", r, err)
	}
	if _, err := svc.RenameRoom(ctx, actor, 7, "Football"); err != nil {
		t.Fatal(err)
	}
	if err := svc.CloseRoom(ctx, actor, 7); err != nil {
		t.Fatal(err)
	}
	if len(live.opened) != 1 || len(live.renamed) != 1 || len(live.closed) != 1 {
		t.Fatalf("hub saw %+v", live)
	}
	kinds := []moderation.ActionKind{moderation.ActOpenRoom, moderation.ActRenameRoom, moderation.ActCloseRoom}
	for i, act := range audit.logged {
		if act.Action != kinds[i] || act.TargetID != 7 || act.ActorID != 1 {
			t.Errorf("audit %d = %+v", i, act)
		}
	}
	if audit.logged[2].Detail != "closed Cricket" {
		t.Errorf("close detail = %q", audit.logged[2].Detail)
	}

	store.err = rooms.ErrExists
	if _, err := svc.OpenRoom(ctx, actor, "Cricket"); !errors.Is(err, rooms.ErrExists) {
		t.Fatalf("OpenRoom on a taken name = %v", err)
	}
	if len(live.opened) != 1 || len(audit.logged) != 3 {
		t.Fatalf("a refused open reached the hub or the log: %+v %d", live, len(audit.logged))
	}
}
