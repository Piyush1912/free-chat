package chat

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/busy"
	"github.com/v3danth/free-chat/internal/fanout"
	"github.com/v3danth/free-chat/internal/filter"
	"github.com/v3danth/free-chat/internal/geo"
	"github.com/v3danth/free-chat/internal/id"
	"github.com/v3danth/free-chat/internal/karma"
	"github.com/v3danth/free-chat/internal/letters"
	"github.com/v3danth/free-chat/internal/media"
	"github.com/v3danth/free-chat/internal/mediaticket"
	"github.com/v3danth/free-chat/internal/message"
	"github.com/v3danth/free-chat/internal/ratelimit"
	"github.com/v3danth/free-chat/internal/rooms"
	"github.com/v3danth/free-chat/internal/user"
)

const dbTimeout = 5 * time.Second

var (
	errNoRoom       = apperr.New(apperr.NotFound, "that room does not exist")
	errNotInRoom    = apperr.New(apperr.Forbidden, "join the room before sending to it")
	errRateLimited  = apperr.New(apperr.RateLimited, "slow down, you are sending too fast")
	errMuted        = apperr.New(apperr.Forbidden, "you are muted for now")
	errBlockedWords = apperr.New(apperr.Invalid, "your message contains words that are not allowed")
	errLink         = apperr.New(apperr.Invalid, "links to other websites are not allowed on Drift. Send more and you will be muted")
	errUnavailable  = apperr.New(apperr.NotFound, "this person is not available")
	errSelf         = apperr.New(apperr.Invalid, "you cannot do that to yourself")
	errWaitReply    = apperr.New(apperr.Forbidden, "wait for them to reply before sending more")
	errKnockImage   = apperr.New(apperr.Forbidden, "you can send photos and voice notes once they reply")
	errPhotoLater   = apperr.New(apperr.Forbidden, "photos and voice notes open up once you both choose to get closer")
	errNoKnocks     = apperr.New(apperr.Forbidden, "they are not taking knocks right now")
	errMembersOnly  = apperr.New(apperr.Forbidden, "they only take knocks from members")
	errWomenOnly    = apperr.New(apperr.Forbidden, "they only take knocks from women")
	errMenOnly      = apperr.New(apperr.Forbidden, "they only take knocks from men")
	errTooManyKnock = apperr.New(apperr.RateLimited, "you have knocked on a lot of people; give them time to answer")
	errNotOpen      = apperr.New(apperr.Forbidden, "you need an open chat with them first")
	errNoKnock      = apperr.New(apperr.NotFound, "there is no knock from them to decline")
	errDeclined     = apperr.New(apperr.Forbidden, "they passed on this chat")
	errLetterKinds  = apperr.New(apperr.Forbidden, "letters are for members writing to members")
	errAway         = apperr.New(apperr.Forbidden, "they stepped away for a moment; this was not sent, try again when they are back")
	// errReconsider asks the sender whether a flagged message is what they
	// meant; sending it again with confirm goes through.
	errReconsider = apperr.New(apperr.Invalid, "this might land badly. Send it anyway?")
)

type Writer interface {
	Enqueue(message.Message) bool
}

type Attacher interface {
	Attach(ctx context.Context, mediaID, owner uint64) (media.Attachment, error)
}

type Presence interface {
	Touch(ctx context.Context, id uint64) error
}

// Muter saves a mute, so leaving and coming back does not lift it.
type Muter interface {
	SetMute(ctx context.Context, id uint64, until *time.Time) error
}

type Blocks interface {
	Between(ctx context.Context, user uint64) (map[uint64]struct{}, error)
	Add(ctx context.Context, blocker, blocked uint64) (added bool, err error)
	Remove(ctx context.Context, blocker, blocked uint64) error
}

// Letterbox stores letters until they are due.
type Letterbox interface {
	Send(ctx context.Context, l letters.Letter) error
}

type Deps struct {
	Writer  Writer
	IDs     *id.Generator
	Media   Attacher
	Users   Presence
	Mutes   Muter // nil keeps automatic mutes in memory only
	Blocks  Blocks
	Limiter *ratelimit.Limiter
	// KnockLimiter caps new chats per sender, so one person cannot open on
	// everyone in the room at once.
	KnockLimiter *ratelimit.Limiter
	// BurstLimiter caps messages over a few seconds, on top of Limiter, so
	// a sender's minute of messages cannot arrive all at once. Nil means
	// none (most tests send faster than a person).
	BurstLimiter *ratelimit.Limiter
	// CommandLimiter caps every command that is not a message (joining,
	// blocking, asking to get closer, "tomorrow"), so one client cannot
	// flood a peer with frames or the database with writes. Nil uses
	// defaultCommandRate.
	CommandLimiter *ratelimit.Limiter
	Filter         *filter.Live
	HistoryLimit   int
	Letters        Letterbox
	// Choices saves the rooms people left or joined, so a restart keeps
	// them; nil keeps them in memory only.
	Choices ChoiceStore
	// Tickets sign who may open each image the hub sends.
	Tickets *mediaticket.Signer
	// LetterDelay is how long a letter takes to arrive.
	LetterDelay time.Duration
	// PresenceEvery batches join, card and leave notices (see presence.go);
	// zero sends each at once. RunPresence must run when it is set.
	PresenceEvery time.Duration
	// RejoinGrace is how long a person's private chats wait for them after
	// their last socket closes. Zero uses defaultRejoinGrace.
	RejoinGrace time.Duration
	// Fanout writes every socket from one shared goroutine (fanout.go)
	// instead of a writer goroutine each; FanoutMode picks io_uring or plain
	// writes. If the sender cannot start, the hub logs why and uses a
	// writer per socket.
	Fanout     bool
	FanoutMode fanout.Mode
	// EpollReads reads the shared sender's sockets from one epoll loop
	// (Linux only) instead of a goroutine each; off until load-tested.
	EpollReads bool
	// CheckDevice looks at the device signals a browser sent with its
	// socket (internal/device) before it is accepted: it bans the account
	// at once when the browser is a banned one, and reports so; otherwise
	// it records the signals. Nil checks nothing.
	CheckDevice func(ctx context.Context, u user.User, id, print string) (banned bool)
	// Place finds where an address is (internal/geo), and PlaceRooms opens
	// and closes the rooms for those places (places.go). Either nil means
	// no place rooms: everyone is in the main room only.
	Place      func(ip string) geo.Place
	PlaceRooms PlaceRooms
	// Karma records what people do for their trust score (internal/karma);
	// nil records nothing.
	Karma KarmaRecorder
	// KarmaTimeUnit is the time in the room worth one karma.TimeOnline
	// (default 10 minutes; shorter in tests).
	KarmaTimeUnit time.Duration
}

// defaultRejoinGrace covers a reload (a second or two) and a dropped
// phone connection: the client retries after 0.5, 1, 2, 4, 8 and 15
// seconds, about 30 seconds in all, so 45 seconds leaves room for a slow
// last try. Longer would keep a chat open with someone who has really gone.
const defaultRejoinGrace = 45 * time.Second

// Hub is the only mutable shared state for live connections. Everything
// below mu, including each Client's guarded fields, is accessed with it held.
type Hub struct {
	Deps

	stats    hubStats
	presence presenceQueue
	sender   *fanout.Sender // nil: a writer goroutine per socket
	// reader reads the sender's sockets from one epoll loop; nil off
	// Linux or without a sender, and each socket then has a reader.
	reader *fanout.Reader
	// people is the list of everyone online as newcomers get it, shared by
	// all who join until the next presence flush (people.go). peopleGen
	// counts flushes, or every change when presence is not batched.
	people    *peopleShare
	peopleGen uint64
	// senderLag is the shared sender's Lag, which busy reads; nil without a
	// sender. Tests replace it to look busy.
	senderLag func() time.Duration

	mu      sync.RWMutex
	clients map[uint64]*Client
	rooms   map[uint64]*room
	order   []uint64 // live room ids, ascending
	// roomList is order with names, as hello sends it. It is replaced, never
	// changed in place, so a hello can send it without copying.
	roomList []roomView
	// placeRooms maps a place ("IN", "IN/Mumbai") to its open room.
	placeRooms map[string]uint64
	// choices are the rooms each person left or joined (choices.go).
	choices map[uint64]roomChoice
	doors   map[pair]*door
	// declined maps a pair to whoever declined the other's knock, so the
	// knocker cannot knock again until one of them leaves.
	declined map[pair]uint64
	// absent holds people whose last socket closed less than RejoinGrace
	// ago and who still have chats, keyed by user id. Every door's two
	// people are each in clients or in absent.
	absent map[uint64]*absence
	// spamMuted counts each person's spam mutes in a row, keyed by user
	// id, so a reconnect does not reset it and the next mute is longer.
	spamMuted map[uint64]spamStrikes
	// ended holds, per member, the chats with other members that ended
	// less than letterWindow ago, oldest first (ended.go).
	ended map[uint64][]endedChat
	// busyHours is each place's busiest hours, keyed like placeRooms, for
	// hello (SetBusy). It is replaced whole, never changed in place.
	busyHours map[string]busy.Window
	// closed is set by Close: sockets that end during shutdown start no grace
	// period, or they would outlive the hub as timers.
	closed bool
}

// absence keeps what a person left behind while they may still come back:
// a reload or a dropped connection must not end their chats.
type absence struct {
	// last is their closed connection: its card and photo answer a peer's
	// hello, and its run of repeated lines carries over, so reconnecting
	// does not reset the spam count.
	last *Client
	// timer ends their chats when the grace period runs out.
	timer *time.Timer
}

// NewHub starts with the live rooms and their recent messages (newest
// first, as the repository returns them), so joining never reads the database.
func NewHub(d Deps, live []rooms.Room, recent map[uint64][]message.Entry) *Hub {
	if d.CommandLimiter == nil {
		d.CommandLimiter = ratelimit.New(defaultCommandRate)
	}
	h := &Hub{
		Deps:       d,
		clients:    make(map[uint64]*Client),
		rooms:      make(map[uint64]*room),
		placeRooms: make(map[string]uint64),
		choices:    make(map[uint64]roomChoice),
		doors:      make(map[pair]*door),
		declined:   make(map[pair]uint64),
		absent:     make(map[uint64]*absence),
		spamMuted:  make(map[uint64]spamStrikes),
		ended:      make(map[uint64][]endedChat),
	}
	if h.RejoinGrace <= 0 {
		h.RejoinGrace = defaultRejoinGrace
	}
	if d.Fanout {
		if h.sender = newFanout(&h.stats, d.FanoutMode); h.sender != nil {
			h.senderLag = h.sender.Lag
			if d.EpollReads {
				h.reader = newReader()
			}
		}
	}
	for _, r := range live {
		h.addRoomLocked(r)
		rm := h.rooms[r.ID]
		entries := recent[r.ID]
		for i := len(entries) - 1; i >= 0; i-- {
			rm.push(h.entryEvent(entries[i]), d.HistoryLimit)
		}
	}
	h.roomList = h.roomListLocked()
	return h
}

// defaultCommandRate lets a person act at a human pace (a few blocks or
// room changes in a row) while capping a script at two commands a second.
var defaultCommandRate = ratelimit.Config{Rate: 20, Window: 10 * time.Second}

// dispatch runs one command. Messages spend the message limit in prepare,
// after the filter, so being asked to reconsider never costs one; every
// other command spends the command limit here.
func (h *Hub) dispatch(c *Client, cmd command) error {
	if !isMessage(cmd) && !h.CommandLimiter.Allow(c.id()) {
		return errRateLimited
	}
	return h.run(c, cmd)
}

func isMessage(cmd command) bool {
	switch cmd.(type) {
	case roomSendCmd, dmCmd, letterCmd:
		return true
	}
	return false
}

func (h *Hub) run(c *Client, cmd command) error {
	switch cmd := cmd.(type) {
	case joinCmd:
		if err := h.join(c, cmd.room); err != nil {
			return err
		}
		h.mu.Lock()
		h.rememberChoiceLocked(c.id(), cmd.room, true)
		h.mu.Unlock()
		h.saveChoice(c.id(), cmd.room, true)
		return nil
	case leaveCmd:
		if cmd.room == rooms.Main {
			return nil // everyone can always talk in the main room
		}
		h.mu.Lock()
		h.leaveLocked(c, cmd.room)
		h.rememberChoiceLocked(c.id(), cmd.room, false)
		h.mu.Unlock()
		h.saveChoice(c.id(), cmd.room, false)
		return nil
	case hiddenCmd:
		if c.fan != nil {
			c.fan.SetBackground(cmd.hidden)
		}
		if !cmd.hidden {
			// The tab is back in view: answer at once, so a page whose
			// socket died while it slept finds out and reconnects.
			c.deliver(awakeFrame)
		}
		return nil
	case roomSendCmd:
		return h.sendRoom(c, cmd)
	case dmCmd:
		return h.sendDM(c, cmd)
	case blockCmd:
		return h.block(c, cmd.user)
	case unblockCmd:
		return h.unblock(c, cmd.user)
	case closerCmd:
		return h.askCloser(c, cmd.user)
	case tomorrowCmd:
		return h.promiseTomorrow(c, cmd.user)
	case declineCmd:
		return h.decline(c, cmd.user)
	case letterCmd:
		return h.sendLetter(c, cmd)
	}
	return errUnknown
}

func (h *Hub) touch(userID uint64) {
	if err := h.withDB(func(ctx context.Context) error { return h.Users.Touch(ctx, userID) }); err != nil {
		slog.Warn("touch user", "user", userID, "err", err)
	}
}

func (h *Hub) withDB(fn func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()
	return fn(ctx)
}

// KarmaRecorder takes karma events without waiting (karma.Recorder).
type KarmaRecorder interface {
	Add(user uint64, e karma.Event)
	AddBy(user uint64, e karma.Event, actor uint64)
}

// karma records that user did e, when there is a recorder.
func (h *Hub) karma(user uint64, e karma.Event) {
	if h.Karma != nil {
		h.Karma.Add(user, e)
	}
}

// karmaBy records that actor caused e for user, for events that count
// once per person (karma.Rule Distinct).
func (h *Hub) karmaBy(user uint64, e karma.Event, actor uint64) {
	if h.Karma != nil {
		h.Karma.AddBy(user, e, actor)
	}
}
