package chat

import (
	"testing"

	"github.com/v3danth/free-chat/internal/user"
)

func TestParseCommand(t *testing.T) {
	tests := []struct {
		raw  string
		want command
		err  error
	}{
		{`{"type":"join","room_id":1}`, joinCmd{room: 1}, nil},
		{`{"type":"leave","room_id":2}`, leaveCmd{room: 2}, nil},
		{`{"type":"chat","room_id":1,"content":"hi"}`, roomSendCmd{room: 1, content: "hi"}, nil},
		{`{"type":"media","room_id":1,"media_id":9}`, nil, errRoomText},
		{`{"type":"dm","to":5,"content":"hey"}`, dmCmd{to: 5, content: "hey"}, nil},
		{`{"type":"block","user_id":5}`, blockCmd{user: 5}, nil},
		{`{"type":"unblock","user_id":5}`, unblockCmd{user: 5}, nil},
		{`{"type":"chat","room_id":1,"content":"   "}`, nil, errEmpty},
		{`{"type":"dm","content":"hey"}`, nil, errTarget},
		{`{"type":"dm","to":5}`, nil, errEmpty},
		{`{"type":"dm","to":5,"media_id":9,"view_once":true}`, dmCmd{to: 5, mediaID: 9, once: true}, nil},
		{`{"type":"chat","room_id":1,"media_id":9,"view_once":true}`, nil, errRoomText},
		{`{"type":"chat","room_id":1,"content":"look","media_id":9}`, nil, errRoomText},
		{`{"type":"dm","to":5,"content":"hi","view_once":true}`, nil, errOnce},
		{`{"type":"join"}`, nil, errRoom},
		{`{"type":"block"}`, nil, errTarget},
		{`{"type":"dance","room_id":1}`, nil, errUnknown},
		{`not json`, nil, errFrame},
	}
	for _, tt := range tests {
		got, err := parseCommand([]byte(tt.raw))
		if got != tt.want || err != tt.err {
			t.Errorf("parseCommand(%s) = (%#v, %v), want (%#v, %v)", tt.raw, got, err, tt.want, tt.err)
		}
	}
}

// TestCompactCard pins the short card form, which the web client reads
// back (web/core/cards.js): the fixed order, the flags, and empty fields at
// the end left off.
func TestCompactCard(t *testing.T) {
	full := user.Card{ID: 7, Kind: user.KindMember, Role: user.RoleModerator, Name: "Asha", Gender: user.GenderFemale,
		Age: 25, Tags: []string{"music"}, About: "hi", Location: "Pune", Country: "IN", HasPhoto: true,
		OnlineSince: 1700000000, KnocksFrom: user.KnocksMembers}
	want := `[7,"Asha","female",25,1700000000,7,["music"],"hi","Pune","IN","members"]`
	if got := string(compactCard(full)); got != want {
		t.Errorf("full card\n got %s\nwant %s", got, want)
	}

	plain := user.Card{ID: 8, Kind: user.KindGuest, Role: user.RoleUser, Name: "kit", Age: 30}
	if got, want := string(compactCard(plain)), `[8,"kit","",30,0,0]`; got != want {
		t.Errorf("plain card\n got %s\nwant %s", got, want)
	}

	admin := plain
	admin.Role, admin.Location = user.RoleAdmin, "Goa"
	if got, want := string(compactCard(admin)), `[8,"kit","",30,0,8,null,"","Goa"]`; got != want {
		t.Errorf("a field after empty ones keeps its place\n got %s\nwant %s", got, want)
	}

	city := plain
	city.City = "Mumbai"
	if got, want := string(compactCard(city)), `[8,"kit","",30,0,0,null,"","","","","Mumbai"]`; got != want {
		t.Errorf("the city comes last, after an empty knocks_from\n got %s\nwant %s", got, want)
	}

	if full, short := len(encode(full)), len(compactCard(full)); short*2 > full {
		t.Errorf("compact card is %d bytes, full %d; want under half", short, full)
	}
}

// TestRoomLineFrame pins the short room line, which the web client reads
// back (web/core/lines.js): the fixed order, and empty fields at the end
// left off.
func TestRoomLineFrame(t *testing.T) {
	text := chatEvent{Type: "chat", ID: 412345678901999, RoomID: 1, SenderID: 41234, Name: "ravi", Content: "hi there", Timestamp: 1}
	if got, want := string(roomLineFrame(text)), `["c",412345678901999,1,41234,"ravi","hi there"]`; got != want {
		t.Errorf("text line\n got %s\nwant %s", got, want)
	}
	photo := text
	photo.Content, photo.Image, photo.Filtered = "", &imageView{MediaID: 9, URL: "/media/t/x/full"}, true
	if got, want := string(roomLineFrame(photo)), `["c",412345678901999,1,41234,"ravi","",{"media_id":9,"url":"/media/t/x/full"},true]`; got != want {
		t.Errorf("photo line\n got %s\nwant %s", got, want)
	}
	if long, short := len(encode(text)), len(roomLineFrame(text)); short*10 > long*7 {
		t.Errorf("short line is %d bytes, the object %d; want at least 30%% less", short, long)
	}
}
