package filter

import "testing"

func TestHasLink(t *testing.T) {
	for _, tc := range []struct {
		text string
		want bool
	}{
		{"see pics at https://bit.ly/3xYz", true},
		{"HTTP://example", true},
		{"go to WWW.pics", true},
		{"see pics at hotpics22.com", true},
		{"Hotpics22.COM!", true},
		{"join t.me/hotgroup22", true},
		{"msg me wa.me/919876543210", true},
		{"bit.ly/abc", true},
		{"linktr.ee/hot", true},
		{"hotpics22．com", true},
		{"hotpics22 dot com", true},
		{"hotpics22 (dot) in", true},
		{"hotpics22 [DOT] net", true},
		// ordinary text
		{"ok.so what now", false},
		{"done.it was fun", false},
		{"i.e. this", false},
		{"e.g. that", false},
		{"it is 3.5km away", false},
		{"version 1.2beta", false},
		{"hotgirl.22", false},
		{"talk to me.", false},
		{"a dot com bubble", true}, // spelled hosts need only a word before
		{"connect the dots, come on", false},
		{"lol...", false},
	} {
		if got := HasLink(tc.text); got != tc.want {
			t.Errorf("HasLink(%q) = %v, want %v", tc.text, got, tc.want)
		}
	}
}

func TestHidePersonal(t *testing.T) {
	for _, tc := range []struct{ text, want string }{
		{"call me 9876543210", "call me [hidden]"},
		{"call me +91 98765 43210 ok", "call me [hidden] ok"},
		{"my number is 98 76 54 32 10", "my number is [hidden]"},
		{"(987) 654-3210", "[hidden]"},
		{"call nine eight seven six five four three two one zero", "call [hidden]"},
		{"Nine Eight 7 6 5 4 3 2 1 0", "[hidden]"},
		{"pay 99 rs to hotgirl@okaxis for pics", "pay 99 rs to [hidden] for pics"},
		{"upi 9876543210@ybl", "upi [hidden]"},
		{"write to hot.girl_22@gmail.com.", "write to [hidden]."},
		// ordinary text
		{"@asha hi", "@asha hi"},
		{"meet @ 5pm", "meet @ 5pm"},
		{"born 12 03 1999", "born 12 03 1999"},
		{"I have one two three ideas", "I have one two three ideas"},
		{"room 1204, 2 people", "room 1204, 2 people"},
	} {
		if got, _ := HidePersonal(tc.text); got != tc.want {
			t.Errorf("HidePersonal(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}

// A close chat may swap numbers, but never links.
func TestApplyCloseKeepsNumbersButRefusesLinks(t *testing.T) {
	f := New(1000, nil)
	if r := f.ApplyClose("call me 9876543210"); r.Content != "call me 9876543210" || r.Blocked {
		t.Errorf("close chat number: %+v", r)
	}
	if r := f.Apply("call me 9876543210"); r.Content != "call me [hidden]" || !r.Filtered {
		t.Errorf("room number: %+v", r)
	}
	if r := f.ApplyClose("see hotpics.com"); !r.Blocked || !r.Link {
		t.Errorf("close chat link: %+v", r)
	}
}

func FuzzHidePersonal(f *testing.F) {
	for _, s := range []string{"call 98765 43210", "a@bc", "nine eight", "+", "x@y."} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		_, _ = HidePersonal(s)
		_ = HasLink(s)
	})
}

var personalLines = []string{
	"hey everyone, anyone else up this late? can't sleep again lol",
	"हाय सब लोग, कैसे हो?",
	"call me on 98765 43210 or pay hotgirl@okaxis, see hotpics dot com",
}

func BenchmarkHasLink(b *testing.B) {
	for b.Loop() {
		for _, s := range personalLines {
			HasLink(s)
		}
	}
}

func BenchmarkHidePersonal(b *testing.B) {
	for b.Loop() {
		for _, s := range personalLines {
			HidePersonal(s)
		}
	}
}
