package media

import (
	"bytes"
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/v3danth/free-chat/internal/mediapath"
)

// fakeWebM and fakeMP4 start like real recordings; the rest is filler.
func fakeWebM(size int) []byte {
	return append([]byte{0x1A, 0x45, 0xDF, 0xA3}, bytes.Repeat([]byte{7}, size-4)...)
}

func fakeMP4(size int) []byte {
	return append([]byte{0, 0, 0, 0x18, 'f', 't', 'y', 'p'}, bytes.Repeat([]byte{7}, size-8)...)
}

func TestCheckVoiceFile(t *testing.T) {
	jpegBytes := grayJPEG(t, 20, 20)
	for _, tt := range []struct {
		name   string
		raw    []byte
		prefix string
		err    error
	}{
		{"webm", fakeWebM(1000), mediapath.VoiceWebMPrefix, nil},
		{"mp4", fakeMP4(1000), mediapath.VoiceMP4Prefix, nil},
		{"a jpeg", jpegBytes, "", ErrInvalidVoice},
		{"too big", fakeWebM(MaxVoiceBytes + 1), "", ErrVoiceTooLong},
	} {
		t.Run(tt.name, func(t *testing.T) {
			prefix, err := checkVoiceFile(tt.raw)
			if prefix != tt.prefix || !errors.Is(err, tt.err) {
				t.Errorf("checkVoiceFile = %q, %v; want %q, %v", prefix, err, tt.prefix, tt.err)
			}
		})
	}
	if !errors.Is(checkVoiceLength(MaxVoiceMS+1), ErrVoiceTooLong) || !errors.Is(checkVoiceLength(0), ErrInvalidVoice) || checkVoiceLength(3000) != nil {
		t.Error("checkVoiceLength")
	}
}

// Without an encoder, a voice note is stored as sent, served unchanged with its type, and a
// play-once note plays one time per listener, like a view-once photo.
func TestVoiceStoresServesAndPlaysOnce(t *testing.T) {
	storage, err := NewStorage(filepath.Join(t.TempDir(), "uploads"))
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(newMemRepo(), storage, testTickets, nil)
	raw := fakeWebM(2000)
	m, err := s.UploadVoice(context.Background(), owner, raw, 4200)
	if err != nil {
		t.Fatal(err)
	}
	if !m.Voice() || m.DurationMS != 4200 {
		t.Fatalf("stored %+v", m)
	}
	if a, _ := s.Attach(context.Background(), m.ID, owner); !a.Voice || a.DurationMS != 4200 {
		t.Fatalf("attachment %+v", a)
	}
	token := testTickets.ForPair(m.ID, 91, owner, friend, true, testNow)
	got, err := s.Open(context.Background(), Viewer{ID: friend, Name: "f"}, token, mediapath.Full, testNow)
	if err != nil || !bytes.Equal(got.Body, raw) || got.ContentType != "audio/webm" {
		t.Fatalf("open: %v, %s, same bytes %v", err, got.ContentType, bytes.Equal(got.Body, raw))
	}
	if _, err := s.Open(context.Background(), Viewer{ID: friend, Name: "f"}, token, mediapath.Full, testNow); !errors.Is(err, ErrAlreadyViewed) {
		t.Fatalf("second play: %v", err)
	}
	if _, err := s.Open(context.Background(), Viewer{ID: friend, Name: "f"}, token, mediapath.Thumb, testNow); !errors.Is(err, ErrBadVariant) {
		t.Fatalf("a voice note has no thumbnail: %v", err)
	}
}

func voiceRequest(t *testing.T, duration string, voice []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if duration != "" {
		if err := mw.WriteField("duration_ms", duration); err != nil {
			t.Fatal(err)
		}
	}
	fw, err := mw.CreateFormFile("voice", "voice.webm")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(voice); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, "/media/voice", &body)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	return r
}

func TestReadVoice(t *testing.T) {
	raw, ms, err := readVoice(httptest.NewRecorder(), voiceRequest(t, "5300", fakeWebM(500)))
	if err != nil || ms != 5300 || len(raw) != 500 {
		t.Fatalf("readVoice = %d bytes, %d ms, %v", len(raw), ms, err)
	}
	if _, _, err := readVoice(httptest.NewRecorder(), voiceRequest(t, "5300", fakeWebM(MaxVoiceBytes+100))); !errors.Is(err, ErrVoiceTooLong) {
		t.Errorf("over the size cap: %v", err)
	}
	if _, _, err := readVoice(httptest.NewRecorder(), voiceRequest(t, "five", fakeWebM(500))); !errors.Is(err, ErrInvalidVoice) {
		t.Errorf("a length that is not a number: %v", err)
	}
	if _, ms, _ := readVoice(httptest.NewRecorder(), voiceRequest(t, "", fakeWebM(500))); ms != 0 {
		t.Errorf("no length field gives 0 (refused later by checkVoice): %d", ms)
	}
}
