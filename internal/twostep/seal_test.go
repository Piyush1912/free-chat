package twostep

import (
	"strings"
	"testing"
)

func TestSealedSecretsOpenOnlyHere(t *testing.T) {
	s := newSealer("server-secret")
	stored, err := s.seal("JBSWY3DPEHPK3PXP", 7)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored, sealedPrefix) || strings.Contains(stored, "JBSWY3DPEHPK3PXP") {
		t.Fatalf("stored = %q", stored)
	}
	if got, err := s.open(stored, 7); err != nil || got != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("open: %q, %v", got, err)
	}
	if _, err := s.open(stored, 8); err == nil {
		t.Fatal("a secret moved to another person's row opened")
	}
	if _, err := newSealer("other-secret").open(stored, 7); err == nil {
		t.Fatal("another server's key opened it")
	}
	again, _ := s.seal("JBSWY3DPEHPK3PXP", 7)
	if again == stored {
		t.Fatal("two seals of one secret are equal: the nonce is not random")
	}
	if got, _ := s.open("PLAINOLDROW", 7); got != "PLAINOLDROW" {
		t.Fatal("a row from before sealing must still read")
	}
}
