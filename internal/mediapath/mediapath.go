// Package mediapath is the single definition of where image variants live on
// disk and at which URLs they are opened. It has no dependencies so any
// package can build media URLs without importing the media service.
//
// No image has a public URL. An image is opened either by its owner (and
// staff) by id, or by anyone else through a signed ticket that names who
// may open it (see package mediaticket). Both need a signed-in request.
package mediapath

import (
	"path"
	"strconv"
	"strings"
)

type Variant string

const (
	Full  Variant = "full"  // longest side 1280px
	Thumb Variant = "thumb" // longest side 320px
	// Original is not stored separately: it names the unblurred image
	// behind a blurred copy, open only to its owner and staff.
	Original Variant = "original"
)

// Variants are the files stored for every image.
var Variants = []Variant{Full, Thumb}

// AnimatedPrefix starts the key of an animated GIF. Keys are otherwise
// lowercase base32 (a-z, 2-7), so "0" never begins a still image's key and
// the key alone says which file type to serve: no column, no lookup.
const AnimatedPrefix = "0"

func Animated(key string) bool { return strings.HasPrefix(key, AnimatedPrefix) }

// File is the path of a variant relative to the storage root.
func File(v Variant, key string) string {
	ext := ".jpg"
	if Animated(key) {
		ext = ".gif"
	}
	return path.Join(string(v), key+ext)
}

// OwnURL opens one of the caller's own images (or any image, for staff).
func OwnURL(id uint64, v Variant) string {
	return "/media/own/" + strconv.FormatUint(id, 10) + "/" + string(v)
}

// TicketURL opens an image someone shared, with the ticket they were given.
func TicketURL(ticket string, v Variant) string {
	return "/media/t/" + ticket + "/" + string(v)
}
