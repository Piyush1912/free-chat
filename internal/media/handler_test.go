package media

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

// multipartUpload is a request carrying one "image" part of size bytes.
func multipartUpload(t *testing.T, size int) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("image", "a.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(bytes.Repeat([]byte{0xff}, size)); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/media/upload", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req
}

// A file over the limit must be answered 413 "image is too large", as the
// spec says, so the person knows to pick a smaller one. Found in the
// security review: readUpload turned ReadCapped's ErrTooLarge into
// ErrMissingFile (400 "an image file is required") for every file over the
// limit.
func TestUploadOverTheLimitIsTooLarge(t *testing.T) {
	h := handler{cfg: RoutesConfig{MaxUpload: 1 << 10}}
	_, err := h.readUpload(httptest.NewRecorder(), multipartUpload(t, 2<<10))
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("upload over the limit: %v, want ErrTooLarge", err)
	}
}

func TestUploadUnderTheLimitIsRead(t *testing.T) {
	h := handler{cfg: RoutesConfig{MaxUpload: 1 << 10}}
	raw, err := h.readUpload(httptest.NewRecorder(), multipartUpload(t, 1<<10))
	if err != nil || len(raw) != 1<<10 {
		t.Fatalf("upload at the limit: %d bytes, %v", len(raw), err)
	}
}
