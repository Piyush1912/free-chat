package twostep

import (
	"encoding/base32"
	"strings"
	"testing"
	"time"
)

// rfcSecret is the SHA-1 key from RFC 6238, appendix B.
var rfcSecret = base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte("12345678901234567890"))

// The RFC's 8-digit codes, cut to the 6 digits apps show.
func TestCodesMatchRFC6238(t *testing.T) {
	for _, tc := range []struct {
		unix int64
		code string
	}{
		{59, "287082"},
		{1111111109, "081804"},
		{1234567890, "005924"},
		{2000000000, "279037"},
	} {
		if _, ok := matchingStep(rfcSecret, tc.code, time.Unix(tc.unix, 0), 0); !ok {
			t.Errorf("t=%d: code %s refused", tc.unix, tc.code)
		}
	}
}

func TestMatchingStep(t *testing.T) {
	now := time.Unix(1111111109, 0)
	at := step(now)
	for _, tc := range []struct {
		name string
		code string
		when time.Time
		used int64
		ok   bool
	}{
		{"exact", "081804", now, 0, true},
		{"space in the middle", "081 804", now, 0, true},
		{"phone 30 s behind", "081804", now.Add(30 * time.Second), 0, true},
		{"too old", "081804", now.Add(90 * time.Second), 0, false},
		{"already used", "081804", now, at, false},
		{"wrong", "081805", now, 0, false},
		{"five digits", "08180", now, 0, false},
		{"letters", "08180a", now, 0, false},
		{"empty", "", now, 0, false},
	} {
		if _, ok := matchingStep(rfcSecret, tc.code, tc.when, tc.used); ok != tc.ok {
			t.Errorf("%s: ok = %v, want %v", tc.name, ok, tc.ok)
		}
	}
}

func TestSetupLink(t *testing.T) {
	link := SetupLink("Drift", "mod@example.com", "ABC")
	if !strings.HasPrefix(link, "otpauth://totp/Drift:mod@example.com?") || !strings.Contains(link, "secret=ABC") || !strings.Contains(link, "issuer=Drift") {
		t.Fatalf("link = %s", link)
	}
}

func TestNewSecretIsRandom(t *testing.T) {
	a, _ := NewSecret()
	b, _ := NewSecret()
	if a == b || len(a) != 32 {
		t.Fatalf("secrets %q %q", a, b)
	}
}
