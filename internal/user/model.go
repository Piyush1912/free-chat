package user

import (
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/text"
)

type Kind string

const (
	KindGuest  Kind = "guest"
	KindMember Kind = "member"
)

type Role string

const (
	RoleUser      Role = "user"
	RoleModerator Role = "moderator"
	RoleAdmin     Role = "admin"
)

func (r Role) rank() int {
	switch r {
	case RoleAdmin:
		return 2
	case RoleModerator:
		return 1
	}
	return 0
}

// AtLeast reports whether r has min's privileges.
func (r Role) AtLeast(min Role) bool { return r.rank() >= min.rank() }

// Outranks reports whether r may moderate someone holding other.
func (r Role) Outranks(other Role) bool { return r.rank() > other.rank() }

func ParseRole(s string) (Role, bool) {
	switch r := Role(s); r {
	case RoleUser, RoleModerator, RoleAdmin:
		return r, true
	}
	return "", false
}

type Gender string

const (
	GenderMale      Gender = "male"
	GenderFemale    Gender = "female"
	GenderNonBinary Gender = "non-binary"
	GenderFemboy    Gender = "femboy"
	GenderOther     Gender = "other"
	GenderCouple    Gender = "couple"
)

// Profile is the public card. A Profile value only exists once ParseProfile
// has accepted it.
type Profile struct {
	Name     string
	Gender   Gender
	Age      uint8
	Tags     []string // what they are here for, in their own words
	About    string
	Location string
}

type User struct {
	ID       uint64
	Kind     Kind
	Role     Role
	Profile  Profile
	Settings Settings
	// Country is set server-side from GeoIP; "" when unknown.
	Country string
	PhotoID *uint64
	// PhotoKey is the file key of PhotoID while that photo is not removed.
	PhotoKey     *string
	Email        *string
	PasswordHash *string
	TokenVersion uint32
	BannedUntil  *time.Time
	MutedUntil   *time.Time
	IPHash       []byte
	// TermsVersion is the terms of use the user last agreed to; "" if none.
	TermsVersion string
	LastSeenAt   time.Time
	CreatedAt    time.Time
}

// TermsVersion is the current terms of use (web/terms.html). Change it
// when the terms change, so everyone is asked to agree again.
const TermsVersion = "2026-11-19"

func (u User) BannedAt(now time.Time) bool { return u.BannedUntil != nil && now.Before(*u.BannedUntil) }

// Limits mirror the column checks in internal/database/schema.sql.
const (
	minAge      = 18
	maxAge      = 99
	maxName     = 32
	maxAbout    = 140
	maxLocation = 40
	maxTags     = 3
	maxTag      = 20
)

// Names allow any script's letters and combining marks (Devanagari matras
// are marks, not letters), digits, underscores and single inner spaces.
var namePattern = regexp.MustCompile(`^[\p{L}\p{M}\p{N}_]+( [\p{L}\p{M}\p{N}_]+)*$`)

// Locations also allow common punctuation: "Delhi NCR", "St. John's, NL".
var locationPattern = regexp.MustCompile(`^[\p{L}\p{M}\p{N} .,'()-]*$`)

// reserved stops anyone but staff from looking like staff.
var reserved = []string{"admin", "moderator", "official", "staff", "support", "system"}

var (
	errName     = apperr.New(apperr.Invalid, "name must be 2-32 letters or numbers")
	errReserved = apperr.New(apperr.Invalid, "that name is reserved")
	errGender   = apperr.New(apperr.Invalid, "gender must be one of male, female, non-binary, femboy, other, couple")
	errAge      = apperr.New(apperr.Invalid, "you must be 18 or older")
	errTags     = apperr.New(apperr.Invalid, "add up to 3 tags of 1-20 letters or numbers each")
	errAbout    = apperr.New(apperr.Invalid, "about must be at most 140 characters")
	errLocation = apperr.New(apperr.Invalid, "location must be at most 40 letters")
)

// ParseName validates a display name; collapses runs of spaces first.
func ParseName(raw string) (string, error) {
	name := strings.Join(strings.Fields(raw), " ")
	if n := utf8.RuneCountInString(name); n < 2 || n > maxName || !namePattern.MatchString(name) || hasStackedMarks(name) {
		return "", errName
	}
	if isReserved(name) {
		return "", errReserved
	}
	return name, nil
}

// maxMarks caps the combining marks on one letter. Real names need at most
// three (a Hindi letter with a dot, a vowel sign and a nasal mark); more
// only pile up into tall smears that cover other people's lines.
const maxMarks = 3

func hasStackedMarks(name string) bool {
	marks := 0
	for _, r := range name {
		if !unicode.IsMark(r) {
			marks = 0
			continue
		}
		if marks++; marks > maxMarks {
			return true
		}
	}
	return false
}

// isReserved reports whether name spells a staff word, compared by
// skeleton so look-alikes such as "\u0430dmin" (Cyrillic a), "\uff41dmin"
// (full-width a), "adm\u0301in" or "adm1n" count too.
func isReserved(name string) bool {
	letters := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) {
			return r
		}
		return -1
	}, string(text.AppendSkeleton(nil, name)))
	for _, word := range reserved {
		if strings.Contains(letters, word) {
			return true
		}
	}
	return false
}

// NameKey is the form in which two names are the same name: case and
// accents ignored, as the users table compares them (see text.Fold).
func NameKey(name string) string { return text.Fold(name) }

func ParseGender(s string) (Gender, error) {
	switch g := Gender(s); g {
	case GenderMale, GenderFemale, GenderNonBinary, GenderFemboy, GenderOther, GenderCouple:
		return g, nil
	}
	return "", errGender
}

var tagPattern = regexp.MustCompile(`^[\p{L}\p{M}\p{N}_ -]+$`)

// ParseTags cleans free-form "here to" tags: spaces collapsed, empty ones
// dropped, duplicates (ignoring case) removed, at most maxTags kept.
func ParseTags(raw []string) ([]string, error) {
	tags := []string{}
	seen := map[string]bool{}
	for _, r := range raw {
		tag := strings.Join(strings.Fields(r), " ")
		if tag == "" || seen[strings.ToLower(tag)] {
			continue
		}
		if utf8.RuneCountInString(tag) > maxTag || !tagPattern.MatchString(tag) || len(tags) == maxTags {
			return nil, errTags
		}
		seen[strings.ToLower(tag)] = true
		tags = append(tags, tag)
	}
	return tags, nil
}

// ParseAbout drops control and invisible format characters (see
// text.Clean), so a card cannot reorder or hide its own text.
func ParseAbout(s string) (string, error) {
	about := strings.TrimSpace(text.Clean(s))
	if utf8.RuneCountInString(about) > maxAbout {
		return "", errAbout
	}
	return about, nil
}

func ParseLocation(s string) (string, error) {
	loc := strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(loc) > maxLocation || !locationPattern.MatchString(loc) {
		return "", errLocation
	}
	return loc, nil
}

// Screen checks one piece of user text against the word filter: the
// cleaned text, whether anything was masked, and whether it must be rejected.
type Screen func(string) (cleaned string, masked, blocked bool)

var (
	errNameWords = apperr.New(apperr.Invalid, "that name is not allowed")
	errTextWords = apperr.New(apperr.Invalid, "your profile contains words that are not allowed")
	errTagWords  = apperr.New(apperr.Invalid, "a tag contains words that are not allowed")
)

// Screened applies the word filter to everything others will read. A name
// or tag is rejected outright if it trips the filter; about and location
// keep the masked text unless a word is blocked.
func (p Profile) Screened(screen Screen) (Profile, error) {
	if _, masked, blocked := screen(p.Name); masked || blocked {
		return Profile{}, errNameWords
	}
	for _, tag := range p.Tags {
		if _, masked, blocked := screen(tag); masked || blocked {
			return Profile{}, errTagWords
		}
	}
	about, _, aboutBlocked := screen(p.About)
	location, _, locBlocked := screen(p.Location)
	if aboutBlocked || locBlocked {
		return Profile{}, errTextWords
	}
	p.About, p.Location = about, location
	return p, nil
}

// ProfileInput is the untrusted shape every boundary decodes into.
type ProfileInput struct {
	Name     string   `json:"name"`
	Gender   string   `json:"gender"`
	Age      int      `json:"age"`
	Tags     []string `json:"tags"`
	About    string   `json:"about"`
	Location string   `json:"location"`
}

func (in ProfileInput) Parse() (Profile, error) {
	name, err := ParseName(in.Name)
	if err != nil {
		return Profile{}, err
	}
	gender, err := ParseGender(in.Gender)
	if err != nil {
		return Profile{}, err
	}
	if in.Age < minAge || in.Age > maxAge {
		return Profile{}, errAge
	}
	tags, err := ParseTags(in.Tags)
	if err != nil {
		return Profile{}, err
	}
	about, err := ParseAbout(in.About)
	if err != nil {
		return Profile{}, err
	}
	location, err := ParseLocation(in.Location)
	if err != nil {
		return Profile{}, err
	}
	return Profile{Name: name, Gender: gender, Age: uint8(in.Age), Tags: tags, About: about, Location: location}, nil
}
