package user

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/database/dbtest"
)

func member(name, email string) User {
	hash := "x"
	return User{Kind: KindMember, Role: RoleUser, Email: &email, PasswordHash: &hash,
		Profile: Profile{Name: name, Gender: GenderOther, Age: 30}}
}

func guest(name string) User {
	return User{Kind: KindGuest, Role: RoleUser, Profile: Profile{Name: name, Gender: GenderMale, Age: 20}}
}

// TestNamesAndEmailsMatchLikeTheHub checks the rules MySQL's collation
// used to give us: member names and emails are unique ignoring case (and
// names ignoring accents), while guests may share a name.
func TestNamesAndEmailsMatchLikeTheHub(t *testing.T) {
	ctx := context.Background()
	r := NewRepository(dbtest.Open(t))

	asha, err := r.Create(ctx, member("Séc", "sec@example.com"))
	if err != nil || asha.ID == 0 || asha.Profile.Tags == nil || asha.CreatedAt.IsZero() {
		t.Fatalf("Create = %+v, %v", asha, err)
	}
	if _, err := r.Create(ctx, member("sec", "other@example.com")); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("a member name that differs only by case and accent: %v, want ErrNameTaken", err)
	}
	if _, err := r.Create(ctx, member("Someone", "SEC@Example.com")); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("the same email in other case: %v, want ErrEmailTaken", err)
	}
	if got, err := r.GetByEmail(ctx, "SEC@EXAMPLE.COM"); err != nil || got.ID != asha.ID {
		t.Fatalf("GetByEmail ignoring case = %+v, %v", got, err)
	}

	g1, err := r.Create(ctx, guest("Ravi"))
	if err != nil {
		t.Fatal(err)
	}
	g2, err := r.Create(ctx, guest("ravi"))
	if err != nil {
		t.Fatalf("two guests may share a name: %v", err)
	}
	if claimed, err := r.IsGuestNameClaimedSince(ctx, "RAVI", g1.ID); err != nil || !claimed {
		t.Fatalf("IsGuestNameClaimedSince = %v, %v", claimed, err)
	}
	if err := r.RevokeGuestsNamed(ctx, "Rávi", g2.ID); err != nil {
		t.Fatal(err)
	}
	old, _ := r.GetByID(ctx, g1.ID)
	kept, _ := r.GetByID(ctx, g2.ID)
	if old.TokenVersion != 1 || kept.TokenVersion != 0 {
		t.Fatalf("token versions old=%d kept=%d; only the older guest loses the name", old.TokenVersion, kept.TokenVersion)
	}
}

// TestBansAndMutesKeepTheirTime checks times round-trip as UTC whatever
// the machine's zone, and a ban revokes tokens while lifting it does not.
func TestBansAndMutesKeepTheirTime(t *testing.T) {
	old := time.Local
	time.Local = time.FixedZone("IST", 5*3600+1800)
	t.Cleanup(func() { time.Local = old })
	ctx := context.Background()
	r := NewRepository(dbtest.Open(t))
	u, err := r.Create(ctx, guest("kit"))
	if err != nil {
		t.Fatal(err)
	}

	until := time.Now().Add(90 * time.Minute).Truncate(time.Second)
	if err := r.SetBan(ctx, u.ID, &until); err != nil {
		t.Fatal(err)
	}
	if err := r.SetMute(ctx, u.ID, &until); err != nil {
		t.Fatal(err)
	}
	got, _ := r.GetByID(ctx, u.ID)
	if got.BannedUntil == nil || !got.BannedUntil.Equal(until) || !got.MutedUntil.Equal(until) || got.TokenVersion != 1 {
		t.Fatalf("after ban: banned=%v muted=%v tokens=%d, want %v and 1", got.BannedUntil, got.MutedUntil, got.TokenVersion, until)
	}
	if !got.BannedAt(time.Now()) {
		t.Fatal("ban not running")
	}
	if err := r.SetBan(ctx, u.ID, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.GetByID(ctx, u.ID); got.BannedUntil != nil || got.TokenVersion != 1 {
		t.Fatalf("after unban: %v, tokens %d", got.BannedUntil, got.TokenVersion)
	}
	if err := r.SetBan(ctx, 999, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ban a missing user: %v", err)
	}
	if err := r.TouchMany(ctx, []uint64{u.ID}); err != nil {
		t.Fatal(err)
	}
}
