package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/botclient"
	"github.com/v3danth/free-chat/internal/media"
)

// shown is the size the server must store each accepted sample at: never
// larger than 1280 on a side, turned the way the camera said, animation
// kept for a GIF of several frames.
var shown = map[string]struct {
	w, h     int
	animated bool
}{
	"jpeg-1x1.jpg":              {1, 1, false},
	"jpeg-16x16.jpg":            {16, 16, false},
	"jpeg-1280x960.jpg":         {1280, 960, false},
	"jpeg-4000x3000.jpg":        {1280, 960, false},
	"jpeg-wide-6000x200.jpg":    {1280, 42, false},
	"jpeg-tall-200x6000.jpg":    {42, 1280, false},
	"jpeg-progressive.jpg":      {480, 360, false},
	"jpeg-exif-rotated-gps.jpg": {600, 800, false},
	"jpeg-gray.jpg":             {640, 480, false},
	"png-alpha.png":             {400, 400, false},
	"png-16bit.png":             {640, 480, false},
	"png-palette.png":           {320, 240, false},
	"gif-animated.gif":          {200, 150, true},
	"gif-still.gif":             {200, 150, false},
	"webp-lossy.webp":           {320, 240, false},
	"webp-lossless-alpha.webp":  {160, 160, false},
}

// TestCorpusMatchesTheServersRules runs every sample through the server's
// own image pipeline, so a change there that breaks a kind of file fails
// here without a running server.
func TestCorpusMatchesTheServersRules(t *testing.T) {
	for _, s := range newCorpus() {
		t.Run(s.Name, func(t *testing.T) {
			if s.Want == http.StatusRequestEntityTooLarge && len(s.Data) > defaultMaxUpload {
				return // refused while reading the upload, before Process
			}
			p, err := media.Process(s.Data)
			switch s.Want {
			case http.StatusCreated:
				want, ok := shown[s.Name]
				if err != nil || !ok {
					t.Fatalf("err %v, size listed %v", err, ok)
				}
				if p.Width != want.w || p.Height != want.h || p.Animated != want.animated {
					t.Errorf("stored %dx%d animated=%v, want %dx%d animated=%v", p.Width, p.Height, p.Animated, want.w, want.h, want.animated)
				}
				if bytes.Contains(p.Full, []byte("Exif\x00\x00")) {
					t.Error("EXIF survived")
				}
			case http.StatusRequestEntityTooLarge:
				if !errors.Is(err, media.ErrTooLarge) {
					t.Errorf("err %v, want too large", err)
				}
			case http.StatusUnsupportedMediaType:
				if !errors.Is(err, media.ErrInvalidType) && !errors.Is(err, media.ErrHEIC) && !errors.Is(err, media.ErrAnimatedWebP) {
					t.Errorf("err %v, want not an image", err)
				}
			}
		})
	}
}

// TestServerAnswersEverySample uploads the whole corpus to a running
// server, as the browser does, and checks each answer and the stored file.
// It signs up a guest per 20 files it sends (the upload limit), so it runs
// only when asked: DRIFT_LIVE_URL=http://127.0.0.1:8080 go test -run Server -v.
func TestServerAnswersEverySample(t *testing.T) {
	server := os.Getenv("DRIFT_LIVE_URL")
	if server == "" {
		t.Skip("set DRIFT_LIVE_URL to upload the corpus to a running server")
	}
	const uploadsPerGuest = 20
	ctx := context.Background()
	var token string
	sent := 0
	for _, s := range newCorpus() {
		t.Run(s.Name, func(t *testing.T) {
			// Signing up here, not in the loop, spends no account on
			// samples a -run filter skips.
			if sent%uploadsPerGuest == 0 {
				var err error
				name := "Corpus Check " + strconv.Itoa(sent/uploadsPerGuest+1)
				if token, err = botclient.SignUp(ctx, server, botclient.Guest{Name: name, Gender: "other", Age: 30}); err != nil {
					t.Fatal(err)
				}
			}
			sent++
			start := time.Now()
			up, err := botclient.UploadImage(ctx, server, token, s.Name, s.ContentType, s.Data)
			took := time.Since(start)
			if got := statusOf(err); got != strconv.Itoa(s.Want) {
				t.Fatalf("status %s, want %d (%v)", got, s.Want, err)
			}
			if he, ok := errors.AsType[*botclient.HTTPError](err); ok {
				t.Logf("refused %d in %v: %s", he.Status, took.Round(time.Millisecond), he.Message)
				return
			}
			stored, kind, err := ownImage(ctx, server, token, up.ID)
			if err != nil {
				t.Fatal(err)
			}
			if want := shown[s.Name]; up.Width != want.w || up.Height != want.h || up.Animated != want.animated {
				t.Errorf("stored %dx%d animated=%v, want %dx%d animated=%v", up.Width, up.Height, up.Animated, want.w, want.h, want.animated)
			}
			if bytes.Contains(stored, []byte("Exif\x00\x00")) {
				t.Error("EXIF (and any GPS in it) survived the upload")
			}
			t.Logf("accepted in %v: %d bytes -> %d bytes %s, %dx%d animated=%v, id %d",
				took.Round(time.Millisecond), len(s.Data), len(stored), kind, up.Width, up.Height, up.Animated, up.ID)
		})
	}
}

// ownImage downloads the stored full-size file, as its owner sees it.
func ownImage(ctx context.Context, server, token string, id uint64) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server+"/media/own/"+strconv.FormatUint(id, 10)+"/full", nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		return nil, "", errors.New("open own image: " + res.Status)
	}
	return body, res.Header.Get("Content-Type"), err
}
