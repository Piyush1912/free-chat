package auth

import (
	"strings"

	"github.com/v3danth/free-chat/internal/apperr"
)

// ErrEmailProvider refuses an address at a provider Drift does not take.
// Big free providers check that a person signs up, which makes a throwaway
// or private-domain account for ban dodging cost more (docs/signup-defenses.md).
var ErrEmailProvider = apperr.New(apperr.Invalid, "use an email from Gmail, Outlook, Yahoo, iCloud or AOL")

// mainstreamEmailDomains are the providers members may sign up with.
var mainstreamEmailDomains = []string{
	"gmail.com", "googlemail.com",
	"outlook.com", "hotmail.com", "live.com", "msn.com", "hotmail.co.uk", "outlook.in", "live.co.uk",
	"yahoo.com", "yahoo.co.uk", "yahoo.co.in", "yahoo.ca", "yahoo.com.au", "ymail.com", "rocketmail.com",
	"icloud.com", "me.com", "mac.com",
	"aol.com",
}

// EmailDomains is the set of email domains accepted for new accounts.
type EmailDomains map[string]bool

// NewEmailDomains is the mainstream list plus extra, which lets a test or
// development server add a domain such as example.test.
func NewEmailDomains(extra []string) EmailDomains {
	set := make(EmailDomains, len(mainstreamEmailDomains)+len(extra))
	for _, d := range mainstreamEmailDomains {
		set[d] = true
	}
	for _, d := range extra {
		if d = strings.ToLower(strings.TrimSpace(d)); d != "" {
			set[d] = true
		}
	}
	return set
}

// Allows reports whether email, already parsed and lower case, is at an
// accepted provider.
func (s EmailDomains) Allows(email string) bool {
	at := strings.LastIndexByte(email, '@')
	return at >= 0 && s[email[at+1:]]
}
