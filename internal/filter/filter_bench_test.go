package filter

import "testing"

// Every room and private message passes Apply, so its cost is paid once
// per message sent. A typical line is short and clean.
var benchLines = []string{
	"hey everyone, anyone else up this late? can't sleep again lol",
	"add me on insta, you bitch, my sn@p is the same",
	"हाय सब लोग, कैसे हो? कोई बात करना चाहता है?",
}

func BenchmarkApply(b *testing.B) {
	f := New(1000, []Rule{{Word: "darn", Action: Mask}, {Word: "telegram.me", Action: Block}})
	for _, line := range benchLines {
		b.Run(line[:12], func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				f.Apply(line)
			}
		})
	}
}
