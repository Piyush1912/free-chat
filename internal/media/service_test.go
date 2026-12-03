package media

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/mediapath"
	"github.com/v3danth/free-chat/internal/mediaticket"
)

// memRepo is an in-memory Repository.
type memRepo struct {
	mu     sync.Mutex
	rows   map[uint64]Media
	views  map[[2]uint64]bool
	hidden map[uint64]bool // message ids
}

func newMemRepo() *memRepo {
	return &memRepo{rows: map[uint64]Media{}, views: map[[2]uint64]bool{}, hidden: map[uint64]bool{}}
}

func (r *memRepo) GetShared(ctx context.Context, id, messageID uint64) (Media, bool, error) {
	m, err := r.GetByID(ctx, id)
	r.mu.Lock()
	defer r.mu.Unlock()
	return m, r.hidden[messageID], err
}

func (r *memRepo) hideMessage(id uint64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hidden[id] = true
}

func (r *memRepo) Create(_ context.Context, m Media) (Media, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m.ID = uint64(len(r.rows) + 1)
	r.rows[m.ID] = m
	return m, nil
}

func (r *memRepo) GetByID(_ context.Context, id uint64) (Media, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m, ok := r.rows[id]
	if !ok {
		return Media{}, ErrNotFound
	}
	return m, nil
}

func (r *memRepo) MarkRemoved(context.Context, uint64) (Media, error) { return Media{}, nil }
func (r *memRepo) ClearRemoved(context.Context, uint64) error         { return nil }
func (r *memRepo) BanHash(context.Context, []byte, uint64) error      { return nil }
func (r *memRepo) IsHashBanned(context.Context, []byte) (bool, error) { return false, nil }

func (r *memRepo) ClaimView(_ context.Context, message, viewer uint64) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := [2]uint64{message, viewer}
	if r.views[k] {
		return false, nil
	}
	r.views[k] = true
	return true, nil
}

type fakeObscurer struct {
	err   error
	faces int
	whole atomic.Bool
}

func (f *fakeObscurer) Obscure(_ context.Context, jpeg []byte, whole bool) (Obscured, error) {
	f.whole.Store(whole)
	return Obscured{Image: jpeg, Faces: f.faces}, f.err
}

var (
	testNow     = time.Date(2026, 11, 15, 1, 0, 0, 0, time.UTC)
	testTickets = mediaticket.NewSigner(strings.Repeat("k", 32), time.Hour, time.Hour)
)

const owner, friend, stranger = 1, 2, 3

func newTestService(t *testing.T, ob Obscurer) (*Service, Media) {
	t.Helper()
	storage, err := NewStorage(filepath.Join(t.TempDir(), "uploads"))
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(newMemRepo(), storage, testTickets, ob)
	m, err := s.Upload(context.Background(), owner, grayJPEG(t, 400, 300))
	if err != nil {
		t.Fatal(err)
	}
	return s, m
}

func TestOpenAdmitsOnlyTicketHolders(t *testing.T) {
	s, m := newTestService(t, nil)
	pair := testTickets.ForPair(m.ID, 77, owner, friend, false, testNow)
	tests := []struct {
		name    string
		viewer  uint64
		token   string
		variant mediapath.Variant
		want    error
	}{
		{"friend full", friend, pair, mediapath.Full, nil},
		{"friend thumb", friend, pair, mediapath.Thumb, nil},
		{"stranger", stranger, pair, mediapath.Full, ErrNotFound},
		{"forged", friend, pair[:len(pair)-2] + "AA", mediapath.Full, ErrNotFound},
		{"original is owner only", friend, pair, mediapath.Original, ErrBadVariant},
		{"thumb of view once", friend, testTickets.ForPair(m.ID, 78, owner, friend, true, testNow), mediapath.Thumb, ErrBadVariant},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.Open(context.Background(), Viewer{ID: tt.viewer, Name: "x"}, tt.token, tt.variant, testNow)
			if !errors.Is(err, tt.want) {
				t.Errorf("Open = %v, want %v", err, tt.want)
			}
		})
	}
}

// TestViewOnceOpensExactlyOnce races many opens of one view-once photo by
// the same viewer: exactly one may get the bytes.
func TestViewOnceOpensExactlyOnce(t *testing.T) {
	s, m := newTestService(t, nil)
	token := testTickets.ForRoom(m.ID, 90, 1, true, testNow)
	var wins, gone atomic.Int32
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			_, err := s.Open(context.Background(), Viewer{ID: friend, Name: "f"}, token, mediapath.Full, testNow)
			switch {
			case err == nil:
				wins.Add(1)
			case errors.Is(err, ErrAlreadyViewed):
				gone.Add(1)
			default:
				t.Errorf("Open: %v", err)
			}
		})
	}
	wg.Wait()
	if wins.Load() != 1 || gone.Load() != 49 {
		t.Fatalf("wins=%d gone=%d, want 1 and 49", wins.Load(), gone.Load())
	}
	// Another viewer in the room still gets their one look, and the sender
	// may always see their own photo.
	for _, v := range []uint64{stranger, owner, owner} {
		if _, err := s.Open(context.Background(), Viewer{ID: v, Name: "v"}, token, mediapath.Full, testNow); err != nil {
			t.Errorf("viewer %d: %v", v, err)
		}
	}
}

func TestOnlyOwnerGetsUnmarkedCopy(t *testing.T) {
	s, m := newTestService(t, nil)
	raw, err := s.storage.Read(mediapath.Full, m.Key)
	if err != nil {
		t.Fatal(err)
	}
	token := testTickets.ForPair(m.ID, 5, owner, friend, false, testNow)
	mine, err := s.Open(context.Background(), Viewer{ID: owner, Name: "o"}, token, mediapath.Full, testNow)
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := s.Open(context.Background(), Viewer{ID: friend, Name: "f"}, token, mediapath.Full, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(mine.Body, raw) {
		t.Error("the owner must get their file unchanged")
	}
	if bytes.Equal(theirs.Body, raw) {
		t.Error("anyone else must get a marked copy")
	}
}

func TestOpenOwn(t *testing.T) {
	ob := &fakeObscurer{faces: 2}
	s, m := newTestService(t, ob)
	blurred, faces, err := s.Blur(context.Background(), owner, m.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if faces != 2 || blurred.SourceID != m.ID || !bytes.Equal(blurred.SHA256, m.SHA256) {
		t.Fatalf("blurred = %+v faces=%d; must point at the original and share its hash", blurred, faces)
	}
	again, _, err := s.Blur(context.Background(), owner, blurred.ID, true)
	if err != nil || again.SourceID != m.ID || !ob.whole.Load() {
		t.Fatalf("re-blurring a copy must start from the original: %+v %v", again, err)
	}

	tests := []struct {
		name    string
		viewer  Viewer
		variant mediapath.Variant
		want    error
	}{
		{"owner", Viewer{ID: owner}, mediapath.Full, nil},
		{"owner original", Viewer{ID: owner}, mediapath.Original, nil},
		{"staff original", Viewer{ID: stranger, Staff: true}, mediapath.Original, nil},
		{"stranger", Viewer{ID: stranger}, mediapath.Full, ErrNotFound},
		{"stranger original", Viewer{ID: stranger}, mediapath.Original, ErrNotFound},
		{"bad variant", Viewer{ID: owner}, "../x", ErrBadVariant},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := s.OpenOwn(context.Background(), tt.viewer, blurred.ID, tt.variant, testNow)
			if !errors.Is(err, tt.want) {
				t.Errorf("OpenOwn = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestBlurFailsClosed(t *testing.T) {
	for name, ob := range map[string]Obscurer{"off": nil, "sidecar down": &fakeObscurer{err: errors.New("refused")}} {
		t.Run(name, func(t *testing.T) {
			s, m := newTestService(t, ob)
			if _, _, err := s.Blur(context.Background(), owner, m.ID, false); !errors.Is(err, ErrBlurOff) {
				t.Errorf("Blur = %v, want ErrBlurOff", err)
			}
		})
	}
	s, m := newTestService(t, &fakeObscurer{})
	if _, _, err := s.Blur(context.Background(), friend, m.ID, false); !errors.Is(err, ErrNotOwner) {
		t.Errorf("blurring someone else's photo = %v, want ErrNotOwner", err)
	}
}

func TestCapturedNamesOwnerOnlyForThePairsOtherPerson(t *testing.T) {
	s, m := newTestService(t, nil)
	pair := testTickets.ForPair(m.ID, 77, owner, friend, true, testNow)
	tests := []struct {
		name    string
		viewer  uint64
		token   string
		wantErr bool
	}{
		{"friend", friend, pair, false},
		{"owner of the photo", owner, pair, true},
		{"not in the chat", stranger, pair, true},
		{"room image", friend, testTickets.ForRoom(m.ID, 90, 1, false, testNow), true},
		{"forged ticket", friend, "nope", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotOwner, msg, err := s.Captured(context.Background(), tt.viewer, tt.token, testNow)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Captured = %d, %d, want an error", gotOwner, msg)
				}
				return
			}
			if err != nil || gotOwner != owner || msg != 77 {
				t.Fatalf("Captured = %d, %d, %v; want %d, 77", gotOwner, msg, err, owner)
			}
		})
	}
}

// Two decodes that together need more than the budget run one after the
// other; a small one still runs beside a large one.
func TestDecodesShareOneMemoryBudget(t *testing.T) {
	s, _ := newTestService(t, nil)
	s.minCost = 1
	large := int64(decodeBudget * 3 / 4)
	started, release := make(chan struct{}), make(chan struct{})
	go func() {
		_, _ = withMemory(context.Background(), s, large, func() (int, error) {
			close(started)
			<-release
			return 0, nil
		})
	}()
	<-started
	defer close(release)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := withMemory(ctx, s, large, func() (int, error) { return 0, nil }); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("second large decode: got %v, want it to wait", err)
	}
	if _, err := withMemory(context.Background(), s, markCost, func() (int, error) { return 0, nil }); err != nil {
		t.Fatalf("small decode beside a large one: %v", err)
	}
}

// A moderator removing a message must take its image with it: the ticket
// in the message outlives the removal. Nobody opens it by ticket after
// that, its sender included; the sender still has it at /media/own.
func TestRemovedMessageImageNoLongerOpens(t *testing.T) {
	s, m := newTestService(t, nil)
	const messageID = 91
	token := testTickets.ForRoom(m.ID, messageID, 1, false, testNow)
	open := func(v uint64) error {
		_, err := s.Open(context.Background(), Viewer{ID: v, Name: "v"}, token, mediapath.Full, testNow)
		return err
	}
	if err := open(stranger); err != nil {
		t.Fatalf("before removal: %v", err)
	}
	s.repo.(*memRepo).hideMessage(messageID)
	for _, v := range []uint64{stranger, friend, owner} {
		if err := open(v); !errors.Is(err, ErrMessageRemoved) {
			t.Errorf("viewer %d after removal: got %v, want ErrMessageRemoved", v, err)
		}
	}
	if _, _, err := s.OpenOwn(context.Background(), Viewer{ID: owner, Name: "o"}, m.ID, mediapath.Full, testNow); err != nil {
		t.Errorf("owner's own copy: %v", err)
	}
	// Another message that shares the same image is untouched.
	other := testTickets.ForRoom(m.ID, messageID+1, 1, false, testNow)
	if _, err := s.Open(context.Background(), Viewer{ID: stranger, Name: "v"}, other, mediapath.Full, testNow); err != nil {
		t.Errorf("other message with the same image: %v", err)
	}
}

// TestAttachBlurredLinksLikeTheSidecar checks a copy blurred in the
// browser is stored as the sidecar's are: linked to the original, carrying
// its hash, and openable as an original only by its owner; and that only a
// same-size copy of one's own photo is accepted.
func TestAttachBlurredLinksLikeTheSidecar(t *testing.T) {
	s, m := newTestService(t, nil) // no face service: the browser did the work
	ctx := context.Background()

	blurred, err := s.AttachBlurred(ctx, owner, m.ID, grayJPEG(t, 400, 300))
	if err != nil {
		t.Fatal(err)
	}
	if blurred.SourceID != m.ID || !bytes.Equal(blurred.SHA256, m.SHA256) || blurred.ID == m.ID {
		t.Fatalf("blurred = %+v; must be a new image pointing at the original, with its hash", blurred)
	}
	again, err := s.AttachBlurred(ctx, owner, blurred.ID, grayJPEG(t, 400, 300))
	if err != nil || again.SourceID != m.ID {
		t.Fatalf("a copy of a copy must link to the original: %+v %v", again, err)
	}
	if _, _, err := s.OpenOwn(ctx, Viewer{ID: owner}, blurred.ID, mediapath.Original, testNow); err != nil {
		t.Errorf("owner opening the original behind the copy: %v", err)
	}
	if _, _, err := s.OpenOwn(ctx, Viewer{ID: stranger}, blurred.ID, mediapath.Original, testNow); !errors.Is(err, ErrNotFound) {
		t.Errorf("a stranger opening the original = %v, want ErrNotFound", err)
	}

	if _, err := s.AttachBlurred(ctx, owner, m.ID, grayJPEG(t, 200, 150)); !errors.Is(err, ErrBlurredSize) {
		t.Errorf("a different-size image = %v, want ErrBlurredSize", err)
	}
	if _, err := s.AttachBlurred(ctx, friend, m.ID, grayJPEG(t, 400, 300)); !errors.Is(err, ErrNotOwner) {
		t.Errorf("attaching to someone else's photo = %v, want ErrNotOwner", err)
	}
}
