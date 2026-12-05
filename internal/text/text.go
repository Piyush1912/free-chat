// Package text holds small pure string helpers shared across packages.
package text

import "strings"

// SingleSpaced is s with every run of spaces, tabs and line breaks made
// one space, and none at either end. Names, tags and places are kept this
// way, so two that differ only in spacing are the same.
func SingleSpaced(s string) string { return strings.Join(strings.Fields(s), " ") }

// Truncate returns at most n runes of s without splitting a UTF-8 sequence.
func Truncate(s string, n int) string {
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}
