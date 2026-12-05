package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/v3danth/free-chat/internal/mediapath"
)

// VoiceEncoder turns a recording, in whatever container the browser made,
// into the stored voice note and measures its real length.
type VoiceEncoder interface {
	Encode(ctx context.Context, raw []byte) (out []byte, durationMS int, err error)
}

// FFmpeg encodes voice notes with the ffmpeg and ffprobe programs:
// mono Opus at 24 kbit/s in WebM, the speech settings (VoIP mode, 20 ms
// frames), low rumble and hiss cut, at most MaxVoiceMS long, with every
// tag and any other stream dropped. Opus at 24 kbit/s keeps speech clear
// at about 180 KB a minute, and every current browser plays it.
//
// A recording that ffmpeg cannot decode is not audio, so it is refused.
// The length comes from ffprobe on the result, never from the client.
type FFmpeg struct {
	ffmpeg, ffprobe string
	// slots bounds encodes running at once: each is a process using a
	// core for a fraction of a second, and the box has one.
	slots chan struct{}
}

// inputFormats are ffmpeg's demuxer names for the containers checkVoiceFile
// accepts, by key prefix.
var inputFormats = map[string]string{
	mediapath.VoiceWebMPrefix: "matroska",
	mediapath.VoiceMP4Prefix:  "mov",
}

// encodeTimeout bounds one encode; a minute of speech takes well under a
// second, so a slow one is a stuck or hostile file.
const encodeTimeout = 15 * time.Second

// encodeSlots is how many encodes may run at once.
const encodeSlots = 2

// NewFFmpeg finds ffmpeg (bin, a name on PATH or a path) and ffprobe
// beside it, and checks both run, so a broken install is found at start
// rather than on someone's first voice note.
func NewFFmpeg(ctx context.Context, bin string) (*FFmpeg, error) {
	ffmpeg, err := exec.LookPath(bin)
	if err != nil {
		return nil, err
	}
	ffprobe := filepath.Join(filepath.Dir(ffmpeg), "ffprobe")
	if _, err := os.Stat(ffprobe); err != nil {
		if ffprobe, err = exec.LookPath("ffprobe"); err != nil {
			return nil, err
		}
	}
	f := &FFmpeg{ffmpeg: ffmpeg, ffprobe: ffprobe, slots: make(chan struct{}, encodeSlots)}
	for _, prog := range []string{ffmpeg, ffprobe} {
		if out, err := exec.CommandContext(ctx, prog, "-version").CombinedOutput(); err != nil {
			return nil, fmt.Errorf("%s does not run: %w: %s", prog, err, firstLine(out))
		}
	}
	if out, err := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-encoders").Output(); err != nil || !bytes.Contains(out, []byte("libopus")) {
		return nil, errors.New("ffmpeg has no libopus encoder")
	}
	return f, nil
}

// Encode runs ffmpeg on raw, through files in a fresh temporary folder:
// an MP4 from Safari may keep its index at the end, which a pipe cannot
// seek to, and ffprobe needs the finished file to read its length.
func (f *FFmpeg) Encode(ctx context.Context, raw []byte) ([]byte, int, error) {
	select {
	case f.slots <- struct{}{}:
		defer func() { <-f.slots }()
	case <-ctx.Done():
		return nil, 0, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, encodeTimeout)
	defer cancel()

	dir, err := os.MkdirTemp("", "drift-voice-")
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			slog.Warn("remove voice temp folder", "err", err)
		}
	}()
	in, out := filepath.Join(dir, "in"), filepath.Join(dir, "out.webm")
	if err := os.WriteFile(in, raw, 0o600); err != nil {
		return nil, 0, err
	}
	format := inputFormats[voiceKeyPrefix(raw)]
	if format == "" {
		return nil, 0, ErrInvalidVoice
	}
	// The recording is a stranger's: ffmpeg reads it as the one container
	// the upload check saw, and may open no file or URL it names.
	encode := exec.CommandContext(ctx, f.ffmpeg,
		"-hide_banner", "-nostdin", "-loglevel", "error",
		"-protocol_whitelist", "file", "-f", format,
		"-i", in,
		"-map", "0:a:0", "-map_metadata", "-1", "-map_chapters", "-1",
		"-t", strconv.Itoa(MaxVoiceMS/1000),
		"-af", "highpass=f=80,lowpass=f=12000",
		"-ac", "1", "-ar", "48000",
		"-c:a", "libopus", "-b:a", "24k", "-vbr", "on", "-application", "voip", "-frame_duration", "20",
		"-f", "webm", out)
	if msg, err := encode.CombinedOutput(); err != nil {
		if ctx.Err() != nil {
			return nil, 0, fmt.Errorf("encode voice: %w", ctx.Err())
		}
		return nil, 0, fmt.Errorf("%w: %s", ErrInvalidVoice, firstLine(msg))
	}
	durationMS, err := f.probeMS(ctx, out)
	if err != nil {
		return nil, 0, err
	}
	encoded, err := os.ReadFile(out)
	return encoded, durationMS, err
}

// probeMS is the length of the audio file at path, in milliseconds.
func (f *FFmpeg) probeMS(ctx context.Context, path string) (int, error) {
	out, err := exec.CommandContext(ctx, f.ffprobe, "-v", "error",
		"-show_entries", "format=duration", "-of", "default=noprint_wrappers=1:nokey=1", path).Output()
	if err != nil {
		return 0, fmt.Errorf("probe voice: %w", err)
	}
	seconds, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil || seconds <= 0 {
		return 0, ErrInvalidVoice
	}
	return int(math.Round(seconds * 1000)), nil
}

func firstLine(b []byte) string {
	line, _, _ := bytes.Cut(bytes.TrimSpace(b), []byte{'\n'})
	return string(line)
}
