package media

import (
	"context"
	"errors"
	"os/exec"
	"testing"
)

// newTestFFmpeg is the real ffmpeg, or a skip where it is not installed.
func newTestFFmpeg(t *testing.T) *FFmpeg {
	t.Helper()
	f, err := NewFFmpeg(context.Background(), "ffmpeg")
	if err != nil {
		t.Skipf("no working ffmpeg: %v", err)
	}
	return f
}

// recording makes seconds of a tone in the browsers' formats: "webm"
// (Opus, as Chrome records) or "mp4" (AAC, as Safari records).
func recording(t *testing.T, format string, seconds string) []byte {
	t.Helper()
	args := []string{"-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=" + seconds, "-ac", "2"}
	switch format {
	case "webm":
		args = append(args, "-c:a", "libopus", "-b:a", "128k", "-f", "webm", "-")
	case "mp4":
		args = append(args, "-c:a", "aac", "-b:a", "128k", "-movflags", "frag_keyframe+empty_moov", "-f", "mp4", "-")
	}
	out, err := exec.Command("ffmpeg", args...).Output()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestFFmpegEncodesSmallerAndMeasures(t *testing.T) {
	f := newTestFFmpeg(t)
	for _, format := range []string{"webm", "mp4"} {
		t.Run(format, func(t *testing.T) {
			raw := recording(t, format, "5")
			out, ms, err := f.Encode(context.Background(), raw)
			if err != nil {
				t.Fatal(err)
			}
			if voiceKeyPrefix(out) != "1" {
				t.Errorf("output is not WebM")
			}
			if ms < 4900 || ms > 5100 {
				t.Errorf("length = %d ms, want about 5000", ms)
			}
			if len(out) >= len(raw)/2 {
				t.Errorf("encoded %d bytes from %d: want under half", len(out), len(raw))
			}
			t.Logf("%s: %d bytes -> %d bytes, %d ms", format, len(raw), len(out), ms)
		})
	}
}

// A recording past the limit is cut to MaxVoiceMS, whatever the client
// said about its length.
func TestFFmpegCutsAtTheLimit(t *testing.T) {
	f := newTestFFmpeg(t)
	_, ms, err := f.Encode(context.Background(), recording(t, "webm", "65"))
	if err != nil {
		t.Fatal(err)
	}
	if ms > MaxVoiceMS+100 {
		t.Fatalf("length = %d ms, want at most %d", ms, MaxVoiceMS)
	}
}

func TestFFmpegRefusesWhatIsNotAudio(t *testing.T) {
	f := newTestFFmpeg(t)
	if _, _, err := f.Encode(context.Background(), fakeWebM(4000)); !errors.Is(err, ErrInvalidVoice) {
		t.Fatalf("a fake recording: %v", err)
	}
}
