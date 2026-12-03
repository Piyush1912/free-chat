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
		{`{"type":"media","room_id":1,"media_id":9}`, roomSendCmd{room: 1, mediaID: 9}, nil},
		{`{"type":"dm","to":5,"content":"hey"}`, dmCmd{to: 5, content: "hey"}, nil},
		{`{"type":"block","user_id":5}`, blockCmd{user: 5}, nil},
		{`{"type":"unblock","user_id":5}`, unblockCmd{user: 5}, nil},
		{`{"type":"chat","room_id":1,"content":"   "}`, nil, errEmpty},
		{`{"type":"dm","content":"hey"}`, nil, errTarget},
		{`{"type":"dm","to":5}`, nil, errEmpty},
		{`{"type":"dm","to":5,"media_id":9,"view_once":true}`, dmCmd{to: 5, mediaID: 9, once: true}, nil},
		{`{"type":"chat","room_id":1,"media_id":9,"view_once":true}`, roomSendCmd{room: 1, mediaID: 9, once: true}, nil},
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

// TestCompactCard pins hello's short card form, which the web client reads
// back (web/core/cards.js): the fixed order, the flags, and empty fields at
// the end left off.
func TestCompactCard(t *testing.T) {
	full := user.Card{ID: 7, Kind: user.KindMember, Role: user.RoleModerator, Name: "Asha", Gender: user.GenderFemale,
		Age: 25, Tags: []string{"music"}, About: "hi", Location: "Pune", Country: "IN", HasPhoto: true,
		OnlineSince: 1700000000, Avatar: "/avatar/v3/female/asha", AvatarTier: "rare", KnocksFrom: user.KnocksMembers}
	want := `[7,"Asha","female",25,1700000000,"/avatar/v3/female/asha","rare",7,["music"],"hi","Pune","IN","members"]`
	if got := string(compactCard(full)); got != want {
		t.Errorf("full card\n got %s\nwant %s", got, want)
	}

	plain := user.Card{ID: 8, Kind: user.KindGuest, Role: user.RoleUser, Name: "kit", Age: 30,
		Avatar: "/avatar/v3/unset/kit", AvatarTier: "common"}
	if got, want := string(compactCard(plain)), `[8,"kit","",30,0,"/avatar/v3/unset/kit","common",0]`; got != want {
		t.Errorf("plain card\n got %s\nwant %s", got, want)
	}

	admin := plain
	admin.Role, admin.Location = user.RoleAdmin, "Goa"
	if got, want := string(compactCard(admin)), `[8,"kit","",30,0,"/avatar/v3/unset/kit","common",8,null,"","Goa"]`; got != want {
		t.Errorf("a field after empty ones keeps its place\n got %s\nwant %s", got, want)
	}

	if full, short := len(encode(full)), len(compactCard(full)); short*2 > full {
		t.Errorf("compact card is %d bytes, full %d; want under half", short, full)
	}
}
