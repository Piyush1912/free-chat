// Package admin is the control panel's backend: live and recent numbers,
// and staff accounts, which only the admin can create.
package admin

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/capacity"
	"github.com/v3danth/free-chat/internal/chat"
	"github.com/v3danth/free-chat/internal/clienterrors"
	"github.com/v3danth/free-chat/internal/id"
	"github.com/v3danth/free-chat/internal/moderation"
	"github.com/v3danth/free-chat/internal/user"
)

// Overview is everything the panel's first screen shows.
type Overview struct {
	Now       chat.Snapshot   `json:"now"`
	Capacity  capacity.Status `json:"capacity"`
	People    People          `json:"people"`
	Messages  Messages        `json:"messages"`
	Safety    Safety          `json:"safety"`
	Countries []CountryCount  `json:"signup_countries_7d"`
	// PageErrors are the JavaScript errors browsers reported since the
	// server started, most reported first (internal/clienterrors).
	PageErrors []clienterrors.Count `json:"page_errors"`
	// Taps is how often each named button or tab was used in the last 24
	// hours (internal/uievents). Counts only, nobody named.
	Taps map[string]int `json:"taps_24h"`
	At   time.Time      `json:"generated_at"`
}

// People counts sign-ups. Guests are deleted once they have been gone for
// the retention period (7 days by default), so windows up to that are exact.
type People struct {
	Members    int `json:"members_total"`
	Guests24h  int `json:"guests_24h"`
	Members24h int `json:"members_24h"`
	Guests7d   int `json:"guests_7d"`
	Members7d  int `json:"members_7d"`
}

type Messages struct {
	Room24h    int         `json:"room_24h"`
	Private24h int         `json:"private_24h"`
	PerHour    []HourCount `json:"per_hour"` // the last 24 hours, oldest first
}

type HourCount struct {
	Hour    int64 `json:"hour"` // unix seconds at the start of the hour
	Room    int   `json:"room"`
	Private int   `json:"private"`
}

type Safety struct {
	OpenReports int            `json:"open_reports"`
	Reasons7d   map[string]int `json:"report_reasons_7d"`
	Banned      int            `json:"banned_users"`
	Muted       int            `json:"muted_users"`
	IPBans      int            `json:"ip_bans"`
}

type CountryCount struct {
	Country string `json:"country"` // "" when unknown
	Signups int    `json:"signups"`
}

// Live reports who is connected now.
type Live interface {
	Snapshot() chat.Snapshot
	RoomHub
}

type Staff interface {
	ListStaff(ctx context.Context) ([]user.User, error)
}

// Creator makes staff accounts.
type Creator interface {
	CreateStaff(ctx context.Context, reg auth.Registration, role user.Role) (user.User, error)
}

// Audit records who created which staff account.
type Audit interface {
	Log(ctx context.Context, a moderation.Action) error
}

type Service struct {
	db      *sql.DB
	live    Live
	staff   Staff
	creator Creator
	audit   Audit
	health  Health
	rooms   RoomStore
	now     func() time.Time

	// Set by main before the server starts.
	Board   SwitchBoard
	TwoStep TwoStepReset
	SignOut func(ctx context.Context, userID uint64) error
	// PageErrors lists the most reported page errors; nil shows none.
	PageErrors func(n int) []clienterrors.Count
	// Taps counts page events over the last day; nil shows none.
	Taps func(now time.Time) map[string]int
}

// pageErrorsShown is how many page errors the overview lists.
const pageErrorsShown = 10

func NewService(db *sql.DB, live Live, staff Staff, creator Creator, audit Audit, health Health, roomStore RoomStore) *Service {
	return &Service{db: db, live: live, staff: staff, creator: creator, audit: audit, health: health, rooms: roomStore, now: time.Now}
}

// Health is the capacity monitor's latest view.
type Health interface {
	Status() capacity.Status
}

func (s *Service) Overview(ctx context.Context) (Overview, error) {
	now := s.now().UTC()
	o := Overview{Now: s.live.Snapshot(), Capacity: s.health.Status(), At: now}
	var err error
	if o.People, err = s.people(ctx); err != nil {
		return o, fmt.Errorf("people: %w", err)
	}
	if o.Messages, err = s.messages(ctx, now); err != nil {
		return o, fmt.Errorf("messages: %w", err)
	}
	if o.Safety, err = s.safety(ctx); err != nil {
		return o, fmt.Errorf("safety: %w", err)
	}
	if o.Countries, err = s.countries(ctx); err != nil {
		return o, fmt.Errorf("countries: %w", err)
	}
	o.PageErrors = []clienterrors.Count{}
	if s.PageErrors != nil {
		o.PageErrors = s.PageErrors(pageErrorsShown)
	}
	o.Taps = map[string]int{}
	if s.Taps != nil {
		o.Taps = s.Taps(now)
	}
	return o, nil
}

func (s *Service) people(ctx context.Context) (People, error) {
	var p People
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(kind = 'member'), 0),
		       COALESCE(SUM(kind = 'guest'  AND created_at >= datetime('now', '-1 day')), 0),
		       COALESCE(SUM(kind = 'member' AND created_at >= datetime('now', '-1 day')), 0),
		       COALESCE(SUM(kind = 'guest'  AND created_at >= datetime('now', '-7 days')), 0),
		       COALESCE(SUM(kind = 'member' AND created_at >= datetime('now', '-7 days')), 0)
		FROM users`).Scan(&p.Members, &p.Guests24h, &p.Members24h, &p.Guests7d, &p.Members7d)
	return p, err
}

// messages buckets the last 24 hours by hour. Message ids carry their
// time (milliseconds since id.Epoch, shifted), so no date column is needed.
func (s *Service) messages(ctx context.Context, now time.Time) (Messages, error) {
	first := now.Truncate(time.Hour).Add(-23 * time.Hour)
	m := Messages{PerHour: make([]HourCount, 24)}
	for i := range m.PerHour {
		m.PerHour[i].Hour = first.Add(time.Duration(i) * time.Hour).Unix()
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT (id >> 12) / 3600000 AS h,
		       SUM(recipient_id IS NULL), SUM(recipient_id IS NOT NULL)
		FROM messages WHERE id >= ? GROUP BY h`, id.Floor(first))
	if err != nil {
		return m, err
	}
	defer rows.Close()
	for rows.Next() {
		var hour int64
		var room, private int
		if err := rows.Scan(&hour, &room, &private); err != nil {
			return m, err
		}
		at := id.Epoch.Add(time.Duration(hour) * time.Hour)
		if i := int(at.Sub(first) / time.Hour); i >= 0 && i < 24 {
			m.PerHour[i].Room, m.PerHour[i].Private = room, private
			m.Room24h += room
			m.Private24h += private
		}
	}
	return m, rows.Err()
}

func (s *Service) safety(ctx context.Context) (Safety, error) {
	sf := Safety{Reasons7d: map[string]int{}}
	err := s.db.QueryRowContext(ctx, `
		SELECT (SELECT COUNT(*) FROM reports WHERE status = 'open'),
		       (SELECT COUNT(*) FROM users WHERE banned_until > CURRENT_TIMESTAMP),
		       (SELECT COUNT(*) FROM users WHERE muted_until > CURRENT_TIMESTAMP),
		       (SELECT COUNT(*) FROM ip_bans WHERE expires_at > CURRENT_TIMESTAMP)`).
		Scan(&sf.OpenReports, &sf.Banned, &sf.Muted, &sf.IPBans)
	if err != nil {
		return sf, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT reason, COUNT(*) FROM reports
		WHERE created_at >= datetime('now', '-7 days') GROUP BY reason`)
	if err != nil {
		return sf, err
	}
	defer rows.Close()
	for rows.Next() {
		var reason string
		var n int
		if err := rows.Scan(&reason, &n); err != nil {
			return sf, err
		}
		sf.Reasons7d[reason] = n
	}
	return sf, rows.Err()
}

func (s *Service) countries(ctx context.Context) ([]CountryCount, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT COALESCE(country_code, ''), COUNT(*) FROM users
		WHERE created_at >= datetime('now', '-7 days')
		GROUP BY 1 ORDER BY 2 DESC LIMIT 10`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []CountryCount{}
	for rows.Next() {
		var c CountryCount
		if err := rows.Scan(&c.Country, &c.Signups); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

// Mute is one person who cannot write right now.
type Mute struct {
	UserID uint64    `json:"user_id"`
	Until  time.Time `json:"until"`
}

// maxMutes bounds the list; far more than are ever muted at once.
const maxMutes = 1000

// Mutes lists everyone muted now, for the desk's People page. It is a
// staff-only list because a mute is not something the room should see on
// a person's card.
func (s *Service) Mutes(ctx context.Context) ([]Mute, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, muted_until FROM users WHERE muted_until > CURRENT_TIMESTAMP
		ORDER BY muted_until LIMIT ?`, maxMutes)
	if err != nil {
		return nil, fmt.Errorf("list mutes: %w", err)
	}
	defer rows.Close()
	list := []Mute{}
	for rows.Next() {
		var m Mute
		if err := rows.Scan(&m.UserID, &m.Until); err != nil {
			return nil, fmt.Errorf("scan mute: %w", err)
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

// StaffMember is one row of the staff list.
type StaffMember struct {
	user.Card
	Email string `json:"email"`
}

func (s *Service) Staff(ctx context.Context) ([]StaffMember, error) {
	staff, err := s.staff.ListStaff(ctx)
	if err != nil {
		return nil, err
	}
	list := make([]StaffMember, len(staff))
	for i, u := range staff {
		list[i] = StaffMember{Card: user.ToCard(u, time.Time{})}
		if u.Email != nil {
			list[i].Email = *u.Email
		}
	}
	return list, nil
}

// NewStaff is a validated request to create a staff account.
type NewStaff struct {
	Registration auth.Registration
	Role         user.Role
}

func (s *Service) CreateStaff(ctx context.Context, actor auth.Identity, in NewStaff) (StaffMember, error) {
	u, err := s.creator.CreateStaff(ctx, in.Registration, in.Role)
	if err != nil {
		return StaffMember{}, err
	}
	err = s.audit.Log(ctx, moderation.Action{
		ActorID: actor.UserID, Action: moderation.ActSetRole, TargetUserID: u.ID,
		TargetName: u.Profile.Name, Detail: "created staff account as " + string(in.Role),
	})
	if err != nil {
		return StaffMember{}, err
	}
	m := StaffMember{Card: user.ToCard(u, time.Time{})}
	if u.Email != nil {
		m.Email = *u.Email
	}
	return m, nil
}
