package api

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/recodive/hansho/hub/internal/config"
	"github.com/recodive/hansho/hub/internal/webhook"
)

const adminPW = "correct horse battery"

// apiBrowser is a stand-in for the admin app in a browser: one cookie, a client address and the CSRF token.
type apiBrowser struct {
	e      *env
	addr   string
	cookie *http.Cookie
	csrf   string
}

func (e *env) apiBrowser() *apiBrowser { return &apiBrowser{e: e, addr: "192.0.2.10:5000"} }

// newAPIEnv is an admin env serving the app from ui.
func newAPIEnv(t *testing.T, ui fs.FS) *env {
	t.Helper()
	e := newEnvCfg(t, func(c *config.Config) { c.Admin, c.AdminPassword = true, adminPW })
	e.h = New(Deps{Cfg: e.cfg, Store: e.st, Key: e.hubKey, Relay: e.relay, Now: e.clk.Now, AdminUI: ui,
		Webhooks: webhook.New(e.st, e.cfg.WebhookURL, e.cfg.WebhookSecret, nil, e.clk.Now)})
	return e
}

// do sends a request. A body that is not a string or bytes is sent as JSON. A write carries the same-origin Origin and the
// CSRF token unless hdr overrides them (an empty value removes the header).
func (b *apiBrowser) do(method, path string, body any, hdr map[string]string) *httptest.ResponseRecorder {
	b.e.t.Helper()
	var rd io.Reader
	switch v := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(v)
	case []byte:
		rd = bytes.NewReader(v)
	case io.Reader:
		rd = v
	default:
		j, _ := json.Marshal(v)
		rd = bytes.NewReader(j)
	}
	req := httptest.NewRequest(method, path, rd)
	req.RemoteAddr = b.addr
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if method != "GET" && method != "HEAD" {
		req.Header.Set("Origin", "https://hub.example.com")
		if b.csrf != "" {
			req.Header.Set("X-CSRF-Token", b.csrf)
		}
	}
	for k, v := range hdr {
		if v == "" {
			req.Header.Del(k)
		} else {
			req.Header.Set(k, v)
		}
	}
	if b.cookie != nil {
		req.AddCookie(b.cookie)
	}
	w := httptest.NewRecorder()
	b.e.h.ServeHTTP(w, req)
	return w
}

func (b *apiBrowser) signIn() *apiBrowser {
	b.e.t.Helper()
	w := b.do("POST", "/admin/api/login", map[string]string{"password": adminPW}, nil)
	if w.Code != 200 {
		b.e.t.Fatalf("sign-in: %d %s", w.Code, w.Body)
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == adminCookie {
			b.cookie = c
		}
	}
	var s struct {
		CSRF string `json:"csrf"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil || b.cookie == nil || s.CSRF == "" {
		b.e.t.Fatalf("sign-in gave no session: %v %s", err, w.Body)
	}
	b.csrf = s.CSRF
	return b
}

// adminGolden compares a JSON response with testdata/admin/<name>.json, after setting the masked keys (values that change
// from run to run, such as a CSRF token). HANSHO_GEN_ADMIN_GOLDEN=1 rewrites the file.
func adminGolden(t *testing.T, name string, body []byte, mask map[string]any) {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("%s: %v: %s", name, err, body)
	}
	for k, v := range mask {
		m[k] = v
	}
	got, _ := json.MarshalIndent(m, "", "  ")
	got = append(got, '\n')
	p := filepath.Join("testdata", "admin", name+".json")
	if os.Getenv("HANSHO_GEN_ADMIN_GOLDEN") == "1" {
		if err := os.WriteFile(p, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(p)
	if err != nil || !bytes.Equal(got, want) {
		t.Errorf("%s differs from %s (HANSHO_GEN_ADMIN_GOLDEN=1 rewrites it):\n%s", name, p, got)
	}
}

func checkAPIHeaders(t *testing.T, w *httptest.ResponseRecorder, what string) {
	t.Helper()
	checkAdminHeaders(t, w, what)
	h := w.Header()
	if csp := h.Get("Content-Security-Policy"); !strings.Contains(csp, "connect-src 'self'") || !strings.Contains(csp, "form-action 'self'") ||
		strings.Contains(csp, "unsafe") || h.Get("Referrer-Policy") != "same-origin" {
		t.Errorf("%s: headers: %v", what, h)
	}
}

func apiErr(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var b struct {
		Error string `json:"error"`
	}
	json.Unmarshal(w.Body.Bytes(), &b)
	if w.Code != status || b.Error != code {
		t.Errorf("want %d %s, got %d %s", status, code, w.Code, w.Body)
	}
	checkAPIHeaders(t, w, code)
}

var testUI = fstest.MapFS{
	"index.html.br": {Data: []byte("index-br")}, "index.html.gz": {Data: gz("<html>index</html>")},
	"_nuxt/a.js.br": {Data: []byte("js-br")}, "_nuxt/a.js.gz": {Data: gz("console.log(1)")}, ".gitkeep": {}, "_nuxt/.x": {},
}

func gz(s string) []byte {
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	zw.Write([]byte(s))
	zw.Close()
	return b.Bytes()
}

func TestAdminAPIOffByDefault(t *testing.T) {
	e := newEnv(t)
	for _, p := range []string{"/admin", "/admin/", "/admin/login", "/admin/keys", "/admin/_nuxt/x.js", "/admin/api", "/admin/api/session"} {
		if w := e.do("GET", p, nil, nil); w.Code != 404 {
			t.Errorf("GET %s with HUB_ADMIN off: %d", p, w.Code)
		}
	}
	if w := e.do("POST", "/admin/api/login", `{"password":"x"}`, map[string]string{"Content-Type": "application/json"}); w.Code != 404 {
		t.Errorf("login with HUB_ADMIN off: %d", w.Code)
	}
}

func TestAdminAPISignInAndOut(t *testing.T) {
	logs := captureLog(t)
	e := newAPIEnv(t, testUI)
	b := e.apiBrowser()

	for _, pw := range []string{"", "wrong", adminPW + " ", strings.ToUpper(adminPW)} {
		w := b.do("POST", "/admin/api/login", map[string]string{"password": pw}, nil)
		apiErr(t, w, 401, "wrong_password")
		if len(w.Result().Cookies()) != 0 {
			t.Errorf("wrong password %q set a cookie", pw)
		}
		if w.Code == 401 && !strings.Contains(w.Body.String(), "That password is not right.") {
			t.Errorf("message: %s", w.Body)
		}
	}
	// A foreign origin is refused before anything else, and sets no cookie.
	for _, o := range []string{"", "null", "https://evil.example", "https://hub.example.com:8443"} {
		w := b.do("POST", "/admin/api/login", map[string]string{"password": adminPW}, map[string]string{"Origin": o})
		apiErr(t, w, 403, "bad_origin")
		if len(w.Result().Cookies()) != 0 {
			t.Errorf("origin %q set a cookie", o)
		}
	}
	if w := b.do("POST", "/admin/api/login", map[string]string{"password": adminPW}, map[string]string{"Origin": "", "Referer": "https://hub.example.com/admin/login"}); w.Code != 200 {
		t.Errorf("same-origin Referer: %d", w.Code)
	}

	b.signIn()
	c := b.cookie
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/admin" || c.MaxAge != 43200 || !strings.Contains(c.Value, ".") {
		t.Errorf("cookie: %+v", c)
	}
	w := b.do("GET", "/admin/api/session", nil, nil)
	if w.Code != 200 {
		t.Fatalf("session: %d %s", w.Code, w.Body)
	}
	checkAPIHeaders(t, w, "session")
	adminGolden(t, "session-ok", w.Body.Bytes(), map[string]any{"csrf": "csrf-token"})

	lw := b.do("POST", "/admin/api/login", map[string]string{"password": adminPW}, nil)
	adminGolden(t, "session-login-ok", lw.Body.Bytes(), map[string]any{"csrf": "csrf-token"})

	out := b.do("POST", "/admin/api/logout", nil, nil)
	if out.Code != 204 {
		t.Fatalf("logout: %d %s", out.Code, out.Body)
	}
	checkAPIHeaders(t, out, "logout")
	if cs := out.Result().Cookies(); len(cs) != 1 || cs[0].Name != adminCookie || cs[0].MaxAge != -1 {
		t.Errorf("logout cookie: %v", cs)
	}
	for _, want := range []string{"admin: sign-in failed", "admin: signed in", "admin: signed out"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("log lacks %q: %s", want, logs)
		}
	}
	for _, secret := range []string{adminPW, c.Value, b.csrf} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("log holds a secret: %s", logs)
		}
	}
}

func TestAdminAPISessionChecks(t *testing.T) {
	e := newAPIEnv(t, testUI)
	b := e.apiBrowser().signIn()
	good := b.cookie
	try := func(v string) int {
		b.cookie = &http.Cookie{Name: adminCookie, Value: v}
		return b.do("GET", "/admin/api/session", nil, nil).Code
	}
	if try(good.Value) != 200 {
		t.Fatal("good cookie refused")
	}
	payload, mac, _ := strings.Cut(good.Value, ".")
	flipped := mac[:len(mac)-1] + map[bool]string{true: "B", false: "A"}[mac[len(mac)-1] == 'A']
	for name, v := range map[string]string{"flipped": payload + "." + flipped, "no mac": payload, "empty": "", "garbage": "x.y", "other payload": "AAAA." + mac} {
		if try(v) != 401 {
			t.Errorf("%s accepted", name)
		}
	}
	e.clk.Advance(adminSessionTTL - time.Second)
	if try(good.Value) != 200 {
		t.Error("valid until expiry minus 1 s")
	}
	e.clk.Advance(2 * time.Second)
	if try(good.Value) != 401 {
		t.Error("valid after expiry")
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, httptest.NewRequest("GET", "/admin/api/session", nil))
	apiErr(t, w, 401, "signed_out")
	adminGolden(t, "session-signed-out", w.Body.Bytes(), nil)

	// A password change signs everybody out: the key derives from the password.
	e2 := newEnvCfg(t, func(c *config.Config) { c.Admin, c.AdminPassword = true, adminPW+"!" })
	b2 := e2.apiBrowser()
	b2.cookie = good
	if b2.do("GET", "/admin/api/session", nil, nil).Code != 401 {
		t.Error("cookie survived a password change")
	}
}

// Parallel wrong passwords cannot slip past the lock: the try is counted before the slow check.
func TestAdminAPILoginParallelLockout(t *testing.T) {
	e := newAPIEnv(t, testUI)
	b := e.apiBrowser()
	const n = 60
	codes := make(chan int, n)
	for i := 0; i < n; i++ {
		go func() { codes <- b.do("POST", "/admin/api/login", map[string]string{"password": "wrong"}, nil).Code }()
	}
	got := map[int]int{}
	for i := 0; i < n; i++ {
		got[<-codes]++
	}
	if got[401] > adminFreeTries || got[401]+got[429] != n {
		t.Errorf("want at most %d x 401 and the rest 429, got %v", adminFreeTries, got)
	}
}

func TestAdminAPILoginLockout(t *testing.T) {
	e := newAPIEnv(t, testUI)
	b := e.apiBrowser()
	try := func(b *apiBrowser, body any, hdr map[string]string) *httptest.ResponseRecorder {
		return b.do("POST", "/admin/api/login", body, hdr)
	}
	wrong := map[string]string{"password": "wrong"}
	// Free tries: {} and a non-string password count, 400/403/413/415 do not.
	try(b, "{", nil)
	try(b, wrong, map[string]string{"Origin": "https://evil.example"})
	try(b, "{}", map[string]string{"Content-Type": "text/plain"})
	try(b, strings.Repeat("x", adminMaxLogin+1), nil)
	try(b, "{}", nil)
	try(b, map[string]any{"password": 1}, nil)
	for i := 2; i < adminFreeTries; i++ {
		apiErr(t, try(b, wrong, nil), 401, "wrong_password")
	}
	w := try(b, map[string]string{"password": adminPW}, nil)
	apiErr(t, w, 429, "locked")
	if w.Header().Get("Retry-After") != "30" || len(w.Result().Cookies()) != 0 || !strings.Contains(w.Body.String(), "Try again in 30 seconds.") {
		t.Errorf("locked: %v %s", w.Header(), w.Body)
	}
	adminGolden(t, "session-login-locked", w.Body.Bytes(), nil)
	// Locked: a malformed body, a wrong type and an oversized one all get 429, and the body is not read.
	for name, req := range map[string]struct {
		body any
		hdr  map[string]string
	}{"malformed": {"{", nil}, "type": {"{}", map[string]string{"Content-Type": "text/plain"}}, "huge": {strings.Repeat("x", adminMaxLogin+1), nil}} {
		if w := try(b, req.body, req.hdr); w.Code != 429 {
			t.Errorf("locked with %s body: %d", name, w.Code)
		}
	}
	if w := try(b, failingReader{t}, nil); w.Code != 429 {
		t.Errorf("locked with a failing reader: %d", w.Code)
	}
	// Other addresses (X-Forwarded-For ignored) are unaffected; the same IPv6 /64 is shared.
	o := e.apiBrowser()
	o.addr = "192.0.2.11:5000"
	if w := try(o, map[string]string{"password": adminPW}, map[string]string{"X-Forwarded-For": "192.0.2.10"}); w.Code != 200 {
		t.Errorf("other address: %d", w.Code)
	}
	e.clk.Advance(31 * time.Second)
	apiErr(t, try(b, wrong, nil), 401, "wrong_password")
	if w := try(b, map[string]string{"password": adminPW}, nil); w.Code != 429 || w.Header().Get("Retry-After") != "60" {
		t.Errorf("doubled lock: %d %v", w.Code, w.Header())
	}
	e.clk.Advance(61 * time.Second)
	if w := try(b, map[string]string{"password": adminPW}, nil); w.Code != 200 {
		t.Errorf("after the lock: %d", w.Code)
	}
	v6 := e.apiBrowser()
	v6.addr = "[2001:db8::1]:5000"
	for i := 0; i < adminFreeTries; i++ {
		try(v6, wrong, nil)
	}
	v6.addr = "[2001:db8::ffff]:5000"
	if w := try(v6, map[string]string{"password": adminPW}, nil); w.Code != 429 {
		t.Errorf("same /64: %d", w.Code)
	}
	adminGolden(t, "session-login-wrong-password", try(e.apiBrowser(), wrong, nil).Body.Bytes(), nil)
}

// failingReader fails the test when it is read.
type failingReader struct{ t *testing.T }

func (f failingReader) Read([]byte) (int, error) {
	f.t.Error("the body was read")
	return 0, io.ErrUnexpectedEOF
}

// routePath makes a request path from a route pattern.
func routePath(p string) (method, path string) {
	method, path, ok := strings.Cut(p, " ")
	if !ok {
		method, path = "GET", p
	}
	return method, regexp.MustCompile("{[^}]*}").ReplaceAllString(strings.TrimSuffix(path, "{$}"), "x")
}

func TestAdminAPIRoutesNeedSignIn(t *testing.T) {
	e := newAPIEnv(t, testUI)
	s := &server{}
	b := e.apiBrowser()
	for _, rt := range s.adminAPIRoutes() {
		method, p := routePath(rt.pattern)
		if rt.kind == adminLogin {
			continue
		}
		if rt.kind == adminAny {
			method = "POST"
		}
		apiErr(t, b.do(method, p, nil, nil), 401, "signed_out")
	}
	b.signIn()
	for _, p := range []string{"/admin/api/x", "/admin/api", "/admin/api/"} {
		apiErr(t, b.do("GET", p, nil, nil), 404, "not_found")
	}
	apiErr(t, b.do("DELETE", "/admin/api/session", nil, nil), 404, "not_found") // wrong method: the catch-all, never 405
	apiErr(t, b.do("GET", "/admin/api/login", nil, nil), 404, "not_found")
	// The public set is the shell and sign-in.
	for _, rt := range s.adminShellRoutes(testUI) {
		if rt.kind != adminShell {
			t.Errorf("%s is not public", rt.pattern)
		}
	}
	for _, rt := range s.adminAPIRoutes() {
		if rt.kind == adminShell || rt.kind == adminLogin && rt.pattern != "POST /admin/api/login" {
			t.Errorf("public route %s", rt.pattern)
		}
	}
}

func TestAdminAPIWritesNeedCSRF(t *testing.T) {
	e := newAPIEnv(t, testUI)
	b := e.apiBrowser().signIn()
	other := newAPIEnv(t, testUI).apiBrowser().signIn()
	s := &server{}
	rts := append(s.adminAPIRoutes(), adminAPIRoute{"POST /admin/api/nope", adminWrite, nil})
	for _, rt := range rts {
		method, p := routePath(rt.pattern)
		if rt.kind == adminAny {
			method = "POST"
		}
		if rt.kind != adminWrite && rt.kind != adminUpload && rt.kind != adminAny {
			continue
		}
		for name, hdr := range map[string]map[string]string{
			"no token": {"X-CSRF-Token": ""}, "wrong token": {"X-CSRF-Token": "nope"}, "other session": {"X-CSRF-Token": other.csrf},
		} {
			if w := b.do(method, p, nil, hdr); w.Code != 403 || !strings.Contains(w.Body.String(), "bad_csrf") {
				t.Errorf("%s %s with %s: %d %s", method, p, name, w.Code, w.Body)
			}
		}
		for name, hdr := range map[string]map[string]string{
			"foreign origin": {"Origin": "https://evil.example"}, "no origin": {"Origin": ""}, "foreign referer": {"Origin": "", "Referer": "https://evil.example/"},
		} {
			if w := b.do(method, p, nil, hdr); w.Code != 403 || !strings.Contains(w.Body.String(), "bad_origin") {
				t.Errorf("%s %s with %s: %d %s", method, p, name, w.Code, w.Body)
			}
		}
	}
	// The order is session, origin, token, body: none of these reads the body.
	big := failingReader{t}
	var nocookie apiBrowser = *b
	nocookie.cookie = nil
	apiErr(t, nocookie.do("PUT", "/admin/api/sounds/x", big, nil), 401, "signed_out")
	apiErr(t, b.do("PUT", "/admin/api/sounds/x", big, map[string]string{"Origin": "https://evil.example"}), 403, "bad_origin")
	apiErr(t, b.do("PUT", "/admin/api/sounds/x", big, map[string]string{"X-CSRF-Token": "no"}), 403, "bad_csrf")
	apiErr(t, b.do("PUT", "/admin/api/sounds/x", "{}", nil), 415, "unsupported_media_type") // a real route now: it wants multipart
}

func TestAdminAPIShell(t *testing.T) {
	e := newAPIEnv(t, testUI)
	b := e.apiBrowser() // the shell is public
	get := func(p, ae string) *httptest.ResponseRecorder {
		return b.do("GET", p, nil, map[string]string{"Accept-Encoding": ae})
	}
	for _, c := range []struct{ ae, body, enc string }{
		{"br, gzip", "index-br", "br"}, {"gzip", string(gz("<html>index</html>")), "gzip"}, {"identity", "<html>index</html>", ""},
		{"br;q=0, gzip;q=0", "<html>index</html>", ""}, {"", "<html>index</html>", ""},
	} {
		w := get("/admin/", c.ae)
		if w.Code != 200 || w.Body.String() != c.body || w.Header().Get("Content-Encoding") != c.enc || w.Header().Get("Vary") != "Accept-Encoding" ||
			!strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
			t.Errorf("Accept-Encoding %q: %d %v %q", c.ae, w.Code, w.Header(), w.Body)
		}
		checkAPIHeaders(t, w, "shell")
	}
	if w := get("/admin/_nuxt/a.js", "gzip"); w.Code != 200 || w.Header().Get("Content-Type") != "text/javascript; charset=utf-8" || w.Header().Get("Content-Encoding") != "gzip" {
		t.Errorf("asset: %d %v", w.Code, w.Header())
	}
	if w := get("/admin/channels/alerts", "br"); w.Code != 200 || w.Body.String() != "index-br" {
		t.Errorf("deep link: %d %s", w.Code, w.Body)
	}
	for _, p := range []string{"/admin/.gitkeep", "/admin/_nuxt/.x", "/admin/_nuxt/missing.js", "/admin/foo.css", "/admin/_nuxt/other"} {
		w := get(p, "br")
		if w.Code != 404 || strings.Contains(w.Body.String(), "index") {
			t.Errorf("GET %s: %d %s", p, w.Code, w.Body)
		}
		checkAPIHeaders(t, w, p)
	}
	if w := get("/admin", "br"); w.Code != 303 || w.Header().Get("Location") != "/admin/" {
		t.Errorf("/admin: %d %v", w.Code, w.Header())
	}
	apiErr(t, b.do("POST", "/admin/foo", nil, nil), 405, "method_not_allowed")
	apiErr(t, b.do("POST", "/admin", nil, nil), 405, "method_not_allowed")

	nb := newAPIEnv(t, fstest.MapFS{".gitkeep": {}}).apiBrowser()
	w := nb.do("GET", "/admin/", nil, nil)
	if w.Code != 503 || !strings.Contains(w.Body.String(), "not built") || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") {
		t.Errorf("no UI: %d %s", w.Code, w.Body)
	}
	checkAPIHeaders(t, w, "no UI")
	// The embedded directory holds only .gitkeep in a checkout, so the default build answers the same.
	if w := newAPIEnv(t, nil).apiBrowser().do("GET", "/admin/", nil, nil); w.Code != 200 && w.Code != 503 {
		t.Errorf("embedded UI: %d", w.Code)
	}
}

// The SPA is the only admin: no HTML page of the old one is left, and the shell answers at the old sign-in path.
func TestAdminAPIFontAndNoHTMLAdmin(t *testing.T) {
	e := newAPIEnv(t, testUI)
	if w := e.do("GET", "/admin/login", nil, nil); w.Code != 200 || strings.Contains(w.Body.String(), "<form") {
		t.Errorf("shell at /admin/login: %d", w.Code)
	}
	if w := e.do("POST", "/admin/login", nil, map[string]string{"Origin": "https://hub.example.com"}); w.Code != 405 {
		t.Errorf("the old sign-in form post: %d, want 405", w.Code)
	}
	apiErr(t, e.do("GET", "/admin/api/session", nil, nil), 401, "signed_out")
	if w := e.do("GET", "/_hub/body-700.woff2", nil, nil); w.Code != 200 || w.Header().Get("Content-Type") != "font/woff2" || w.Body.Len() != 17524 {
		t.Errorf("700 font: %d %d", w.Code, w.Body.Len())
	}
}

func channelBody(name, max string, aud any) map[string]any {
	m := map[string]any{"name": name, "default_level": "active", "max_level": max}
	if aud != nil {
		m["audience"] = aud
	}
	return m
}

func checkAdminHeaders(t *testing.T, w *httptest.ResponseRecorder, what string) {
	t.Helper()
	h := w.Header()
	if h.Get("Cache-Control") != "no-store" || h.Get("X-Frame-Options") != "DENY" || h.Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(h.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Errorf("%s: missing security headers: %v", what, h)
	}
}

// captureLog sends the hub's log to a buffer for the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil))) })
	return &buf
}

var (
	inlineScript = regexp.MustCompile(`(?s)<script\b([^>]*)>`)
	attrRef      = regexp.MustCompile(`\b(?:src|href)="([^"]*)"`)
	scriptSrc    = regexp.MustCompile(`\bsrc="([^"]*)"`)
	bootSrc      = regexp.MustCompile(`/boot\.[^/]*\.js$`)
	cssURL       = regexp.MustCompile(`url\(\s*["']?([^)"']*)`)
)

// TestAdminBuiltUI checks the real build in admin_dist (the CI "admin" job builds it first).
func TestAdminBuiltUI(t *testing.T) {
	dist := os.DirFS("admin_dist")
	if _, err := fs.Stat(dist, "index.html.gz"); err != nil {
		t.Skip("admin_dist has no build")
	}
	un := func(name string) string {
		b, err := fs.ReadFile(dist, name+".gz")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		zr, _ := gzip.NewReader(bytes.NewReader(b))
		out, _ := io.ReadAll(zr)
		return string(out)
	}
	html := un("index.html")
	exists := func(ref string) bool {
		if strings.HasPrefix(ref, "/_hub/") || ref == "/favicon.ico" {
			return true
		}
		name := strings.TrimPrefix(ref, "/admin/")
		for _, n := range []string{name, name + ".br", name + ".gz"} {
			if _, err := fs.Stat(dist, n); err == nil {
				return true
			}
		}
		return false
	}
	for _, m := range inlineScript.FindAllStringSubmatch(html, -1) {
		if !strings.Contains(m[1], "src=") && !strings.Contains(m[1], "application/json") {
			t.Errorf("inline script: %s", m[0])
		}
	}
	for _, bad := range []string{"<style", " style=", "<base", "<iframe", "http-equiv"} {
		if strings.Contains(html, bad) {
			t.Errorf("index.html contains %q", bad)
		}
	}
	if regexp.MustCompile(`\son[a-z]+=`).MatchString(html) {
		t.Error("inline event handler")
	}
	for _, m := range attrRef.FindAllStringSubmatch(html, -1) {
		if strings.Contains(m[1], "//") && !strings.HasPrefix(m[1], "/admin/") || !exists(m[1]) {
			t.Errorf("reference %q is external or missing", m[1])
		}
	}
	// The invariant that makes the boot file run first is not document order but the script kinds: the boot script is a
	// classic script (runs when parsed), the module entry is deferred by nature and must not be async.
	var boots, entries int
	for _, m := range inlineScript.FindAllStringSubmatch(html, -1) {
		attrs := m[1]
		src := scriptSrc.FindStringSubmatch(attrs)
		switch {
		case src != nil && bootSrc.MatchString(src[1]):
			boots++
			if strings.Contains(attrs, "type=") || strings.Contains(attrs, "async") || strings.Contains(attrs, "defer") {
				t.Errorf("boot script must be classic (no type, async or defer): %s", m[0])
			}
		case src != nil && strings.Contains(attrs, `type="module"`):
			entries++
			if strings.Contains(attrs, "async") {
				t.Errorf("module entry must not be async: %s", m[0])
			}
			if !exists(src[1]) {
				t.Errorf("module entry %q is missing", src[1])
			}
		}
	}
	if boots != 1 || entries < 1 {
		t.Errorf("want one classic boot script and a module entry, got %d and %d", boots, entries)
	}
	css, _ := fs.Glob(dist, "_nuxt/*.css.gz")
	for _, f := range css {
		for _, m := range cssURL.FindAllStringSubmatch(un(strings.TrimSuffix(f, ".gz")), -1) {
			if !strings.HasPrefix(m[1], "data:") && !exists(m[1]) {
				t.Errorf("%s: url(%s) is missing", f, m[1])
			}
		}
	}
}
