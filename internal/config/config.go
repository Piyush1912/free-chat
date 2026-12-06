package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/v3danth/free-chat/internal/avatar"
	"github.com/v3danth/free-chat/internal/database"
	"github.com/v3danth/free-chat/internal/httpx"

	"github.com/joho/godotenv"
)

// defaultCapacity is the soak-test result on the reference machine: Linux
// (an Ubuntu VM on an Apple laptop) with the server held to one core
// (taskset -c 0, GOMAXPROCS=1), SQLite, the shared sender (plain writes)
// and the load generator on the other cores, with GC_PERCENT 200 and a
// 1,400 MB memory limit (a 2 GB box). 16,000 people joined at 100 a second
// and stayed 90 s with 0.2-0.3% failing in two runs (newcomers waited when
// the server was busy, as the app does), memory held at 1.43 GB. Measure
// again on the machine Drift runs on and set CAPACITY_USERS; see
// CapacityUsers and docs/perf.
const defaultCapacity = 16000

type Config struct {
	ServerPort string
	// ServerHost is the address to listen on: empty for every address
	// (development), 127.0.0.1 behind a proxy on the same machine, so the
	// app's plain HTTP port cannot be reached from outside.
	ServerHost string
	// AvatarStyle draws society marks as "poly" (SVG) or "pixel" (PNG).
	AvatarStyle string
	// BehindProxy reads the client's address from X-Forwarded-For, sent by
	// a proxy on this machine or one in TrustedProxies (httpx.NewIPResolver).
	BehindProxy bool
	// TrustedProxies are the networks of proxies elsewhere, such as a load
	// balancer's private network; a proxy on this machine needs none.
	TrustedProxies []netip.Prefix

	// GCPercent and MemoryLimitMB tune Go's garbage collector (GOGC and
	// GOMEMLIMIT, which .env cannot set: Go reads them before it loads).
	// MemoryLimitMB 0 means 70% of the machine's memory.
	GCPercent     int
	MemoryLimitMB int
	// MediaPipeDir holds the browser face detector (`make mediapipe`),
	// served at /vendor/mediapipe/. Without it, photo blur uses the face
	// service at BLUR_URL, if any.
	MediaPipeDir string
	// VoiceFFmpeg is the ffmpeg that re-encodes voice notes to small Opus
	// and measures them (a name on PATH or a path). Empty, or not working,
	// stores voice notes as recorded.
	VoiceFFmpeg string
	// EpollReads reads every socket from one epoll loop on Linux instead of
	// a goroutine each (docs/perf/design-epoll-reads.md).
	EpollReads bool
	// Litestream says Litestream copies the database log to storage
	// (deploy/litestream.yml), so it runs the checkpoints, not Drift.
	Litestream bool
	// Staging marks a test copy of the site: every page says noindex.
	Staging bool
	// KarmaTimeUnit is the time in the room worth one karma point for time
	// online (internal/karma).
	KarmaTimeUnit time.Duration
	// DatabasePath is the SQLite file; it is made, with the schema, if missing.
	DatabasePath string
	// DatabaseConns caps the connection pool. Readers run beside the one
	// writer; more only queue on the write lock.
	DatabaseConns int

	JWTSecret string

	// Optional: when both are set, this member is created or promoted to
	// admin at startup.
	AdminEmail    string
	AdminPassword string
	AdminName     string

	// GeoIPPath is a MaxMind-format country database; empty disables flags.
	GeoIPPath string
	// GeoIPCityPath is a city database (DB-IP "IP to City Lite"), for city
	// rooms; empty gives country rooms only, from GeoIPPath.
	GeoIPCityPath string

	// Retention bounds how long messages and offline guests are kept.
	Retention       time.Duration
	JanitorInterval time.Duration

	MessageHistoryLimit int
	MessageMaxLength    int
	MessageRateLimit    int
	MessageRateWindow   time.Duration
	// MessageBurstLimit caps lines per MessageBurstWindow on top of the
	// rate limit, so 30 a minute cannot all land in the same few seconds
	// and flood the room (cmd/spambot did).
	MessageBurstLimit  int
	MessageBurstWindow time.Duration

	// KnockRateLimit caps how many new private chats one person may start
	// per KnockRateWindow.
	KnockRateLimit  int
	KnockRateWindow time.Duration
	// LetterDelay is how long a letter takes to arrive.
	LetterDelay time.Duration
	// RejoinGrace is how long private chats wait for someone who dropped
	// off (see websocket.Deps).
	RejoinGrace time.Duration
	// SendMode is how sockets are written: one shared sender using "writes"
	// (plain non-blocking writes, the default and the best measured), "auto"
	// (the recommended backend, writes today) or "ring" (io_uring, Linux
	// 5.11+, experimental); or "goroutines", a writer goroutine each.
	SendMode string

	MediaStoragePath   string
	MediaMaxUploadSize int64
	// BlurURL is the face-glitch-mob privacy sidecar, e.g.
	// http://127.0.0.1:8091. Empty turns face blur off. Loopback only:
	// unblurred photos must never cross the network to reach it.
	BlurURL string

	ReportAutoHideThreshold int

	// GIFProvider is "giphy" or "tenor"; with GIFAPIKey it turns on GIF
	// search in the picker. Empty leaves only uploads and recents.
	GIFProvider string
	GIFAPIKey   string

	// BlockAnonymizers refuses VPN, proxy, Tor and hosting IPs at sign-up,
	// sign-in and on every request (internal/anonymizer). The public lists
	// live in AnonymizerDir and are refreshed daily.
	BlockAnonymizers bool
	AnonymizerDir    string

	// ExtraEmailDomains adds domains to the mainstream email providers new
	// members may use (internal/auth/email.go), for a test server.
	ExtraEmailDomains []string
	// CalmSignups is how many sign-ups in 10 minutes pass before the proof
	// of work gets harder (internal/auth/surge.go).
	CalmSignups int
	// StaffTwoStep makes staff turn on authenticator codes before any
	// staff tool works (internal/twostep). Off only for a test server.
	StaffTwoStep bool

	// PowDifficulty is the sign-up proof of work in bits; each extra bit
	// doubles the work. 18 takes a phone about half a second.
	PowDifficulty int

	// PublicURL is the site's address (https://example.com), used for
	// canonical links and the sitemap. Empty uses the request's host.
	PublicURL string
	// BundleWeb serves the client's modules as one minified app.js built
	// at startup (internal/static). Off, each module is served as written.
	BundleWeb bool

	// The operator's details for the terms and privacy pages: who runs
	// Drift, an address for legal and privacy requests, and whose law
	// governs the terms. Empty shows "[to be added]" on the pages.
	SiteOperator     string
	SiteContact      string
	SiteJurisdiction string

	// CapacityUsers is the most people this server was measured to hold
	// for 5 minutes with under 1% of requests failing (go run
	// ./cmd/loadtest -soak). The capacity monitor warns at 80% of it and
	// raises an error at 100%; 0 turns those alerts off.
	CapacityUsers int
	// MetricsAddr, when set, serves Prometheus metrics there. Loopback
	// only, like the profiler: a scraper runs on the same machine.
	MetricsAddr string

	// PprofAddr, when set, serves Go's profiler there, for finding what a
	// slow server spends its time on. Loopback only: profiles show code
	// paths and memory, which must not reach the internet.
	PprofAddr string
}

// Load reads the environment once. Every missing or malformed variable is
// reported together, so the process either starts with a fully known
// configuration or not at all.
func Load() (Config, error) {
	if err := godotenv.Load(); err != nil {
		slog.Info(".env not found, using the process environment")
	}

	e := &env{}
	cfg := Config{
		ServerPort:     e.required("SERVER_PORT"),
		ServerHost:     get(e, "SERVER_HOST", "", text),
		AvatarStyle:    get(e, "AVATAR_STYLE", avatar.StylePoly, avatar.ParseStyle),
		BehindProxy:    get(e, "BEHIND_PROXY", false, strconv.ParseBool),
		TrustedProxies: get(e, "TRUSTED_PROXIES", []netip.Prefix(nil), httpx.ParsePrefixes),

		DatabasePath:  get(e, "DATABASE_PATH", "./data/drift.db", text),
		MediaPipeDir:  get(e, "MEDIAPIPE_DIR", "./data/mediapipe", text),
		VoiceFFmpeg:   get(e, "VOICE_FFMPEG", "ffmpeg", text),
		EpollReads:    get(e, "EPOLL_READS", false, strconv.ParseBool),
		Litestream:    get(e, "LITESTREAM", false, strconv.ParseBool),
		Staging:       get(e, "STAGING", false, strconv.ParseBool),
		KarmaTimeUnit: get(e, "KARMA_TIME_UNIT", 10*time.Minute, seconds),
		GCPercent:     get(e, "GC_PERCENT", 200, strconv.Atoi),
		MemoryLimitMB: get(e, "MEMORY_LIMIT_MB", 0, strconv.Atoi),
		DatabaseConns: get(e, "DATABASE_CONNS", database.DefaultMaxConns, strconv.Atoi),

		JWTSecret: e.required("JWT_SECRET"),

		AdminEmail:    os.Getenv("ADMIN_EMAIL"),
		AdminPassword: os.Getenv("ADMIN_PASSWORD"),
		AdminName:     get(e, "ADMIN_NAME", "admin", text),

		GeoIPPath:     os.Getenv("GEOIP_DB_PATH"),
		GeoIPCityPath: os.Getenv("GEOIP_CITY_PATH"),

		Retention:       get(e, "DATA_RETENTION", 7*24*time.Hour, seconds),
		JanitorInterval: get(e, "JANITOR_INTERVAL", 10*time.Minute, seconds),

		MessageHistoryLimit: get(e, "MESSAGE_HISTORY_LIMIT", 20, strconv.Atoi),
		MessageMaxLength:    get(e, "MESSAGE_MAX_LENGTH", 1000, strconv.Atoi),
		MessageRateLimit:    get(e, "MESSAGE_RATE_LIMIT", 30, strconv.Atoi),
		MessageRateWindow:   get(e, "MESSAGE_RATE_WINDOW", 60*time.Second, seconds),
		MessageBurstLimit:   get(e, "MESSAGE_BURST_LIMIT", 5, strconv.Atoi),
		MessageBurstWindow:  get(e, "MESSAGE_BURST_WINDOW", 5*time.Second, seconds),

		KnockRateLimit:  get(e, "KNOCK_RATE_LIMIT", 6, strconv.Atoi),
		KnockRateWindow: get(e, "KNOCK_RATE_WINDOW", 10*time.Minute, seconds),
		LetterDelay:     get(e, "LETTER_DELAY", 6*time.Hour, seconds),
		RejoinGrace:     get(e, "REJOIN_GRACE", 45*time.Second, seconds),
		SendMode:        get(e, "SEND_MODE", "writes", text),

		MediaStoragePath:   get(e, "MEDIA_STORAGE_PATH", "./uploads", text),
		MediaMaxUploadSize: get(e, "MEDIA_MAX_UPLOAD_SIZE", int64(10<<20), int64s),
		BlurURL:            os.Getenv("BLUR_URL"),

		ReportAutoHideThreshold: get(e, "REPORT_AUTOHIDE_THRESHOLD", 3, strconv.Atoi),

		BlockAnonymizers:  get(e, "BLOCK_ANONYMIZERS", true, strconv.ParseBool),
		AnonymizerDir:     get(e, "ANONYMIZER_DIR", "./data/anonymizer", text),
		ExtraEmailDomains: get(e, "EXTRA_EMAIL_DOMAINS", []string(nil), commaList),
		CalmSignups:       get(e, "CALM_SIGNUPS", 50, strconv.Atoi),
		StaffTwoStep:      get(e, "STAFF_TWO_STEP", true, strconv.ParseBool),
		PowDifficulty:     get(e, "POW_DIFFICULTY", 18, strconv.Atoi),
		PublicURL:         strings.TrimRight(os.Getenv("PUBLIC_URL"), "/"),
		SiteOperator:      os.Getenv("SITE_OPERATOR"),
		SiteContact:       os.Getenv("SITE_CONTACT"),
		SiteJurisdiction:  os.Getenv("SITE_JURISDICTION"),

		GIFProvider:   os.Getenv("GIF_PROVIDER"),
		GIFAPIKey:     os.Getenv("GIF_API_KEY"),
		PprofAddr:     os.Getenv("PPROF_ADDR"),
		MetricsAddr:   os.Getenv("METRICS_ADDR"),
		CapacityUsers: get(e, "CAPACITY_USERS", defaultCapacity, strconv.Atoi),
	}
	// A public address means a live site, where first-load size matters;
	// local development sets none and wants modules as written.
	cfg.BundleWeb = get(e, "BUNDLE_WEB", cfg.PublicURL != "", strconv.ParseBool)

	// Bounds that the schema or the product depend on.
	e.check(cfg.JWTSecret == "" || len(cfg.JWTSecret) >= 32, "JWT_SECRET must be at least 32 characters")
	e.check(cfg.MessageMaxLength >= 1 && cfg.MessageMaxLength <= 1000, "MESSAGE_MAX_LENGTH must be 1-1000 (messages.body is VARCHAR(1000))")
	e.check(cfg.MessageHistoryLimit >= 0 && cfg.MessageHistoryLimit <= 50, "MESSAGE_HISTORY_LIMIT must be 0-50")
	e.check(cfg.MessageRateLimit > 0 && cfg.MessageRateWindow > 0, "MESSAGE_RATE_LIMIT and MESSAGE_RATE_WINDOW must be positive")
	e.check(cfg.MessageBurstLimit > 0 && cfg.MessageBurstWindow > 0, "MESSAGE_BURST_LIMIT and MESSAGE_BURST_WINDOW must be positive")
	e.check(cfg.KnockRateLimit > 0 && cfg.KnockRateWindow > 0, "KNOCK_RATE_LIMIT and KNOCK_RATE_WINDOW must be positive")
	e.check(cfg.LetterDelay >= time.Minute && cfg.LetterDelay < cfg.Retention, "LETTER_DELAY must be at least 60 seconds and shorter than DATA_RETENTION")
	e.check(cfg.GCPercent >= 50 && cfg.GCPercent <= 1000, "GC_PERCENT must be 50-1000")
	e.check(cfg.MemoryLimitMB >= 0, "MEMORY_LIMIT_MB must be 0 (automatic) or more")
	e.check(slices.Contains([]string{"goroutines", "auto", "ring", "writes"}, cfg.SendMode), "SEND_MODE must be goroutines, auto, ring or writes")
	e.check(cfg.RejoinGrace >= time.Second && cfg.RejoinGrace <= 10*time.Minute, "REJOIN_GRACE must be 1-600 seconds")
	e.check(cfg.Retention >= time.Hour, "DATA_RETENTION must be at least 3600 seconds")
	e.check(cfg.JanitorInterval > 0, "JANITOR_INTERVAL must be positive")
	e.check(cfg.ReportAutoHideThreshold > 0, "REPORT_AUTOHIDE_THRESHOLD must be positive")
	e.check(cfg.PowDifficulty >= 0 && cfg.PowDifficulty <= 24, "POW_DIFFICULTY must be 0-24 (0 turns it off)")
	e.check(cfg.PublicURL == "" || strings.HasPrefix(cfg.PublicURL, "https://") || strings.HasPrefix(cfg.PublicURL, "http://"), "PUBLIC_URL must start with https:// or http://")
	e.check(cfg.GIFProvider == "" || cfg.GIFProvider == "giphy" || cfg.GIFProvider == "tenor", "GIF_PROVIDER must be giphy, tenor or empty")
	e.check((cfg.AdminEmail == "") == (cfg.AdminPassword == ""), "set both ADMIN_EMAIL and ADMIN_PASSWORD, or neither")
	e.check(cfg.ServerHost == "" || cfg.ServerHost == "localhost" || net.ParseIP(cfg.ServerHost) != nil, "SERVER_HOST must be an IP address such as 127.0.0.1, or empty for every address")
	e.check(cfg.PprofAddr == "" || isLoopback(cfg.PprofAddr), "PPROF_ADDR must be a loopback address such as localhost:6060")
	e.check(cfg.MetricsAddr == "" || isLoopback(cfg.MetricsAddr), "METRICS_ADDR must be a loopback address such as localhost:9100")
	e.check(cfg.CapacityUsers >= 0, "CAPACITY_USERS must be 0 or more")
	e.check(cfg.BlurURL == "" || isLoopbackURL(cfg.BlurURL), "BLUR_URL must be an http URL on a loopback address such as http://127.0.0.1:8091")

	return cfg, errors.Join(e.errs...)
}

func isLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isLoopbackURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "http" && u.Path == "" && isLoopback(u.Host)
}

type env struct{ errs []error }

func (e *env) required(key string) string {
	v := os.Getenv(key)
	if v == "" {
		e.errs = append(e.errs, fmt.Errorf("missing required env variable %s", key))
	}
	return v
}

func (e *env) check(ok bool, msg string) {
	if !ok {
		e.errs = append(e.errs, errors.New(msg))
	}
}

func get[T any](e *env, key string, def T, parse func(string) (T, error)) T {
	raw := os.Getenv(key)
	if raw == "" {
		return def
	}
	v, err := parse(raw)
	if err != nil {
		e.errs = append(e.errs, fmt.Errorf("invalid %s=%q: %w", key, raw, err))
	}
	return v
}

func text(s string) (string, error) { return s, nil }

func commaList(s string) ([]string, error) { return strings.Split(s, ","), nil }

func int64s(s string) (int64, error) { return strconv.ParseInt(s, 10, 64) }

// seconds keeps the existing env format: durations are whole seconds.
func seconds(s string) (time.Duration, error) {
	n, err := strconv.Atoi(s)
	return time.Duration(n) * time.Second, err
}
