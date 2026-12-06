package auth

import (
	_ "embed"
	"strings"
	"sync"

	"github.com/v3danth/free-chat/internal/apperr"
)

// commonPasswordList is the 20,000 most used passwords of 8 or more
// characters, lower-cased, most used first. Source: the UK NCSC list of
// the 100,000 passwords most seen in breaches, from SecLists
// (Passwords/Common-Credentials/100k-most-used-passwords-NCSC.txt).
//
//go:embed common-passwords.txt
var commonPasswordList string

var errCommonPassword = apperr.New(apperr.Invalid, "this password is too common and easy to guess, pick another")

// commonPasswords is built on first use: about 1 MB that a server which
// never sees a sign-up should not hold.
var commonPasswords = sync.OnceValue(func() map[string]struct{} {
	set := make(map[string]struct{}, 20000)
	for line := range strings.Lines(commonPasswordList) {
		set[strings.TrimRight(line, "\r\n")] = struct{}{}
	}
	return set
})

// isCommonPassword says whether password is on the list. Attackers who
// guess slowly from many addresses try these first, so the rate limits
// alone cannot protect an account that uses one.
func isCommonPassword(password string) bool {
	_, ok := commonPasswords()[strings.ToLower(password)]
	return ok
}
