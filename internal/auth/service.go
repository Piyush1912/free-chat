package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/filter"
	"github.com/v3danth/free-chat/internal/geo"
	"github.com/v3danth/free-chat/internal/mac"
	"github.com/v3danth/free-chat/internal/pow"
	"github.com/v3danth/free-chat/internal/ratelimit"
	"github.com/v3danth/free-chat/internal/switches"
	"github.com/v3danth/free-chat/internal/user"
)

var (
	ErrInvalidCredentials = apperr.New(apperr.Unauthorized, "invalid credentials")
	ErrSessionEnded       = apperr.New(apperr.Unauthorized, "session ended, please join again")
	ErrBanned             = apperr.New(apperr.Forbidden, "you are banned")
	ErrTooManySignups     = apperr.New(apperr.RateLimited, "too many new profiles from your network, try again later")
	ErrTooManyLogins      = apperr.New(apperr.RateLimited, "too many sign-in attempts, try again in a few minutes")
	ErrTooManyAccounts    = apperr.New(apperr.RateLimited, "too many new accounts from your network today, try again tomorrow")
	ErrNameInUse          = apperr.New(apperr.Conflict, "someone here is using that name")
	ErrNameClaimed        = apperr.New(apperr.Unauthorized, "someone took your name while you were away, pick another")
	ErrAnonymous          = apperr.New(apperr.Forbidden, "Drift does not allow VPNs, proxies or Tor. Turn it off and try again")
	ErrTerms              = apperr.New(apperr.Invalid, "please agree to the terms of use and privacy policy")
	ErrCodeNeeded         = apperr.NewCoded(apperr.Unauthorized, "code_needed", "enter the 6-digit code from your authenticator app")
	ErrTwoStepNeeded      = apperr.NewCoded(apperr.Forbidden, "two_step_needed", "turn on two-step sign-in first: open Me, then Two-step sign-in")
)

// dummyHash lets Login spend the same bcrypt time whether or not the email
// exists, so response timing does not reveal registered emails.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("timing-equalizer"), bcrypt.DefaultCost)

// Anonymizers knows VPN, proxy, Tor and hosting networks.
type Anonymizers interface {
	IsAnonymous(ip string) bool
}

// Guards are the checks every visitor passes on the way in. A nil field
// switches that check off (tests, local tools).
type Guards struct {
	// Anonymizers refuses anonymous networks at sign-up, sign-in and on
	// every resumed request, so a ban cannot be dodged with a VPN.
	Anonymizers Anonymizers
	// Proofs checks the proof of work a sign-up carries.
	Proofs *pow.Issuer
	// EmailDomains limits new accounts to mainstream providers; nil
	// takes any address.
	EmailDomains EmailDomains
	// CalmSignups is how many sign-ups in 10 minutes need no harder proof
	// of work (0 means DefaultCalmSignups). A test server sets it high.
	CalmSignups int
	// TwoStep checks staff codes; nil turns the second step off.
	TwoStep TwoStep
	// StaffTwoStep makes staff turn the second step on before any staff
	// tool works. Off only for a test server.
	StaffTwoStep bool
	// Switches can pause new accounts and guest cards; nil never pauses.
	Switches *switches.Board
}

// TwoStep is the second sign-in step staff take (internal/twostep).
type TwoStep interface {
	IsOn(ctx context.Context, userID uint64) (bool, error)
	Check(ctx context.Context, userID uint64, code string) error
}

// Entry is what the entry form sends besides the profile: agreement to
// the terms and the human check.
type Entry struct {
	AcceptTerms bool
	Proof       Proof
	// Honeypot is a field people never see; only a bot fills it in.
	Honeypot string
}

// Proof is a solved pow challenge.
type Proof = pow.Proof

type IPBans interface {
	IsIPBanned(ctx context.Context, ipHash []byte) (bool, error)
}

// Presence answers who is connected right now. A name belongs to whoever
// is online with it; only a name nobody is using may change hands.
type Presence interface {
	IsNameOnline(name string) bool
	// OnlineUser is the live copy of a connected user's row. The hub keeps
	// it as current as the table: profile, settings and role changes
	// refresh it, mutes set it, bans disconnect.
	OnlineUser(id uint64) (user.User, bool)
	// SignOut closes the user's live connection and retires the copy of
	// their row that OnlineUser serves, so a revoked token stops working at
	// once rather than when the socket drops.
	SignOut(id uint64)
	// UpdateUser replaces the live copy of a connected user's row and
	// tells everyone their card changed; a no-op for someone offline.
	UpdateUser(u user.User)
}

// Identity is a resumed, live caller.
type Identity struct {
	UserID uint64
	Kind   user.Kind
	Role   user.Role
	Name   string
	// User is the row Resume read for this request, so a handler that
	// needs it does not read it again.
	User user.User
}

func IdentityOf(u user.User) Identity {
	return Identity{UserID: u.ID, Kind: u.Kind, Role: u.Role, Name: u.Profile.Name, User: u}
}

type Session struct {
	Token string
	User  user.User
}

// Origin is where a request came from, resolved at the HTTP boundary.
type Origin struct {
	IP string
}

type GuestSignup struct {
	Profile user.Profile
	Origin  Origin
	Entry   Entry
}

type Registration struct {
	Profile  user.Profile
	Email    string
	Password string
	Origin   Origin
	Entry    Entry
}

type Credentials struct {
	Email       string
	Password    string
	Origin      Origin
	AcceptTerms bool
	// Code is the authenticator code; only staff with two-step on need it.
	Code string
}

type Service struct {
	users    user.Repository
	tokens   Tokens
	ipBans   IPBans
	presence Presence
	geo      geo.Locator
	words    *filter.Live
	guards   Guards
	// ipKey is the raw server secret, as before the shared mac package, so
	// IP hashes already stored (users, bans, banned devices) still match.
	ipKey   *mac.Key
	signups *ratelimit.Limiter
	// Sign-in attempts, per IP and per email: both are checked before the
	// (deliberately slow) password comparison.
	loginsByIP    *ratelimit.Limiter
	loginsByEmail *ratelimit.Limiter
	// membersByIP caps new accounts per network per day. Guests come and
	// go; an account is kept, so a bot farm on one clean address must not
	// be able to make hundreds of them.
	membersByIP *ratelimit.Limiter
	// signups counts sign-ups across the site, to raise the proof of work
	// during a surge from many addresses at once.
	signupsSeen signupCounter
}

func NewService(users user.Repository, tokens Tokens, ipBans IPBans, presence Presence, locator geo.Locator, words *filter.Live, guards Guards, ipKey string) *Service {
	return &Service{
		users:    users,
		tokens:   tokens,
		ipBans:   ipBans,
		presence: presence,
		geo:      locator,
		words:    words,
		guards:   guards,
		ipKey:    mac.New([]byte(ipKey)),
		// Generous: Indian mobile carriers put many people behind one IP.
		signups:       ratelimit.New(ratelimit.Config{Rate: 30, Window: 10 * time.Minute}),
		loginsByIP:    ratelimit.New(ratelimit.Config{Rate: 20, Window: 10 * time.Minute}),
		membersByIP:   ratelimit.New(ratelimit.Config{Rate: 3, Window: 24 * time.Hour}),
		loginsByEmail: ratelimit.New(ratelimit.Config{Rate: 8, Window: 10 * time.Minute}),
	}
}

// HashIP is a keyed hash, so stored values cannot be reversed by
// brute-forcing the IPv4 space.
func (s *Service) HashIP(ip string) []byte {
	var sum [mac.Size]byte
	s.ipKey.Tag(&sum, []byte(ip))
	return sum[:]
}

// Challenge is a fresh proof of work for the entry form.
func (s *Service) Challenge(now time.Time) (pow.Challenge, error) {
	if s.guards.Proofs == nil {
		return pow.Challenge{}, nil
	}
	return s.guards.Proofs.IssueHarder(now, surgeBits(s.signupsSeen.recent(now), s.guards.CalmSignups)), nil
}

// SurgeBits is how many bits the sign-up proof of work is raised right
// now; above 0 means a sign-up surge, which the alerts watch.
func (s *Service) SurgeBits(now time.Time) int {
	return surgeBits(s.signupsSeen.recent(now), s.guards.CalmSignups)
}

// checkEntry is the gate shared by both sign-ups: the terms box, the
// hidden field, and the proof of work.
func (s *Service) checkEntry(e Entry) error {
	if !e.AcceptTerms {
		return ErrTerms
	}
	if e.Honeypot != "" {
		return pow.ErrInvalid
	}
	if s.guards.Proofs == nil {
		return nil
	}
	return s.guards.Proofs.Verify(e.Proof.Challenge, e.Proof.Nonce, time.Now())
}

// allowNewMember is the per-network gate for a new account: the sign-up
// limit every card has, then the tighter daily cap on accounts. A refused
// account still counts toward a surge.
func (s *Service) allowNewMember(ipHash []byte) error {
	s.signupsSeen.add(time.Now())
	if !s.signups.Allow(bucket(ipHash)) {
		return ErrTooManySignups
	}
	if !s.membersByIP.Allow(bucket(ipHash)) {
		return ErrTooManyAccounts
	}
	return nil
}

// checkEmailProvider applies the provider rule to a new member's email.
// Sign-in never checks it, so an account made before the rule still works.
func (s *Service) checkEmailProvider(email string) error {
	if s.guards.EmailDomains != nil && !s.guards.EmailDomains.Allows(email) {
		return ErrEmailProvider
	}
	return nil
}

func (s *Service) CreateGuest(ctx context.Context, g GuestSignup) (Session, error) {
	if err := s.guards.Switches.Check(switches.Guests); err != nil {
		return Session{}, err
	}
	if err := s.checkEntry(g.Entry); err != nil {
		return Session{}, err
	}
	ipHash, err := s.admit(ctx, g.Origin)
	if err != nil {
		return Session{}, err
	}
	s.signupsSeen.add(time.Now()) // refused ones count toward a surge too
	if !s.signups.Allow(bucket(ipHash)) {
		return Session{}, ErrTooManySignups
	}
	profile, err := s.screenedFreeName(g.Profile)
	if err != nil {
		return Session{}, err
	}
	u, err := s.users.Create(ctx, user.User{
		Kind:         user.KindGuest,
		Role:         user.RoleUser,
		Profile:      profile,
		Country:      s.geo.Country(g.Origin.IP),
		IPHash:       ipHash,
		TermsVersion: user.TermsVersion,
	})
	if err != nil {
		return Session{}, err
	}
	if err := s.claimName(ctx, u); err != nil {
		return Session{}, err
	}
	return s.session(u)
}

// screenedFreeName screens a new profile and refuses a name that someone
// online answers to, so nobody can join as a person who is in the room.
func (s *Service) screenedFreeName(p user.Profile) (user.Profile, error) {
	profile, err := p.Screened(s.words.Load().Screen)
	if err != nil {
		return user.Profile{}, err
	}
	if s.presence.IsNameOnline(profile.Name) {
		return user.Profile{}, ErrNameInUse
	}
	return profile, nil
}

// claimName gives u a name its old owner left behind: guests who held it
// lose their sessions, so two people never answer to one name, and they
// are told why when they come back (see sessionEndReason).
func (s *Service) claimName(ctx context.Context, u user.User) error {
	if err := s.users.RevokeGuestsNamed(ctx, u.Profile.Name, u.ID); err != nil {
		return fmt.Errorf("revoke guests named like user %d: %w", u.ID, err)
	}
	return nil
}

func (s *Service) Register(ctx context.Context, reg Registration) (user.User, error) {
	if err := s.guards.Switches.Check(switches.Signups); err != nil {
		return user.User{}, err
	}
	if err := s.checkEntry(reg.Entry); err != nil {
		return user.User{}, err
	}
	if err := s.checkEmailProvider(reg.Email); err != nil {
		return user.User{}, err
	}
	ipHash, err := s.admit(ctx, reg.Origin)
	if err != nil {
		return user.User{}, err
	}
	if err := s.allowNewMember(ipHash); err != nil {
		return user.User{}, err
	}
	profile, err := s.screenedFreeName(reg.Profile)
	if err != nil {
		return user.User{}, err
	}
	u, err := s.createMember(ctx, profile, reg.Email, reg.Password, user.RoleUser, s.geo.Country(reg.Origin.IP), ipHash)
	if err != nil {
		return user.User{}, err
	}
	if u, err = s.withCurrentTerms(ctx, u); err != nil {
		return user.User{}, err
	}
	if err := s.claimName(ctx, u); err != nil {
		return user.User{}, err
	}
	return u, nil
}

var errStaffRole = apperr.New(apperr.Invalid, "staff role must be moderator or admin")

// CreateStaff makes a moderator or admin account. Only the admin calls it
// (the route checks); staff cannot sign themselves up.
func (s *Service) CreateStaff(ctx context.Context, reg Registration, role user.Role) (user.User, error) {
	if !role.AtLeast(user.RoleModerator) {
		return user.User{}, errStaffRole
	}
	return s.createMember(ctx, reg.Profile, reg.Email, reg.Password, role, "", nil)
}

func (s *Service) Login(ctx context.Context, c Credentials) (Session, error) {
	if !c.AcceptTerms {
		return Session{}, ErrTerms
	}
	ipHash, err := s.admit(ctx, c.Origin)
	if err != nil {
		return Session{}, err
	}
	// Both limits count every attempt, so neither one can be used to probe
	// whether the other is exhausted.
	byIP, byEmail := s.loginsByIP.Allow(bucket(ipHash)), s.loginsByEmail.Allow(bucket(s.HashIP("email:"+c.Email)))
	if !byIP || !byEmail {
		return Session{}, ErrTooManyLogins
	}
	u, err := s.users.GetByEmail(ctx, c.Email)
	if err != nil && !errors.Is(err, user.ErrNotFound) {
		return Session{}, err
	}

	hash := dummyHash
	if err == nil && u.PasswordHash != nil {
		hash = []byte(*u.PasswordHash)
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(c.Password)) != nil || err != nil {
		return Session{}, ErrInvalidCredentials
	}
	if u.BannedAt(time.Now()) {
		return Session{}, ErrBanned
	}
	if err := s.checkSecondStep(ctx, u, c.Code); err != nil {
		return Session{}, err
	}
	if u.TermsVersion != user.TermsVersion {
		if u, err = s.withCurrentTerms(ctx, u); err != nil {
			return Session{}, err
		}
	}
	return s.session(u)
}

// checkSecondStep asks staff who turned two-step on for their code. It
// runs after the password, so a code is never checked for a stranger.
func (s *Service) checkSecondStep(ctx context.Context, u user.User, code string) error {
	if s.guards.TwoStep == nil || !u.Role.AtLeast(user.RoleModerator) {
		return nil
	}
	on, err := s.guards.TwoStep.IsOn(ctx, u.ID)
	if err != nil || !on {
		return err
	}
	if code == "" {
		return ErrCodeNeeded
	}
	return s.guards.TwoStep.Check(ctx, u.ID, code)
}

// isStaffReady says whether u may use staff tools: with StaffTwoStep, only
// once their second step is on, so a password alone never reaches them.
func (s *Service) isStaffReady(ctx context.Context, u user.User) (bool, error) {
	if !s.guards.StaffTwoStep || s.guards.TwoStep == nil {
		return true, nil
	}
	return s.guards.TwoStep.IsOn(ctx, u.ID)
}

// withCurrentTerms records that u agreed to the current terms and returns
// u updated to match. Sign-up and sign-in both require the terms box, so
// both keep the stored version current.
func (s *Service) withCurrentTerms(ctx context.Context, u user.User) (user.User, error) {
	if err := s.users.AcceptTerms(ctx, u.ID, user.TermsVersion); err != nil {
		return user.User{}, fmt.Errorf("record terms for user %d: %w", u.ID, err)
	}
	u.TermsVersion = user.TermsVersion
	return u, nil
}

// Resume turns a bearer token into the live user. It is the single check
// used by HTTP and WebSocket: the token must verify, the account must still
// exist, the token must not be revoked, and neither the account nor the
// network may be banned.
func (s *Service) Resume(ctx context.Context, token string, origin Origin) (user.User, error) {
	id, version, err := s.tokens.verify(token)
	if err != nil {
		return user.User{}, err
	}
	// Someone online is answered from memory: reading their row was the
	// last database round trip on every signed-in request. Everyone else,
	// and the socket connecting itself, reads the table.
	u, online := s.presence.OnlineUser(id)
	if !online {
		u, err = s.users.GetByID(ctx, id)
		if errors.Is(err, user.ErrNotFound) {
			return user.User{}, ErrSessionEnded
		}
		if err != nil {
			return user.User{}, err
		}
	}
	if u.TokenVersion != version {
		return user.User{}, s.sessionEndReason(ctx, u)
	}
	if u.BannedAt(time.Now()) {
		return user.User{}, ErrBanned
	}
	if _, err := s.admit(ctx, origin); err != nil {
		return user.User{}, err
	}
	return u, nil
}

// Logout revokes every token the user holds. Without it a token taken from
// a shared computer keeps working for its whole 24 hours after Leave.
func (s *Service) Logout(ctx context.Context, userID uint64) error {
	if err := s.users.RevokeTokens(ctx, userID); err != nil {
		return fmt.Errorf("revoke tokens of user %d: %w", userID, err)
	}
	s.presence.SignOut(userID)
	return nil
}

// sessionEndReason explains a revoked token. A guest whose name was taken
// while they were away must pick a new one; anything else (a ban, a role
// change) just asks them to join again.
func (s *Service) sessionEndReason(ctx context.Context, u user.User) error {
	if u.Kind != user.KindGuest {
		return ErrSessionEnded
	}
	claimed, err := s.users.IsGuestNameClaimedSince(ctx, u.Profile.Name, u.ID)
	if err != nil {
		return fmt.Errorf("check name claim for user %d: %w", u.ID, err)
	}
	if claimed {
		return ErrNameClaimed
	}
	return ErrSessionEnded
}

// EnsureAdmin creates the configured admin member, or promotes the member
// that already owns the email. Used once at startup.
func (s *Service) EnsureAdmin(ctx context.Context, email, password, name string) error {
	u, err := s.users.GetByEmail(ctx, email)
	switch {
	case err == nil:
		if u.Role == user.RoleAdmin {
			return nil
		}
		return s.users.SetRole(ctx, u.ID, user.RoleAdmin)
	case !errors.Is(err, user.ErrNotFound):
		return err
	}
	// The bootstrap name may be reserved for everyone else ("admin").
	profile := user.Profile{Name: name, Gender: user.GenderOther, Age: 18}
	_, err = s.createMember(ctx, profile, email, password, user.RoleAdmin, "", nil)
	return err
}

func (s *Service) createMember(ctx context.Context, p user.Profile, email, password string, role user.Role, country string, ipHash []byte) (user.User, error) {
	hash, err := hashPassword(password)
	if err != nil {
		return user.User{}, err
	}
	return s.users.Create(ctx, user.User{
		Kind:         user.KindMember,
		Role:         role,
		Profile:      p,
		Country:      country,
		Email:        &email,
		PasswordHash: &hash,
		IPHash:       ipHash,
	})
}

// admit rejects banned networks and returns the origin's IP hash.
func (s *Service) admit(ctx context.Context, o Origin) ([]byte, error) {
	h := s.HashIP(o.IP)
	banned, err := s.ipBans.IsIPBanned(ctx, h)
	if err != nil {
		return nil, err
	}
	if banned {
		return nil, ErrBanned
	}
	if s.guards.Anonymizers != nil && s.guards.Anonymizers.IsAnonymous(o.IP) {
		return nil, ErrAnonymous
	}
	return h, nil
}

func (s *Service) session(u user.User) (Session, error) {
	token, err := s.tokens.Issue(u)
	if err != nil {
		return Session{}, err
	}
	return Session{Token: token, User: u}, nil
}

// bucket folds an IP hash into a rate-limiter key.
func bucket(h []byte) uint64 {
	var k uint64
	for _, b := range h[:8] {
		k = k<<8 | uint64(b)
	}
	return k
}
