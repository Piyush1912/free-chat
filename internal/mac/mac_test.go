package mac

import (
	"crypto/hmac"
	"crypto/sha256"
	"sync"
	"testing"
)

func reference(key, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(data)
	return h.Sum(nil)
}

func TestTagIsHMACSHA256(t *testing.T) {
	secret := []byte("a server secret of some length")
	k := New(secret)
	for _, data := range []string{"", "203.0.113.9", "a longer input that spans more than one sixty-four byte SHA-256 block"} {
		var got [Size]byte
		k.Tag(&got, []byte(data))
		if want := reference(secret, []byte(data)); !hmac.Equal(got[:], want) {
			t.Errorf("Tag(%q) = %x, want %x", data, got, want)
		}
	}
}

func TestDeriveKeysByLabel(t *testing.T) {
	secret := []byte("a server secret of some length")
	sub := reference(secret, []byte("purpose v1"))
	var got [Size]byte
	Derive(secret, "purpose v1").Tag(&got, []byte("data"))
	if want := reference(sub, []byte("data")); !hmac.Equal(got[:], want) {
		t.Fatalf("derived tag %x, want %x", got, want)
	}
	var other [Size]byte
	Derive(secret, "purpose v2").Tag(&other, []byte("data"))
	if hmac.Equal(got[:], other[:]) {
		t.Fatal("two labels gave the same key")
	}
}

func TestEqual(t *testing.T) {
	k := New([]byte("secret"))
	data := []byte("data")
	var full [Size]byte
	k.Tag(&full, data)
	wrong := append([]byte(nil), full[:16]...)
	wrong[3] ^= 1
	for _, tc := range []struct {
		name string
		tag  []byte
		want bool
	}{
		{"full tag", full[:], true},
		{"first 16 bytes", full[:16], true},
		{"one bit off", wrong, false},
		{"empty", nil, false},
		{"longer than a tag", append(full[:], 0), false},
	} {
		if got := k.Equal(tc.tag, data); got != tc.want {
			t.Errorf("%s: Equal = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// Many requests tag at once; each must get its own state.
func TestConcurrentTags(t *testing.T) {
	k := New([]byte("secret"))
	want := reference([]byte("secret"), []byte("203.0.113.9"))
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 1000 {
				var got [Size]byte
				k.Tag(&got, []byte("203.0.113.9"))
				if !hmac.Equal(got[:], want) {
					t.Error("a concurrent tag came out wrong")
					return
				}
			}
		})
	}
	wg.Wait()
}

func BenchmarkTag(b *testing.B) {
	k := New([]byte("a server secret of some length"))
	data := []byte("17 bytes of body")
	var out [Size]byte
	b.ReportAllocs()
	for b.Loop() {
		k.Tag(&out, data)
	}
}

// BenchmarkTagFresh is what every call cost before this package: HMAC
// built from the key each time.
func BenchmarkTagFresh(b *testing.B) {
	key, data := []byte("a server secret of some length"), []byte("17 bytes of body")
	b.ReportAllocs()
	for b.Loop() {
		reference(key, data)
	}
}
