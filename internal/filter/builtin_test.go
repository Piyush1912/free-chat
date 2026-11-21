package filter

import "testing"

func TestBuiltinRules(t *testing.T) {
	f := New(1000, []Rule{{Word: "darn", Action: Mask}, {Word: "prick", Action: Mask}})
	tests := []struct {
		name, in, want string
		blocked        bool
	}{
		{"insult turns silly", "you bitch", "you biscuit", false},
		{"case is kept", "BITCH. Slut!", "BISCUIT. Sweet pea!", false},
		{"only whole words", "bitchin scuntthorpe", "bitchin scuntthorpe", false},
		{"moderator rule wins", "you prick", "you p****", false},
		{"masked and swapped together", "darn bastard", "d*** bean", false},
		{"slur refused", "you retard", "you retard", true},
		{"app name", "add me on insta", "add me on [hidden]", false},
		{"look-alikes", "my sn@p is x and 1nsta y", "my [hidden] is x and [hidden] y", false},
		{"spaced out", "find me on s n a p c h a t ok", "find me on [hidden] ok", false},
		{"split name", "what's app me", "[hidden] me", false},
		{"two apps", "discord or telegram", "[hidden] or [hidden]", false},
		{"ordinary words stay", "instant snapshot of the kitchen", "instant snapshot of the kitchen", false},
		{"mentions stay", "@ravi hi", "@ravi hi", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := f.Apply(tt.in)
			if r.Blocked != tt.blocked {
				t.Fatalf("Blocked = %v, want %v", r.Blocked, tt.blocked)
			}
			if !tt.blocked && r.Content != tt.want {
				t.Errorf("Apply(%q) = %q, want %q", tt.in, r.Content, tt.want)
			}
			if !tt.blocked && r.Filtered != (tt.in != tt.want) {
				t.Errorf("Filtered = %v, want %v", r.Filtered, tt.in != tt.want)
			}
		})
	}
}

// Close chats may swap app names; everything else still applies.
func TestApplyCloseKeepsAppNames(t *testing.T) {
	f := New(1000, nil)
	if got := f.ApplyClose("my snap, you bitch").Content; got != "my snap, you biscuit" {
		t.Errorf("ApplyClose = %q", got)
	}
	if !f.ApplyClose("retard").Blocked {
		t.Error("slurs are refused in close chats too")
	}
}

// A swapped insult is not a violation: the sender is not asked to
// reconsider, the message just goes out silly.
func TestSwapIsNotAViolation(t *testing.T) {
	if r := New(1000, nil).Apply("bitch"); len(r.Violations) != 0 {
		t.Errorf("Violations = %v", r.Violations)
	}
}
