package media

import (
	"bytes"
	"crypto/sha256"

	"github.com/v3danth/free-chat/internal/mediapath"
)

// Browsers record Opus in WebM (Chrome, Firefox, Android) or AAC in MP4
// (Safari). With ffmpeg (transcode.go) every note is re-encoded to small
// speech-tuned Opus in WebM and its length measured on the server.
// Without it, a note is stored as recorded, checked only by its header,
// its size and the length the recorder reported.

// MaxVoiceMS is the longest voice note. The recorder stops there.
const MaxVoiceMS = 60_000

// MaxVoiceBytes bounds a voice note on the wire. The recorder asks for 32
// kbit/s, 240 KB a minute; browsers may pick more. A streamed WebM has no
// length in its header, so the size is also what stops a client that
// ignores the 60-second limit from sending a long recording.
const MaxVoiceBytes = 640 << 10

var (
	webmMagic = []byte{0x1A, 0x45, 0xDF, 0xA3} // EBML header
	mp4Box    = []byte("ftyp")
)

// voiceKeyPrefix is the key prefix for raw's container, or "" when raw is
// neither WebM nor MP4.
func voiceKeyPrefix(raw []byte) string {
	switch {
	case bytes.HasPrefix(raw, webmMagic):
		return mediapath.VoiceWebMPrefix
	case len(raw) >= 8 && bytes.Equal(raw[4:8], mp4Box):
		return mediapath.VoiceMP4Prefix
	}
	return ""
}

// checkVoiceFile is the first voice note check: a known container in a
// size that fits MaxVoiceBytes. It returns the key prefix for it.
func checkVoiceFile(raw []byte) (string, error) {
	prefix := voiceKeyPrefix(raw)
	switch {
	case prefix == "":
		return "", ErrInvalidVoice
	case len(raw) > MaxVoiceBytes:
		return "", ErrVoiceTooLong
	}
	return prefix, nil
}

// checkVoiceLength checks a length the recorder reported, for a note
// stored without ffmpeg to measure it.
func checkVoiceLength(durationMS int) error {
	switch {
	case durationMS > MaxVoiceMS:
		return ErrVoiceTooLong
	case durationMS <= 0:
		return ErrInvalidVoice
	}
	return nil
}

// voiceHash is a voice note's fingerprint, for the same banned-file check
// photos get.
func voiceHash(raw []byte) []byte {
	sum := sha256.Sum256(raw)
	return sum[:]
}
