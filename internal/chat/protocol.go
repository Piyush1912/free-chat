package chat

import (
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/id"
	"github.com/v3danth/free-chat/internal/media"
	"github.com/v3danth/free-chat/internal/mediapath"
	"github.com/v3danth/free-chat/internal/message"
	"github.com/v3danth/free-chat/internal/user"
)

// ---------------------------------------------------------------------------
// Inbound boundary: raw frame → validated command.
// ---------------------------------------------------------------------------

type inbound struct {
	Type    string `json:"type"`
	Hidden  bool   `json:"hidden"`
	RoomID  uint64 `json:"room_id"`
	To      uint64 `json:"to"`
	UserID  uint64 `json:"user_id"`
	Content string `json:"content"`
	MediaID uint64 `json:"media_id"`
	// ViewOnce lets each viewer open the image one time.
	ViewOnce bool `json:"view_once"`
	// Confirm sends a message the word filter flagged, after the sender
	// was asked whether they meant it.
	Confirm bool `json:"confirm"`
}

// command is a closed set of validated client intents.
type command interface{ isCommand() }

type (
	joinCmd     struct{ room uint64 }
	leaveCmd    struct{ room uint64 }
	roomSendCmd struct {
		room    uint64
		content string
		confirm bool
	}
	dmCmd struct {
		to      uint64
		content string
		mediaID uint64
		once    bool
		confirm bool
	}
	blockCmd   struct{ user uint64 }
	unblockCmd struct{ user uint64 }
	// hiddenCmd says the tab is hidden (or back): nobody is reading, so
	// its frames can wait and leave together (fanout BackgroundEvery).
	hiddenCmd   struct{ hidden bool }
	closerCmd   struct{ user uint64 }
	tomorrowCmd struct{ user uint64 }
	declineCmd  struct{ user uint64 }
	letterCmd   struct {
		to      uint64
		content string
		confirm bool
	}
)

func (joinCmd) isCommand()     {}
func (declineCmd) isCommand()  {}
func (leaveCmd) isCommand()    {}
func (roomSendCmd) isCommand() {}
func (dmCmd) isCommand()       {}
func (blockCmd) isCommand()    {}
func (unblockCmd) isCommand()  {}
func (hiddenCmd) isCommand()   {}
func (closerCmd) isCommand()   {}
func (tomorrowCmd) isCommand() {}
func (letterCmd) isCommand()   {}

var (
	errFrame   = apperr.New(apperr.Invalid, "invalid message format")
	errRoom    = apperr.New(apperr.Invalid, "room_id is required")
	errTarget  = apperr.New(apperr.Invalid, "a user id is required")
	errEmpty   = apperr.New(apperr.Invalid, "message text or an image is required")
	errUnknown = apperr.New(apperr.Invalid, "unknown message type")
	errNoText  = apperr.New(apperr.Invalid, "a letter needs words")
	errOnce    = apperr.New(apperr.Invalid, "view once needs a photo")
	// errRoomText keeps photos, GIFs and voice notes out of the public
	// rooms: a stranger should never see a picture they did not ask for.
	// Private chats still take them once both choose to get closer.
	errRoomText = apperr.New(apperr.Unsupported, "rooms are text only; send photos in a private chat")
)

func parseCommand(raw []byte) (command, error) {
	var in inbound
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, errFrame
	}
	hasBody := strings.TrimSpace(in.Content) != "" || in.MediaID != 0
	if in.ViewOnce && in.MediaID == 0 {
		return nil, errOnce
	}

	switch in.Type {
	case "hidden":
		return hiddenCmd{hidden: in.Hidden}, nil
	case "join", "leave":
		if in.RoomID == 0 {
			return nil, errRoom
		}
		if in.Type == "join" {
			return joinCmd{room: in.RoomID}, nil
		}
		return leaveCmd{room: in.RoomID}, nil
	case "chat", "media":
		switch {
		case in.RoomID == 0:
			return nil, errRoom
		case in.MediaID != 0:
			return nil, errRoomText
		case !hasBody:
			return nil, errEmpty
		}
		return roomSendCmd{room: in.RoomID, content: in.Content, confirm: in.Confirm}, nil
	case "dm":
		switch {
		case in.To == 0:
			return nil, errTarget
		case !hasBody:
			return nil, errEmpty
		}
		return dmCmd{to: in.To, content: in.Content, mediaID: in.MediaID, once: in.ViewOnce, confirm: in.Confirm}, nil
	case "letter":
		switch {
		case in.To == 0:
			return nil, errTarget
		case strings.TrimSpace(in.Content) == "":
			return nil, errNoText
		}
		return letterCmd{to: in.To, content: in.Content, confirm: in.Confirm}, nil
	}
	if build, ok := personCommands[in.Type]; ok {
		if in.UserID == 0 {
			return nil, errTarget
		}
		return build(in.UserID), nil
	}
	return nil, errUnknown
}

// personCommands builds the commands whose only argument is another person.
var personCommands = map[string]func(uint64) command{
	"block":    func(id uint64) command { return blockCmd{user: id} },
	"unblock":  func(id uint64) command { return unblockCmd{user: id} },
	"closer":   func(id uint64) command { return closerCmd{user: id} },
	"tomorrow": func(id uint64) command { return tomorrowCmd{user: id} },
	"decline":  func(id uint64) command { return declineCmd{user: id} },
}

// ---------------------------------------------------------------------------
// Outbound boundary: domain values → wire frames.
// ---------------------------------------------------------------------------

// imageView names an image or voice note for whoever its ticket admits.
// A view-once image has no thumbnail: the chat shows a sealed bubble
// instead; a voice note never has one. MediaID lets a viewer report the
// file itself; it opens nothing without the ticket, so it is safe to send.
type imageView struct {
	MediaID  uint64 `json:"media_id"`
	URL      string `json:"url"`
	ThumbURL string `json:"thumb_url,omitempty"`
	Once     bool   `json:"once,omitempty"`
	Animated bool   `json:"animated,omitempty"`
	// Voice notes only: the length, shown before playing.
	Voice      bool `json:"voice,omitempty"`
	DurationMS int  `json:"duration_ms,omitempty"`
}

func imageOf(a media.Attachment, ticket string, once bool) *imageView {
	v := &imageView{
		MediaID: a.ID, URL: mediapath.TicketURL(ticket, mediapath.Full), Once: once,
		Animated: a.Animated, Voice: a.Voice, DurationMS: a.DurationMS,
	}
	if !once && !a.Voice {
		v.ThumbURL = mediapath.TicketURL(ticket, mediapath.Thumb)
	}
	return v
}

type chatEvent struct {
	Type      string     `json:"type"`
	ID        uint64     `json:"id"`
	RoomID    uint64     `json:"room_id"`
	SenderID  uint64     `json:"sender_id"`
	Name      string     `json:"name"`
	Content   string     `json:"content,omitempty"`
	Image     *imageView `json:"image,omitempty"`
	Timestamp int64      `json:"ts"`
	Filtered  bool       `json:"filtered,omitempty"`
	mediaID   uint64     // for moderation lookups; never serialized
}

type dmEvent struct {
	Type      string     `json:"type"`
	ID        uint64     `json:"id"`
	From      uint64     `json:"from"`
	To        uint64     `json:"to"`
	Content   string     `json:"content,omitempty"`
	Image     *imageView `json:"image,omitempty"`
	Timestamp int64      `json:"ts"`
	// Knock marks a first message the recipient has not answered yet.
	Knock    bool `json:"knock,omitempty"`
	Filtered bool `json:"filtered,omitempty"`
}

type roomView struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

// roomsEvent is the room list after an admin opens, renames or closes a room.
type roomsEvent struct {
	Type  string     `json:"type"`
	Rooms []roomView `json:"rooms"`
}

type rateLimitView struct {
	Remaining int   `json:"remaining"`
	ResetIn   int64 `json:"reset_in_seconds"`
}

// paceView is the burst limit, so the client can hold a line back itself
// instead of sending it to be refused.
type paceView struct {
	Lines   int   `json:"lines"`
	Seconds int64 `json:"seconds"`
}

type helloEvent struct {
	Type string    `json:"type"`
	You  user.Self `json:"you"`
	// Online is spliced in by helloFrame, from cards already encoded.
	Rooms     []roomView    `json:"rooms"`
	RateLimit rateLimitView `json:"rate_limit"`
	Pace      *paceView     `json:"pace,omitempty"`
	// Doors are this user's private chats that survive a reconnect.
	Doors []doorView `json:"doors"`
	// Places are this user's place rooms, city first; the server has put
	// them in these and the main room. FirstRoom is the one to show first.
	Places   []roomView `json:"places,omitempty"`
	TagRooms []roomView `json:"tag_rooms,omitempty"`
	// In is every room this connection starts in: the main room, own
	// rooms not left, and other rooms joined before (choices.go).
	In        []uint64 `json:"in"`
	FirstRoom uint64   `json:"first_room"`
	// LetterTo are the members whose chat with this user ended less than
	// a day ago, who may still get one letter (ended.go).
	LetterTo []letterToView `json:"letter_to,omitempty"`
	// Busy is when the first of Places with enough samples is busiest.
	Busy *busyView `json:"busy,omitempty"`
}

// letterToView is someone a letter may still go to after a chat ended,
// until Until (Unix seconds).
type letterToView struct {
	ID    uint64 `json:"id"`
	Name  string `json:"name"`
	Until int64  `json:"until"`
}

// busyView is the busiest hours of place room PlaceID, as UTC hours of
// the day: from FromUTC up to, not including, ToUTC (which may wrap past
// midnight).
type busyView struct {
	PlaceID uint64 `json:"place_id"`
	FromUTC int    `json:"from_utc"`
	ToUTC   int    `json:"to_utc"`
}

type doorView struct {
	With uint64 `json:"with"`
	Open bool   `json:"open"`
	// KnockedByMe: still a knock, sent by this user (waiting on them).
	KnockedByMe bool `json:"knocked_by_me,omitempty"`
	// Knock is the waiting knock, so a reload shows it again.
	Knock *knockView `json:"knock,omitempty"`
	ladderView
	// Peer carries their photo once both are close, as closer does.
	Peer *user.Revealed `json:"peer,omitempty"`
	// Away: they dropped off and their chat waits for them (RejoinGrace).
	// Card is theirs, since they are missing from the online list.
	Away bool            `json:"away,omitempty"`
	Card json.RawMessage `json:"card,omitempty"`
}

type knockView struct {
	ID        uint64 `json:"id"`
	From      uint64 `json:"from"`
	Content   string `json:"content"`
	Timestamp int64  `json:"ts"`
}

// ladderView is how far an open chat has climbed the reveal ladder: each
// side asks to get closer, and only both asking shares photos.
type ladderView struct {
	AskedByMe   bool `json:"asked_by_me,omitempty"`
	AskedByThem bool `json:"asked_by_them,omitempty"`
	Close       bool `json:"close,omitempty"`
}

type closerEvent struct {
	Type string `json:"type"`
	With uint64 `json:"with"`
	ladderView
	// Peer carries the photo once both sides are close.
	Peer *user.Revealed `json:"peer,omitempty"`
}

// doorClosedEvent ends a door. Reason is "declined" for a knock turned
// down, or "left" when the other person did not come back in time.
// LetterUntil (Unix seconds) is set when a letter may still follow the
// ended chat, until then.
type doorClosedEvent struct {
	Type        string `json:"type"`
	With        uint64 `json:"with"`
	Reason      string `json:"reason"`
	ByMe        bool   `json:"by_me,omitempty"`
	LetterUntil int64  `json:"letter_until,omitempty"`
}

type tomorrowEvent struct {
	Type string `json:"type"`
	From uint64 `json:"from"`
}

type letterEvent struct {
	Type    string `json:"type"`
	ID      uint64 `json:"id"`
	From    uint64 `json:"from"`
	Name    string `json:"name"`
	Content string `json:"content"`
	SentAt  int64  `json:"sent_at"`
}

type letterSentEvent struct {
	Type      string `json:"type"`
	To        uint64 `json:"to"`
	DeliverAt int64  `json:"deliver_at"`
}

type presenceEvent struct {
	Type   string          `json:"type"`
	Event  string          `json:"event"` // "join" (also re-join), "update", "leave"
	UserID uint64          `json:"user_id"`
	User   json.RawMessage `json:"user,omitempty"` // an encoded user.Card
}

type historyEvent struct {
	Type     string      `json:"type"`
	RoomID   uint64      `json:"room_id"`
	Messages []chatEvent `json:"messages"` // newest first
}

type doorEvent struct {
	Type string        `json:"type"`
	With user.Revealed `json:"with"`
}

// viewedEvent tells a sender (and the viewer's other tabs) that a
// view-once image was opened; as "captured", that the viewer may have
// taken a screenshot of an image.
type viewedEvent struct {
	Type      string `json:"type"`
	MessageID uint64 `json:"id"`
	By        uint64 `json:"by"`
}

type removedEvent struct {
	Type      string `json:"type"`
	MessageID uint64 `json:"message_id"`
}

type noticeEvent struct {
	Type  string `json:"type"`
	Code  string `json:"code"`
	Text  string `json:"text"`
	Until int64  `json:"until,omitempty"`
}

type errorEvent struct {
	Type  string `json:"type"`
	Error string `json:"error"`
	Code  string `json:"code,omitempty"`
}

var codeByKind = map[apperr.Kind]string{
	apperr.Invalid:      "INVALID",
	apperr.Unauthorized: "UNAUTHORIZED",
	apperr.Forbidden:    "FORBIDDEN",
	apperr.NotFound:     "NOT_FOUND",
	apperr.Conflict:     "CONFLICT",
	apperr.TooLarge:     "TOO_LARGE",
	apperr.Unsupported:  "UNSUPPORTED",
	apperr.RateLimited:  "RATE_LIMITED",
	apperr.Gone:         "GONE",
	apperr.Paused:       "PAUSED",
}

func roomEvent(m message.Message, img *imageView, filtered bool) chatEvent {
	return chatEvent{
		Type:      "chat",
		ID:        m.ID,
		RoomID:    m.RoomID,
		SenderID:  m.SenderID,
		Name:      m.SenderName,
		Content:   m.Body,
		Image:     img,
		Timestamp: id.Time(m.ID).Unix(),
		Filtered:  filtered,
		mediaID:   m.MediaID,
	}
}

func directEvent(m message.Message, img *imageView, knock, filtered bool) dmEvent {
	return dmEvent{
		Type:      "dm",
		ID:        m.ID,
		From:      m.SenderID,
		To:        m.RecipientID,
		Content:   m.Body,
		Image:     img,
		Timestamp: id.Time(m.ID).Unix(),
		Knock:     knock,
		Filtered:  filtered,
	}
}

func historyFrame(room uint64, oldestFirst []chatEvent) []byte {
	msgs := make([]chatEvent, len(oldestFirst))
	for i, ev := range oldestFirst {
		msgs[len(msgs)-1-i] = ev
	}
	return encode(historyEvent{Type: "history", RoomID: room, Messages: msgs})
}

// helloFrame encodes hello with the online cards spliced in as they are.
// Each card was encoded when it last changed; json.Marshal would re-validate
// every byte of them, which was most of an arrival's cost at 1000 online,
// paid while the hub is locked.
// Card flags in compactCard.
const (
	cardMember = 1 << iota
	cardHasPhoto
	cardModerator
	cardAdmin
)

// compactCard is a Card as the people list and presence notices send it:
// a JSON array in a fixed order, [id, name, gender, age, online_since,
// flags, tags, about, location, country, knocks_from, city], with empty
// fields at the end left off and the kind, role and photo packed into
// flags. An empty field before a set one keeps its place ("" or null). A
// newcomer gets everyone's card and every notice goes to everyone; at
// 12,000 people the objects were 1.5 MB per join, and the keys were most
// of it. There is no face address: the browser draws faces from the name
// and gender (web/core/face.js). It turns this back into a Card
// (web/core/cards.js, cardFromCompact).
func compactCard(c user.Card) []byte {
	flags := 0
	if c.Kind == user.KindMember {
		flags |= cardMember
	}
	if c.HasPhoto {
		flags |= cardHasPhoto
	}
	switch c.Role {
	case user.RoleModerator:
		flags |= cardModerator
	case user.RoleAdmin:
		flags |= cardAdmin
	}
	fields := []any{c.ID, c.Name, c.Gender, c.Age, c.OnlineSince, flags,
		c.Tags, c.About, c.Location, c.Country, c.KnocksFrom, c.City}
	last := len(fields)
	for last > 6 && isEmptyField(fields[last-1]) {
		last--
	}
	return encode(fields[:last])
}

func isEmptyField(v any) bool {
	switch v := v.(type) {
	case []string:
		return len(v) == 0
	case string:
		return v == ""
	case user.KnockPolicy:
		return v == ""
	case bool:
		return !v
	case *imageView:
		return v == nil
	}
	return false
}

// roomLineFrame is a room line as it goes to everyone in the room: a JSON
// array, ["c", id, room_id, sender_id, name, content, image, filtered],
// with empty fields at the end left off. Every member gets every line, so
// key names were multiplied by the room: as an object a line was 165 bytes
// for 38 of text, as an array it is about 95. There is no time: the id
// holds it (id.Time), and the browser reads it from there
// (web/core/lines.js). History still sends whole objects; it goes once,
// to one person.
func roomLineFrame(ev chatEvent) []byte {
	fields := []any{"c", ev.ID, ev.RoomID, ev.SenderID, ev.Name, ev.Content, ev.Image, ev.Filtered}
	last := len(fields)
	for last > 5 && isEmptyField(fields[last-1]) {
		last--
	}
	return encode(fields[:last])
}

func presenceFrame(event string, userID uint64, card json.RawMessage) []byte {
	return encode(presenceEvent{Type: "presence", Event: event, UserID: userID, User: card})
}

func noticeFrame(code, text string, until time.Time) []byte {
	ev := noticeEvent{Type: "notice", Code: code, Text: text}
	if !until.IsZero() {
		ev.Until = until.Unix()
	}
	return encode(ev)
}

// errorFrame exposes client-safe errors verbatim and hides everything else.
func errorFrame(err error) []byte {
	if errors.Is(err, errReconsider) {
		return encode(errorEvent{Type: "error", Error: errReconsider.Msg, Code: "RECONSIDER"})
	}
	if e, ok := apperr.As(err); ok {
		return encode(errorEvent{Type: "error", Error: e.Msg, Code: codeByKind[e.Kind]})
	}
	slog.Error("websocket internal error", "err", err)
	return encode(errorEvent{Type: "error", Error: "internal server error", Code: "INTERNAL"})
}

// awakeFrame answers a tab coming back into view (hiddenCmd), proof the
// socket still works. Built once: it never changes.
var awakeFrame = []byte(`{"type":"awake"}`)

func encode(v any) []byte {
	// Every frame type is a plain struct of strings, numbers and slices of
	// such, which json.Marshal cannot fail on.
	data, _ := json.Marshal(v)
	return data
}
