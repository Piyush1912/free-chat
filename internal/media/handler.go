package media

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/httpx"
	"github.com/v3danth/free-chat/internal/mediapath"
	"github.com/v3danth/free-chat/internal/switches"
	"github.com/v3danth/free-chat/internal/user"
)

const multipartOverhead = 64 << 10 // headers and boundaries around the file part

// ViewNotifier tells a sender what happened to a photo they sent: that
// someone opened it once, or may have taken a screenshot of it.
type ViewNotifier interface {
	Viewed(owner, message, viewer uint64)
	Captured(owner, message, viewer uint64)
}

// AuditFunc records staff opening an image that is not theirs.
type AuditFunc func(ctx context.Context, actor uint64, m Media) error

type RoutesConfig struct {
	MaxUpload int64
	Views     ViewNotifier
	Audit     AuditFunc
	// Switches can pause uploads during an attack; nil never pauses.
	Switches *switches.Board
}

func Routes(mux *http.ServeMux, svc *Service, authSvc *auth.Service, ipOf httpx.IPResolver, cfg RoutesConfig) {
	h := handler{svc: svc, cfg: cfg}
	mux.Handle("POST /media/upload", authSvc.RequireBearer(ipOf, h.upload))
	mux.Handle("POST /media/voice", authSvc.RequireBearer(ipOf, h.uploadVoice))
	mux.Handle("POST /media/{id}/blur", authSvc.RequireBearer(ipOf, h.blur))
	mux.Handle("POST /media/{id}/blurred", authSvc.RequireBearer(ipOf, h.blurred))
	mux.Handle("GET /media/own/{id}/{variant}", authSvc.RequireBearer(ipOf, h.openOwn))
	mux.Handle("GET /media/t/{ticket}/{variant}", authSvc.RequireBearer(ipOf, h.open))
	mux.Handle("POST /media/t/{ticket}/captured", authSvc.RequireBearer(ipOf, h.captured))
}

type handler struct {
	svc *Service
	cfg RoutesConfig
}

func (h handler) upload(w http.ResponseWriter, r *http.Request, id auth.Identity) {
	if err := h.admit(id); err != nil {
		httpx.Error(w, err)
		return
	}
	raw, err := h.readUpload(w, r)
	if err != nil {
		httpx.Error(w, err)
		return
	}
	m, err := h.svc.Upload(r.Context(), id.UserID, raw)
	httpx.Reply(w, http.StatusCreated, ViewOf(m), err)
}

// admit refuses an upload while photos are paused or the uploader is
// over their limit.
func (h handler) admit(id auth.Identity) error {
	if err := h.cfg.Switches.Check(switches.Photos); err != nil {
		return err
	}
	return h.svc.Admit(id.UserID)
}

// uploadVoice stores a recorded voice note: a multipart form with a
// "duration_ms" field and then the "voice" file.
func (h handler) uploadVoice(w http.ResponseWriter, r *http.Request, id auth.Identity) {
	if err := h.admit(id); err != nil {
		httpx.Error(w, err)
		return
	}
	raw, durationMS, err := readVoice(w, r)
	if err != nil {
		httpx.Error(w, err)
		return
	}
	m, err := h.svc.UploadVoice(r.Context(), id.UserID, raw, durationMS)
	httpx.Reply(w, http.StatusCreated, ViewOf(m), err)
}

// readVoice is the voice upload boundary, capped like readUpload. The
// length must come before the file, so the file is read straight through.
func readVoice(w http.ResponseWriter, r *http.Request) ([]byte, int, error) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxVoiceBytes+multipartOverhead)
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, 0, ErrMissingVoice
	}
	durationMS := 0
	for {
		part, err := mr.NextPart()
		if err != nil {
			return nil, 0, tooLargeOr(err, ErrMissingVoice)
		}
		switch part.FormName() {
		case "duration_ms":
			text, err := ReadCapped(part, 8)
			if err != nil {
				return nil, 0, ErrInvalidVoice
			}
			if durationMS, err = strconv.Atoi(string(text)); err != nil {
				return nil, 0, ErrInvalidVoice
			}
		case "voice":
			raw, err := ReadCapped(part, MaxVoiceBytes)
			if err != nil {
				return nil, 0, voiceTooLongOr(err)
			}
			return raw, durationMS, nil
		}
	}
}

// voiceTooLongOr says "too long" for a recording past the size cap, since
// size stands in for length, and "missing" for any other read failure.
func voiceTooLongOr(err error) error {
	if errors.Is(tooLargeOr(err, nil), ErrTooLarge) {
		return ErrVoiceTooLong
	}
	return ErrMissingVoice
}

// blur answers with the blurred copy, for the sender to check before
// sending. It spends an upload: each blur is a decode and a new file.
func (h handler) blur(w http.ResponseWriter, r *http.Request, id auth.Identity) {
	mediaID, err := idInPath(r)
	if err != nil {
		httpx.Error(w, err)
		return
	}
	in, err := httpx.DecodeJSON[struct {
		Whole bool `json:"whole"`
	}](w, r)
	if err != nil {
		httpx.Error(w, err)
		return
	}
	if err := h.svc.Admit(id.UserID); err != nil {
		httpx.Error(w, err)
		return
	}
	m, faces, err := h.svc.Blur(r.Context(), id.UserID, mediaID, in.Whole)
	if err != nil {
		httpx.Error(w, err)
		return
	}
	v := ViewOf(m)
	v.Faces = &faces
	httpx.JSON(w, http.StatusCreated, v)
}

// blurred stores a copy the browser blurred. It spends an upload, like blur.
func (h handler) blurred(w http.ResponseWriter, r *http.Request, id auth.Identity) {
	mediaID, err := idInPath(r)
	if err != nil {
		httpx.Error(w, err)
		return
	}
	if err := h.svc.Admit(id.UserID); err != nil {
		httpx.Error(w, err)
		return
	}
	raw, err := h.readUpload(w, r)
	if err != nil {
		httpx.Error(w, err)
		return
	}
	m, err := h.svc.AttachBlurred(r.Context(), id.UserID, mediaID, raw)
	httpx.Reply(w, http.StatusCreated, ViewOf(m), err)
}

func (h handler) open(w http.ResponseWriter, r *http.Request, id auth.Identity) {
	opened, err := h.svc.Open(r.Context(), viewerOf(id), r.PathValue("ticket"), mediapath.Variant(r.PathValue("variant")), time.Now())
	if err != nil {
		httpx.Error(w, err)
		return
	}
	writePrivate(w, opened.Served)
	if opened.Claimed && h.cfg.Views != nil {
		h.cfg.Views.Viewed(opened.Owner, opened.Ticket.Message, id.UserID)
	}
}

// captured is the viewer's browser reporting a screenshot key or a print
// while the photo was on screen. Browsers see only some of these, so the
// sender is told it "may" have happened.
func (h handler) captured(w http.ResponseWriter, r *http.Request, id auth.Identity) {
	owner, message, err := h.svc.Captured(r.Context(), id.UserID, r.PathValue("ticket"), time.Now())
	if err != nil {
		httpx.Error(w, err)
		return
	}
	if h.cfg.Views != nil {
		h.cfg.Views.Captured(owner, message, id.UserID)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handler) openOwn(w http.ResponseWriter, r *http.Request, id auth.Identity) {
	mediaID, err := idInPath(r)
	if err != nil {
		httpx.Error(w, err)
		return
	}
	served, m, err := h.svc.OpenOwn(r.Context(), viewerOf(id), mediaID, mediapath.Variant(r.PathValue("variant")), time.Now())
	if err != nil {
		httpx.Error(w, err)
		return
	}
	// Audit before sending: staff do not get the image without the record.
	if m.OwnerID != id.UserID && h.cfg.Audit != nil {
		if err := h.cfg.Audit(r.Context(), id.UserID, m); err != nil {
			httpx.Error(w, err)
			return
		}
	}
	writePrivate(w, served)
}

func viewerOf(id auth.Identity) Viewer {
	return Viewer{ID: id.UserID, Name: id.Name, Staff: id.Role.AtLeast(user.RoleModerator)}
}

// writePrivate sends image bytes that must not outlive the page showing
// them: never cached anywhere, never offered as a download, never embedded
// by another site.
func writePrivate(w http.ResponseWriter, s Served) {
	hd := w.Header()
	hd.Set("Content-Type", s.ContentType)
	hd.Set("Content-Length", strconv.Itoa(len(s.Body)))
	hd.Set("Cache-Control", "no-store, private")
	hd.Set("Pragma", "no-cache")
	hd.Set("Content-Disposition", "inline")
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Cross-Origin-Resource-Policy", "same-origin")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(s.Body)
}

// readUpload is the upload boundary: bytes are capped on the wire and the
// single "image" part is streamed, never spilled to temp files.
func (h handler) readUpload(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, h.cfg.MaxUpload+multipartOverhead)
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, ErrMissingFile
	}
	for {
		part, err := mr.NextPart()
		if err != nil {
			return nil, tooLargeOr(err, ErrMissingFile)
		}
		if part.FormName() != "image" {
			continue
		}
		raw, err := ReadCapped(part, h.cfg.MaxUpload)
		if err != nil {
			return nil, tooLargeOr(err, ErrMissingFile)
		}
		return raw, nil
	}
}

// ReadCapped reads at most limit bytes and reports ErrTooLarge past that,
// so every way an image enters, upload or import, has the same ceiling.
func ReadCapped(r io.Reader, limit int64) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > limit {
		return nil, ErrTooLarge
	}
	return raw, nil
}

// tooLargeOr keeps "too large" from either cap, the body's or the file
// part's, and turns any other read failure into fallback.
func tooLargeOr(err, fallback error) error {
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok || errors.Is(err, ErrTooLarge) {
		return ErrTooLarge
	}
	return fallback
}

// View is the answer to an upload or a blur, shared with GIF imports. Its
// URLs open only for the owner.
type View struct {
	ID       uint64 `json:"id"`
	URL      string `json:"url"`
	ThumbURL string `json:"thumb_url"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Animated bool   `json:"animated,omitempty"`
	// Voice notes only: their length.
	Voice      bool `json:"voice,omitempty"`
	DurationMS int  `json:"duration_ms,omitempty"`
	// Blurred copies only: how many faces were destroyed, and where the
	// owner can still see the original.
	Faces       *int   `json:"faces,omitempty"`
	OriginalURL string `json:"original_url,omitempty"`
}

// idInPath is the {id} in the path. A bad one is answered like a photo
// that is not yours, 404, so the answer says nothing about which ids exist.
func idInPath(r *http.Request) (uint64, error) {
	id, err := httpx.PathID(r)
	if err != nil {
		return 0, ErrNotFound
	}
	return id, nil
}

func ViewOf(m Media) View {
	v := View{
		ID: m.ID, URL: mediapath.OwnURL(m.ID, mediapath.Full), ThumbURL: mediapath.OwnURL(m.ID, mediapath.Thumb),
		Width: m.Width, Height: m.Height, Animated: m.Animated(), Voice: m.Voice(), DurationMS: m.DurationMS,
	}
	if m.Voice() {
		v.ThumbURL = "" // a voice note has only its recording
	}
	if m.SourceID != 0 {
		v.OriginalURL = mediapath.OwnURL(m.ID, mediapath.Original)
	}
	return v
}
