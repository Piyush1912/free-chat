package filter

import "testing"

// Ways people dress a word up to get it past the filter. Each must still
// be caught; the shown text keeps its own letters.
func TestEvasionsAreCaught(t *testing.T) {
	f := New(1000, []Rule{{Word: "darn", Action: Mask}, {Word: "scam", Action: Block}})
	blocked := []string{
		"ni\u200bgger",                         // zero-width space
		"ni\u200dgg\u2060er",                   // joiner and word joiner
		"nig\u00adger",                         // soft hyphen
		"\uff4e\uff49\uff47\uff47\uff45\uff52", // full-width
		"n\u0456gg\u0435r",                     // Cyrillic i and e
		"n1gg3r",
		"niggerrr",
		"NIGGER",
		"n i g g e r",
		"n-i-g-g-e-r",
		"n . i . g . g . e . r",
		"you n i g g e r ok",
		"retard123",
		"s c a m",
		"s\u200bcam",
		"5cam",
		"sc\u0430m", // Cyrillic a in a moderator's word
	}
	for _, in := range blocked {
		if !f.Apply(in).Blocked {
			t.Errorf("Apply(%q) was not blocked", in)
		}
	}

	masked := map[string]string{
		"d\u200barn it": "d**** it",
		"daaarn":        "d*****",
		"\uff44arn":     "\uff44***",
	}
	for in, want := range masked {
		if got := f.Apply(in).Content; got != want {
			t.Errorf("Apply(%q) = %q, want %q", in, got, want)
		}
	}

	hidden := []string{
		"sn\u200bap",
		"\uff53\uff4e\uff41\uff50",
		"\u0455n\u0430\u0440", // Cyrillic s, a and p
		"s - n - a - p",
		"snap123",
		"@snapchat",
		"mysnap",
		"telegrm",
		"snaaap",
		"whatsapp",
		"whatsaaapp",
		"faceb00k",
		"1nsta",
	}
	for _, in := range hidden {
		if got := f.Apply("find me on " + in + " ok").Content; got != "find me on [hidden] ok" {
			t.Errorf("Apply(%q) = %q", in, got)
		}
	}
}

// Ordinary words and other scripts must pass untouched.
func TestOrdinaryTextIsLeftAlone(t *testing.T) {
	f := New(1000, []Rule{{Word: "darn", Action: Mask}, {Word: "scam", Action: Block}, {Word: "\u0915\u092e\u0940\u0928\u093e", Action: Mask}})
	clean := []string{
		"Scunthorpe and Penistone are towns",
		"an assessment of the classic bass",
		"I live in Niger, near Nigeria",           // repeated letters only stretch a word, never shorten it
		"snapshot of the kitchen, instant coffee", // app names count as whole words only
		"a b c d e f g",
		"I am a fan of scampi and scams-free deals",
		"room 101, 7 pm, 2 of us",
		"\u0939\u093e\u092f \u0938\u092c \u0932\u094b\u0917, \u0915\u0948\u0938\u0947 \u0939\u094b?", // Hindi with matras
		"\u0915\u092e\u093e\u0928\u093e \u0905\u091a\u094d\u091b\u093e \u0939\u0948",                 // a word one vowel sign away from a masked word
		"\u043f\u0440\u0438\u0432\u0435\u0442, \u043a\u0430\u043a \u0434\u0435\u043b\u0430?",         // Russian
		"caf\u00e9 cr\u00e8me br\u00fbl\u00e9e",
		"\U0001F468\u200d\U0001F469\u200d\U0001F467 family",
		"my snapshot and my instant noodles",
		"oh I see, darned socks",
	}
	for _, in := range clean {
		if r := f.Apply(in); r.Filtered || r.Content != in {
			t.Errorf("Apply(%q) = %+v, want it untouched", in, r)
		}
	}
}

// Every message passes Apply; a clean one must not allocate, whatever
// its script.
func TestApplyDoesNotAllocateOnCleanText(t *testing.T) {
	f := New(1000, []Rule{{Word: "darn", Action: Mask}, {Word: "telegram.me", Action: Block}})
	lines := []string{
		"hey everyone, anyone else up this late? can't sleep again lol",
		"\u0939\u093e\u092f \u0938\u092c \u0932\u094b\u0917, \u0915\u0948\u0938\u0947 \u0939\u094b?",
		"I am a b c and \uff46\uff55\uff4c\uff4c width",
	}
	for _, line := range lines {
		if allocs := testing.AllocsPerRun(100, func() { f.Apply(line) }); allocs != 0 {
			t.Errorf("Apply(%q) allocated %v times", line, allocs)
		}
	}
}
