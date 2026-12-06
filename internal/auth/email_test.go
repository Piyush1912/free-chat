package auth

import "testing"

func TestEmailDomainsAllowMainstreamOnly(t *testing.T) {
	domains := NewEmailDomains([]string{" Example.TEST ", ""})
	for _, tc := range []struct {
		email string
		want  bool
	}{
		{"asha@gmail.com", true},
		{"asha@yahoo.co.in", true},
		{"asha@icloud.com", true},
		{"asha@example.test", true},
		{"asha@mycompany.com", false},
		{"asha@proton.me", false},
		{"asha@gmail.com.evil.io", false},
		{"asha@sub.gmail.com", false},
		{"no-at-sign", false},
	} {
		if got := domains.Allows(tc.email); got != tc.want {
			t.Errorf("Allows(%q) = %v, want %v", tc.email, got, tc.want)
		}
	}
}
