package api

import (
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/recodive/hansho/hub/internal/brand"
)

// The admin is a single-page app under /admin, off unless HUB_ADMIN is set (admin_api.go serves it and its JSON API). This
// file holds what the API shares: the session cookie and its form token, the sign-in limiter and the password check.

const (
	adminCookie     = brand.Name + "_admin"
	adminSessionTTL = 12 * time.Hour
	// adminMaxForm bounds a form body. It is as large as an API body, enough for a group of a few thousand names (each
	// costs its length plus 6 bytes); a larger form is refused like one from another site.
	adminMaxForm = maxJSONBody
	// adminMaxUpload bounds a form with a file: the largest sound plus room for the other fields and the multipart framing.
	adminMaxUpload = maxSoundBytes + 64<<10

	// After adminFreeTries wrong passwords from one address, sign-in is refused for adminLockBase, doubling with every
	// further failure up to adminLockMax. A record is forgotten adminLockMemory after its last failure.
	adminFreeTries  = 5
	adminLockBase   = 30 * time.Second
	adminLockMax    = 15 * time.Minute
	adminLockMemory = time.Hour
	adminMaxTracked = 10000
)

// adminHandler is a route handler of the admin API and shell. csrf is the signed-in session's token, "" on a public route.
type adminHandler func(w http.ResponseWriter, r *http.Request, csrf string)

// mountAdmin registers the admin UI on mux.
func (s *server) mountAdmin(mux *http.ServeMux) {
	// The session key comes from the master key under its own label and the password, so no other use of the master key
	// shares it and changing the password signs everyone out.
	salt, err := hkdf.Key(sha256.New, s.Cfg.MasterKey, nil, brand.Label("admin/password-salt/v1"), 16)
	if err != nil {
		panic(err)
	}
	s.adminSalt, s.adminPassKey = []byte(salt), adminPasswordKey(s.Cfg.AdminPassword, []byte(salt))
	key, err := hkdf.Key(sha256.New, s.Cfg.MasterKey, s.adminPassKey, brand.Label("admin/session/v1"), 32)
	if err != nil {
		panic(err)
	}
	s.adminKey = key
	ui := s.AdminUI
	if ui == nil {
		ui, _ = fs.Sub(adminDist, "admin_dist")
	}
	for _, rt := range append(s.adminAPIRoutes(), s.adminShellRoutes(ui)...) {
		mux.HandleFunc(rt.pattern, s.adminAPIWrap(rt))
	}
}

// adminSameOrigin accepts a request whose Origin (or, without one, Referer) is this hub's host or the host of
// HUB_PUBLIC_URL. A request with neither header is refused.
func (s *server) adminSameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		o = r.Referer()
	}
	u, err := url.Parse(o)
	if err != nil || u.Host == "" {
		return false
	}
	if u.Host == r.Host {
		return true
	}
	pu, err := url.Parse(s.Cfg.PublicURL)
	return err == nil && u.Host == pu.Host
}

// The session cookie is "<payload>.<mac>": the payload is the expiry (unix seconds) and 16 random bytes, the mac is
// HMAC-SHA256 under the admin key. The form token is another mac of the same payload, so it is bound to this session
// and the page can show it without exposing the cookie.

func (s *server) adminMAC(label, payload string) string {
	m := hmac.New(sha256.New, s.adminKey)
	m.Write([]byte(label + "\x00" + payload))
	return b64url.EncodeToString(m.Sum(nil))
}

func (s *server) adminNewCookie() (*http.Cookie, error) {
	b := make([]byte, 24)
	binary.BigEndian.PutUint64(b, uint64(s.Now().Add(adminSessionTTL).Unix()))
	if _, err := rand.Read(b[8:]); err != nil {
		return nil, err
	}
	payload := b64url.EncodeToString(b)
	return &http.Cookie{
		Name: adminCookie, Value: payload + "." + s.adminMAC("session", payload), Path: "/admin",
		MaxAge: int(adminSessionTTL / time.Second), HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	}, nil
}

// adminSession checks the session cookie and returns the session's form token.
func (s *server) adminSession(r *http.Request) (csrf string, ok bool) {
	c, err := r.Cookie(adminCookie)
	if err != nil {
		return "", false
	}
	payload, mac, found := strings.Cut(c.Value, ".")
	if !found || !hmac.Equal([]byte(mac), []byte(s.adminMAC("session", payload))) {
		return "", false
	}
	b, err := b64url.DecodeString(payload)
	if err != nil || len(b) != 24 || !s.Now().Before(time.Unix(int64(binary.BigEndian.Uint64(b)), 0)) {
		return "", false
	}
	return s.adminMAC("csrf", payload), true
}

// adminLimiter counts sign-in attempts per client address (a correct password clears them), in memory (a restart forgets them). The zero value works.
type adminLimiter struct {
	mu sync.Mutex
	m  map[string]*adminTries
}

type adminTries struct {
	fails       int
	until, last time.Time
}

// wait is how long sign-in is refused for this client, 0 when it may try. It only looks (a cheap early refusal);
// begin is the real gate.
func (l *adminLimiter) wait(client string, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	if t := l.m[client]; t != nil && now.Before(t.until) {
		return t.until.Sub(now)
	}
	return 0
}

// begin is the gate of one sign-in attempt: it returns how long sign-in is refused for this client (0 when it may
// try). When it may, the attempt is counted right here under the lock, before the slow password check, so parallel
// guesses cannot all slip through one lock; a correct password then clears the record (clear).
func (l *adminLimiter) begin(client string, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	if t := l.m[client]; t != nil && now.Before(t.until) {
		return t.until.Sub(now)
	}
	if l.m == nil {
		l.m = map[string]*adminTries{}
	}
	if len(l.m) >= adminMaxTracked {
		for k, t := range l.m {
			if now.Sub(t.last) > adminLockMemory {
				delete(l.m, k)
			}
		}
		if len(l.m) >= adminMaxTracked { // addresses are being sprayed: start over rather than grow without bound
			clear(l.m)
		}
	}
	t := l.m[client]
	if t == nil || now.Sub(t.last) > adminLockMemory {
		t = &adminTries{}
		l.m[client] = t
	}
	t.fails, t.last = t.fails+1, now
	if t.fails >= adminFreeTries {
		t.until = now.Add(min(adminLockBase<<min(t.fails-adminFreeTries, 10), adminLockMax))
	}
	return 0
}

func (l *adminLimiter) clear(client string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.m, client)
}

// adminClient is the address a request is limited by: its peer, an IPv6 one by its /64. A proxy's own address counts
// as the peer, so behind one every admin shares a limit; X-Forwarded-For is not trusted.
func adminClient(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	if ip = ip.Unmap(); ip.Is6() {
		p, _ := ip.Prefix(64)
		return p.String()
	}
	return ip.String()
}

// adminSeconds is d in whole seconds, rounded up.
func adminSeconds(d time.Duration) int { return int((d + time.Second - 1) / time.Second) }

// adminWaitText says how long to wait in words.
func adminWaitText(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%d seconds", adminSeconds(d))
	}
	return fmt.Sprintf("%d minutes", (adminSeconds(d)+59)/60)
}

// adminPBKDF2Iterations is OWASP's figure for PBKDF2-HMAC-SHA256. A variable so tests can use a cheap one.
var adminPBKDF2Iterations = 600_000

func adminPasswordKey(password string, salt []byte) []byte {
	k, err := pbkdf2.Key(sha256.New, password, salt, adminPBKDF2Iterations, 32)
	if err != nil {
		panic(err)
	}
	return k
}

// adminPasswordOK derives a key from the attempt and compares it with the configured password's in constant time. The
// derivation (slow on purpose) also hides the password's length; sign-in is rate limited, so its cost is not a lever.
func (s *server) adminPasswordOK(pw string) bool {
	return subtle.ConstantTimeCompare(adminPasswordKey(pw, s.adminSalt), s.adminPassKey) == 1
}
