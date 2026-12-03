package media

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"runtime"
	"strings"
	"time"

	"github.com/v3danth/free-chat/internal/mediapath"
	"github.com/v3danth/free-chat/internal/mediaticket"
	"github.com/v3danth/free-chat/internal/ratelimit"
	"golang.org/x/sync/semaphore"
)

type Service struct {
	repo     Repository
	storage  *Storage
	tickets  *mediaticket.Signer
	obscurer Obscurer     // nil: blurring is off
	voice    VoiceEncoder // nil: voice notes are stored as recorded
	// decodes holds the bytes every running image decode may take. Each
	// decode reserves what its header says it needs, so two large uploads
	// wait for each other while small ones run side by side.
	decodes *semaphore.Weighted
	// minCost is the least a decode reserves, which caps how many run at
	// once, so a burst of small uploads cannot take every CPU from chat.
	minCost int64
	uploads *ratelimit.Limiter
}

const (
	// decodeBudget is the memory all image decodes share. The largest
	// upload Process accepts takes about 300 MB (a 160 MB decode plus the
	// resize), so it fits with room for small ones beside it.
	decodeBudget = 384 << 20
	// markCost is the memory marking one served image takes: a 1280 px
	// JPEG decoded, redrawn as RGBA and encoded again.
	markCost = 16 << 20
)

// NewService wires the image service. obscurer may be nil, which turns
// face blur off: every blur request then fails closed.
func NewService(repo Repository, storage *Storage, tickets *mediaticket.Signer, obscurer Obscurer) *Service {
	return &Service{
		repo:     repo,
		storage:  storage,
		tickets:  tickets,
		obscurer: obscurer,
		decodes:  semaphore.NewWeighted(decodeBudget),
		minCost:  decodeBudget / int64(min(4, runtime.NumCPU())),
		uploads:  ratelimit.New(ratelimit.Config{Rate: 20, Window: 10 * time.Minute}),
	}
}

// Admit spends one of owner's uploads; call it before reading the body, so
// a refused upload never holds its bytes in memory.
func (s *Service) Admit(owner uint64) error {
	if !s.uploads.Allow(owner) {
		return ErrUploadRate
	}
	return nil
}

// Upload processes and stores an image; the caller has called Admit.
func (s *Service) Upload(ctx context.Context, owner uint64, raw []byte) (Media, error) {
	p, err := s.process(ctx, raw)
	if err != nil {
		return Media{}, err
	}
	banned, err := s.repo.IsHashBanned(ctx, p.SHA256[:])
	if err != nil {
		return Media{}, err
	}
	if banned {
		return Media{}, ErrBannedImage
	}
	return s.save(ctx, Media{OwnerID: owner, SHA256: p.SHA256[:]}, p)
}

// UploadVoice stores a voice note: re-encoded and measured when the
// service has a VoiceEncoder, otherwise as recorded with the length the
// client reported. The caller has called Admit, so photos and voice notes
// share one upload limit.
func (s *Service) UploadVoice(ctx context.Context, owner uint64, raw []byte, durationMS int) (Media, error) {
	prefix, err := checkVoiceFile(raw)
	if err != nil {
		return Media{}, err
	}
	if s.voice != nil {
		if raw, durationMS, err = s.voice.Encode(ctx, raw); err != nil {
			return Media{}, err
		}
		prefix = mediapath.VoiceWebMPrefix
	} else if err := checkVoiceLength(durationMS); err != nil {
		return Media{}, err
	}
	sum := voiceHash(raw)
	banned, err := s.repo.IsHashBanned(ctx, sum)
	if err != nil {
		return Media{}, err
	}
	if banned {
		return Media{}, ErrBannedImage
	}
	m := Media{OwnerID: owner, SHA256: sum, Bytes: len(raw), DurationMS: durationMS}
	return s.store(ctx, m, prefix, map[mediapath.Variant][]byte{mediapath.Full: raw})
}

// SetVoiceEncoder makes UploadVoice re-encode and measure every note. It
// is set once at start, before the service is shared.
func (s *Service) SetVoiceEncoder(e VoiceEncoder) { s.voice = e }

// Blur makes a copy of one of owner's photos with the faces (or, with
// whole, everything) destroyed. The copy points at its original, which
// stays on disk for its owner and staff. Blurring a blurred copy starts
// again from the original, so switching modes never stacks effects. The
// caller has called Admit.
func (s *Service) Blur(ctx context.Context, owner, id uint64, whole bool) (Media, int, error) {
	if s.obscurer == nil {
		return Media{}, 0, ErrBlurOff
	}
	src, err := s.shareable(ctx, id, owner)
	if err != nil {
		return Media{}, 0, err
	}
	if src.SourceID != 0 {
		if src, err = s.shareable(ctx, src.SourceID, owner); err != nil {
			return Media{}, 0, err
		}
	}
	if src.Animated() {
		return Media{}, 0, ErrBlurAnimated
	}
	full, err := s.storage.Read(mediapath.Full, src.Key)
	if err != nil {
		return Media{}, 0, err
	}
	out, err := s.obscurer.Obscure(ctx, full, whole)
	if err != nil {
		// Fail closed: the sender is told, and nothing unblurred is sent.
		slog.Warn("face blur failed", "media", src.ID, "err", err)
		return Media{}, 0, ErrBlurOff
	}
	p, err := s.process(ctx, out.Image)
	if err != nil {
		return Media{}, 0, err
	}
	// The copy carries the original's hash, so banning either bans both.
	m, err := s.save(ctx, Media{OwnerID: owner, SourceID: src.ID, SHA256: src.SHA256}, p)
	return m, out.Faces, err
}

// AttachBlurred stores a copy of one of owner's photos that the browser
// blurred (web/media/blur.js), linked to its original exactly like Blur's
// copies: the original stays for its owner and staff, and the copy carries
// the original's hash, so banning either bans both. Blurring in the
// browser costs the server nothing and needs no face service; it is safe
// because the blur protects the sender's own photo. It must be the
// original's size, so only a copy of that photo is accepted. The caller has
// called Admit.
func (s *Service) AttachBlurred(ctx context.Context, owner, id uint64, raw []byte) (Media, error) {
	src, err := s.shareable(ctx, id, owner)
	if err != nil {
		return Media{}, err
	}
	if src.SourceID != 0 {
		if src, err = s.shareable(ctx, src.SourceID, owner); err != nil {
			return Media{}, err
		}
	}
	if src.Animated() {
		return Media{}, ErrBlurAnimated
	}
	p, err := s.process(ctx, raw)
	if err != nil {
		return Media{}, err
	}
	if p.Width != src.Width || p.Height != src.Height {
		return Media{}, ErrBlurredSize
	}
	return s.save(ctx, Media{OwnerID: owner, SourceID: src.ID, SHA256: src.SHA256}, p)
}

// process decodes and re-encodes raw once the memory it needs is free.
func (s *Service) process(ctx context.Context, raw []byte) (Processed, error) {
	u, err := inspect(raw)
	if err != nil {
		return Processed{}, err
	}
	return withMemory(ctx, s, u.cost(), u.process)
}

// withMemory runs fn once cost bytes of the decode budget are free, so
// every image decode, whether for an upload or a viewer's marked copy,
// shares one bound on memory and CPU.
func withMemory[T any](ctx context.Context, s *Service, cost int64, fn func() (T, error)) (T, error) {
	cost = min(max(cost, s.minCost), decodeBudget)
	if err := s.decodes.Acquire(ctx, cost); err != nil {
		var zero T
		return zero, err
	}
	defer s.decodes.Release(cost)
	return fn()
}

// save stores a processed image's files and records m for them.
func (s *Service) save(ctx context.Context, m Media, p Processed) (Media, error) {
	prefix := ""
	if p.Animated {
		prefix = mediapath.AnimatedPrefix
	}
	m.Width, m.Height, m.Bytes = p.Width, p.Height, len(p.Full)
	return s.store(ctx, m, prefix, map[mediapath.Variant][]byte{mediapath.Full: p.Full, mediapath.Thumb: p.Thumb})
}

// store writes files under a fresh key that starts with prefix (the file
// kind, see mediapath) and records m for them.
func (s *Service) store(ctx context.Context, m Media, prefix string, files map[mediapath.Variant][]byte) (Media, error) {
	// Random, unguessable names: nothing about a file reveals another.
	key := strings.ToLower(rand.Text())
	key = prefix + key[len(prefix):] // still at least 125 random bits
	if err := s.storage.SaveAll(key, files); err != nil {
		return Media{}, err
	}
	m.Key = key
	created, err := s.repo.Create(ctx, m)
	if err != nil {
		s.deleteFiles(key)
		return Media{}, err
	}
	return created, nil
}

// shareable is one of owner's images that has not been removed.
func (s *Service) shareable(ctx context.Context, id, owner uint64) (Media, error) {
	m, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return Media{}, err
	}
	if m.OwnerID != owner {
		return Media{}, ErrNotOwner
	}
	if m.RemovedAt != nil {
		return Media{}, ErrRemoved
	}
	return m, nil
}

// Opened is the result of opening an image by ticket.
type Opened struct {
	Served
	// Claimed: this open used up a view-once image for this viewer.
	Claimed bool
	Ticket  mediaticket.Ticket
	Owner   uint64
}

// Open serves an image someone shared, through the ticket that came with
// it. A view-once image opens one time per viewer (never for its sender,
// who may always see their own photo) and has no thumbnail.
func (s *Service) Open(ctx context.Context, v Viewer, token string, variant mediapath.Variant, now time.Time) (Opened, error) {
	t, err := s.tickets.Parse(token, now)
	if err != nil || !t.Admits(v.ID) {
		return Opened{}, ErrNotFound
	}
	if variant != mediapath.Full && (variant != mediapath.Thumb || t.Once) {
		return Opened{}, ErrBadVariant
	}
	m, messageHidden, err := s.repo.GetShared(ctx, t.Media, t.Message)
	if err != nil {
		return Opened{}, err
	}
	if m.RemovedAt != nil {
		return Opened{}, ErrRemoved
	}
	// The ticket outlives a removed message, so the message's state is
	// checked on every open. Its sender too gets nothing here: the image
	// stays theirs at /media/own, but not as part of the removed message.
	if messageHidden {
		return Opened{}, ErrMessageRemoved
	}
	out := Opened{Ticket: t, Owner: m.OwnerID}
	if t.Once && v.ID != m.OwnerID {
		if out.Claimed, err = s.repo.ClaimView(ctx, t.Message, v.ID); err != nil {
			return Opened{}, err
		}
		if !out.Claimed {
			return Opened{}, ErrAlreadyViewed
		}
	}
	raw, err := s.storage.Read(variant, m.Key)
	if err != nil {
		return Opened{}, err
	}
	out.Served, err = s.serve(ctx, m, raw, v, now)
	return out, err
}

// Captured names the owner of a privately sent image that its viewer may
// have screenshotted, so the owner can be told. Only the other person in
// the private chat may say so: room images go to many people, and a notice
// from all of them would be noise.
func (s *Service) Captured(ctx context.Context, viewer uint64, token string, now time.Time) (owner, message uint64, err error) {
	t, err := s.tickets.Parse(token, now)
	if err != nil || t.Scope != mediaticket.Pair || !t.Admits(viewer) {
		return 0, 0, ErrNotFound
	}
	m, err := s.repo.GetByID(ctx, t.Media)
	if err != nil {
		return 0, 0, err
	}
	if m.OwnerID == viewer {
		return 0, 0, ErrNotFound
	}
	return m.OwnerID, t.Message, nil
}

// OpenOwn serves an image by id to its owner, or to staff. Original is the
// unblurred image behind a blurred copy. Staff also see hidden images, for
// reports under review, and get a copy marked with their own name.
func (s *Service) OpenOwn(ctx context.Context, v Viewer, id uint64, variant mediapath.Variant, now time.Time) (Served, Media, error) {
	m, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return Served{}, Media{}, err
	}
	if m.OwnerID != v.ID && !v.Staff {
		return Served{}, Media{}, ErrNotFound
	}
	if m.RemovedAt != nil && !v.Staff {
		return Served{}, Media{}, ErrRemoved
	}
	file := m
	switch variant {
	case mediapath.Original:
		if m.SourceID != 0 {
			if file, err = s.repo.GetByID(ctx, m.SourceID); err != nil {
				return Served{}, Media{}, err
			}
		}
		variant = mediapath.Full
	case mediapath.Full, mediapath.Thumb:
	default:
		return Served{}, Media{}, ErrBadVariant
	}
	read := s.storage.Read
	if v.Staff {
		read = s.storage.ReadAny
	}
	raw, err := read(variant, file.Key)
	if err != nil {
		return Served{}, Media{}, err
	}
	served, err := s.serve(ctx, file, raw, v, now)
	return served, m, err
}

// serve marks raw for anyone but its owner. Owners get their file as is,
// so resending one of their own photos never burns a name into it.
// Animated GIFs are not marked: redrawing every frame would mean
// re-quantising each palette.
func (s *Service) serve(ctx context.Context, m Media, raw []byte, v Viewer, now time.Time) (Served, error) {
	if m.Animated() || m.Voice() {
		return Served{Body: raw, ContentType: mediapath.ContentType(m.Key)}, nil
	}
	if v.ID == m.OwnerID {
		return Served{Body: raw, ContentType: "image/jpeg"}, nil
	}
	marked, err := withMemory(ctx, s, markCost, func() ([]byte, error) {
		return markForViewer(raw, viewerLabel(v.Name, v.ID, now))
	})
	if err != nil {
		return Served{}, fmt.Errorf("mark image %d: %w", m.ID, err)
	}
	return Served{Body: marked, ContentType: "image/jpeg"}, nil
}

// Attach clears an image for sharing by its owner.
func (s *Service) Attach(ctx context.Context, mediaID, owner uint64) (Attachment, error) {
	m, err := s.shareable(ctx, mediaID, owner)
	if err != nil {
		return Attachment{}, err
	}
	return AttachmentOf(m.ID, m.Key, m.DurationMS), nil
}

func (s *Service) Get(ctx context.Context, id uint64) (Media, error) { return s.repo.GetByID(ctx, id) }

// Hide takes an image off the site but keeps its files, so it can be
// restored: used when enough people report it, pending a moderator.
func (s *Service) Hide(ctx context.Context, id uint64) (Media, error) {
	m, err := s.repo.MarkRemoved(ctx, id)
	if err != nil {
		return Media{}, err
	}
	return m, s.storage.Hide(m.Key)
}

// Restore brings back an image Hide took down; false if it was not hidden
// (never reported enough, or already removed for good by a moderator).
func (s *Service) Restore(ctx context.Context, id uint64) (bool, error) {
	m, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return false, err
	}
	restored, err := s.storage.Restore(m.Key)
	if err != nil || !restored {
		return false, err
	}
	return true, s.repo.ClearRemoved(ctx, id)
}

// Remove takes an image down everywhere: the row is marked removed, the
// files are deleted, and with banHash the exact file can never return.
func (s *Service) Remove(ctx context.Context, id, actorID uint64, banHash bool) (Media, error) {
	m, err := s.repo.MarkRemoved(ctx, id)
	if err != nil {
		return Media{}, err
	}
	if banHash {
		if err := s.repo.BanHash(ctx, m.SHA256, actorID); err != nil {
			return Media{}, err
		}
	}
	s.deleteFiles(m.Key)
	return m, nil
}

// DeleteFiles removes a key's files; used when the rows are already gone.
func (s *Service) DeleteFiles(key string) { s.deleteFiles(key) }

func (s *Service) deleteFiles(key string) {
	if err := s.storage.DeleteAll(key); err != nil {
		slog.Error("delete media files", "key", key, "err", err)
	}
}
