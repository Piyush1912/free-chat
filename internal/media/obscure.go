package media

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

// Obscured is a photo with its faces (or all of it) destroyed.
type Obscured struct {
	Image []byte // JPEG
	Faces int
}

// Obscurer destroys faces in a photo. The face engine (face-glitch-mob) is
// Python and OpenCV, so it runs as a sidecar on the same box.
type Obscurer interface {
	Obscure(ctx context.Context, jpeg []byte, whole bool) (Obscured, error)
}

// obscureTimeout bounds one call; a busy sidecar must not hold an upload
// request open, and failing means the photo is not sent unblurred.
const obscureTimeout = 10 * time.Second

// maxObscured caps the sidecar's answer; its input is at most 1280 px.
const maxObscured = 8 << 20

// Sidecar calls the face-glitch-mob privacy server (POST /v1/obscure).
type Sidecar struct {
	url    string
	client *http.Client
}

// NewSidecar talks to the sidecar at base, e.g. http://127.0.0.1:8091.
func NewSidecar(base string) *Sidecar {
	return &Sidecar{url: base + "/v1/obscure", client: &http.Client{Timeout: obscureTimeout}}
}

func (s *Sidecar) Obscure(ctx context.Context, jpeg []byte, whole bool) (Obscured, error) {
	url := s.url
	if whole {
		url += "?whole=1"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(jpeg))
	if err != nil {
		return Obscured{}, err
	}
	req.Header.Set("Content-Type", "image/jpeg")
	resp, err := s.client.Do(req)
	if err != nil {
		return Obscured{}, fmt.Errorf("obscure: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Obscured{}, fmt.Errorf("obscure: sidecar answered %s", resp.Status)
	}
	faces, err := strconv.Atoi(resp.Header.Get("X-Faces"))
	if err != nil || faces < 0 {
		return Obscured{}, fmt.Errorf("obscure: bad X-Faces %q", resp.Header.Get("X-Faces"))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxObscured+1))
	if err != nil {
		return Obscured{}, fmt.Errorf("obscure: read answer: %w", err)
	}
	if len(body) > maxObscured {
		return Obscured{}, fmt.Errorf("obscure: answer over %d bytes", maxObscured)
	}
	return Obscured{Image: body, Faces: faces}, nil
}
