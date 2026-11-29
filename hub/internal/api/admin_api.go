package api

import (
	"bytes"
	"compress/gzip"
	"crypto/subtle"
	"embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
)

// The admin's JSON API (/admin/api) and the shell that serves the Nuxt app (docs/admin-nuxt.md sections 1.3 and 2). The
// built app is pre-compressed (.br and .gz) and embedded; "all:" keeps the directory compilable with only .gitkeep in it.
//
//go:embed all:admin_dist
var adminDist embed.FS

const (
	adminCSP = "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; font-src 'self'; img-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
	// adminMaxLogin bounds the sign-in body.
	adminMaxLogin = 4 << 10
)

type adminAPIKind int

const (
	adminShell  adminAPIKind = iota // public: the app and its assets contain no data
	adminLogin                      // no session yet: origin and lockout instead
	adminRead                       // needs a session
	adminWrite                      // needs a session, a same-origin request and the CSRF header
	adminUpload                     // like adminWrite, with a multipart body
	adminAny                        // the catch-all: GET and HEAD are adminRead, every other method adminWrite
)

type adminAPIRoute struct {
	pattern string
	kind    adminAPIKind
	h       adminHandler
}

// adminAPIRoutes is every route under /admin/api. The catch-all comes last so a typo or a wrong method gets the same
// headers and checks as the rest; no route under /admin/api answers 405.
func (s *server) adminAPIRoutes() []adminAPIRoute {
	rts := []adminAPIRoute{
		{"POST /admin/api/login", adminLogin, s.adminAPILogin},
		{"GET /admin/api/session", adminRead, s.adminAPISession},
		{"POST /admin/api/logout", adminWrite, s.adminAPILogout},
	}
	rts = append(rts, s.adminCatalogRoutes()...)
	rts = append(rts, s.adminPeopleRoutes()...)
	notFound := func(w http.ResponseWriter, _ *http.Request, _ string) {
		adminError(w, http.StatusNotFound, "not_found", "There is nothing at this address.", nil)
	}
	return append(rts, adminAPIRoute{"/admin/api/", adminAny, notFound}, adminAPIRoute{"/admin/api", adminAny, notFound})
}

// adminShellRoutes serve the app from ui.
func (s *server) adminShellRoutes(ui fs.FS) []adminAPIRoute {
	return []adminAPIRoute{
		{"/admin", adminShell, func(w http.ResponseWriter, r *http.Request, _ string) {
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				http.Redirect(w, r, "/admin/", http.StatusSeeOther)
				return
			}
			adminError(w, http.StatusMethodNotAllowed, "method_not_allowed", "That method is not allowed here.", nil)
		}},
		{"/admin/", adminShell, adminShellHandler(ui)},
	}
}

// adminAPIWrap adds the headers every admin response carries and the checks of the route's kind, in the order of 2.2.
func (s *server) adminAPIWrap(rt adminAPIRoute) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", adminCSP)
		kind := rt.kind
		if kind == adminAny {
			if kind = adminWrite; r.Method == http.MethodGet || r.Method == http.MethodHead {
				kind = adminRead
			}
		}
		csrf := ""
		if kind != adminShell && kind != adminLogin {
			var ok bool
			if csrf, ok = s.adminSession(r); !ok {
				adminError(w, http.StatusUnauthorized, "signed_out", "Sign in to continue.", nil)
				return
			}
		}
		if kind == adminLogin || kind == adminWrite || kind == adminUpload {
			if !s.adminSameOrigin(r) {
				adminError(w, http.StatusForbidden, "bad_origin", "This request did not come from the admin. Reload the page and try again.", nil)
				return
			}
		}
		if kind == adminWrite || kind == adminUpload {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(csrf)) != 1 {
				adminError(w, http.StatusForbidden, "bad_csrf", "This page has expired. Reload it and try again.", nil)
				return
			}
		}
		rt.h(w, r, csrf)
	}
}

// adminError answers with the error shape of 2.1. extra adds fields such as fields, used_by or retry_after.
func adminError(w http.ResponseWriter, status int, code, msg string, extra map[string]any) {
	b := map[string]any{"error": code, "message": msg}
	for k, v := range extra {
		b[k] = v
	}
	writeJSON(w, status, b)
}

// adminInvalid is a 400 invalid_request with the field messages keyed by JSON path.
func adminInvalid(w http.ResponseWriter, msg string, fields map[string]string) {
	adminError(w, http.StatusBadRequest, "invalid_request", msg, map[string]any{"fields": fields})
}

// adminInternal logs err and answers 500 without details.
func (s *server) adminInternal(w http.ResponseWriter, what string, err error) {
	s.log.Error("admin: "+what, "err", err)
	adminError(w, http.StatusInternalServerError, "internal", "Something went wrong. Try again.", nil)
}

// adminDecode reads a JSON body of at most limit bytes into v. A body with another content type is 415, one over the
// limit 413 and an unparsable one 400. On failure it has written the answer.
func adminDecode(w http.ResponseWriter, r *http.Request, limit int64, v any) bool {
	if r.ContentLength != 0 {
		if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
			adminError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Send the request as application/json.", nil)
			return false
		}
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		adminError(w, http.StatusRequestEntityTooLarge, "too_large", "That is more than the hub accepts in one request.", nil)
		return false
	case err != nil || json.Unmarshal(b, v) != nil:
		adminError(w, http.StatusBadRequest, "invalid_json", "The request is not valid JSON.", nil)
		return false
	}
	return true
}

// adminSessionBody is the body of a session: the hub's name, the CSRF token and the expiry of the cookie c.
func (s *server) adminSessionBody(c *http.Cookie) map[string]any {
	payload, _, _ := strings.Cut(c.Value, ".")
	b, _ := b64url.DecodeString(payload)
	exp := time.Unix(int64(binary.BigEndian.Uint64(b)), 0).UTC()
	return map[string]any{
		"hub": map[string]string{"display_name": s.Cfg.DisplayName}, "csrf": s.adminMAC("csrf", payload), "expires_at": exp.Format(time.RFC3339),
	}
}

func (s *server) adminAPISession(w http.ResponseWriter, r *http.Request, _ string) {
	c, _ := r.Cookie(adminCookie) // adminRead has checked it
	writeJSON(w, http.StatusOK, s.adminSessionBody(c))
}

func (s *server) adminAPILogin(w http.ResponseWriter, r *http.Request, _ string) {
	client, now := adminClient(r), s.Now()
	if d := s.adminLimit.wait(client, now); d > 0 { // before the body is read and before PBKDF2
		w.Header().Set("Retry-After", strconv.Itoa(adminSeconds(d)))
		adminError(w, http.StatusTooManyRequests, "locked", "Try again in "+adminWaitText(d)+".", map[string]any{"retry_after": adminSeconds(d)})
		return
	}
	var in struct {
		Password any `json:"password"`
	}
	if !adminDecode(w, r, adminMaxLogin, &in) {
		return
	}
	if d := s.adminLimit.begin(client, now); d > 0 { // counts the try under the lock, before the slow check
		w.Header().Set("Retry-After", strconv.Itoa(adminSeconds(d)))
		adminError(w, http.StatusTooManyRequests, "locked", "Try again in "+adminWaitText(d)+".", map[string]any{"retry_after": adminSeconds(d)})
		return
	}
	if pw, ok := in.Password.(string); !ok || pw == "" || !s.adminPasswordOK(pw) {
		s.log.Warn("admin: sign-in failed", "client", client)
		adminError(w, http.StatusUnauthorized, "wrong_password", "That password is not right.", nil)
		return
	}
	s.adminLimit.clear(client)
	c, err := s.adminNewCookie()
	if err != nil {
		s.adminInternal(w, "session failed", err)
		return
	}
	http.SetCookie(w, c)
	s.log.Info("admin: signed in", "client", client)
	writeJSON(w, http.StatusOK, s.adminSessionBody(c))
}

func (s *server) adminAPILogout(w http.ResponseWriter, r *http.Request, _ string) {
	http.SetCookie(w, &http.Cookie{
		Name: adminCookie, Path: "/admin", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	})
	s.log.Info("admin: signed out", "client", adminClient(r))
	w.WriteHeader(http.StatusNoContent)
}

// adminTypes are the file types the shell serves, by the extension of the original file.
var adminTypes = map[string]string{
	".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8", ".html": "text/html; charset=utf-8",
	".json": "application/json", ".svg": "image/svg+xml", ".woff2": "font/woff2", ".png": "image/png",
	".ico": "image/x-icon", ".txt": "text/plain; charset=utf-8",
}

// adminAccepts reports whether an Accept-Encoding header allows enc (q=0 refuses it; "*" covers what is not named).
func adminAccepts(header, enc string) bool {
	star := false
	for _, part := range strings.Split(header, ",") {
		name, params, _ := strings.Cut(part, ";")
		name = strings.ToLower(strings.TrimSpace(name))
		if name != enc && name != "*" {
			continue
		}
		q := 1.0
		if k, v, ok := strings.Cut(strings.TrimSpace(params), "="); ok && strings.TrimSpace(k) == "q" {
			q, _ = strconv.ParseFloat(strings.TrimSpace(v), 64)
		}
		if name == enc {
			return q > 0
		}
		star = q > 0
	}
	return star
}

// adminServe writes the file name from ui in the encoding the client accepts: name.br, name.gz, name itself, or name.gz
// decoded. It reports false when the FS has none of them.
func adminServe(w http.ResponseWriter, r *http.Request, ui fs.FS, name string) bool {
	h, ae := w.Header(), r.Header.Get("Accept-Encoding")
	send := func(file, enc string) bool {
		b, err := fs.ReadFile(ui, file)
		if err != nil {
			return false
		}
		h.Set("Content-Type", adminTypes[path.Ext(name)])
		h.Set("Vary", "Accept-Encoding")
		if enc != "" {
			h.Set("Content-Encoding", enc)
		}
		h.Set("Content-Length", strconv.Itoa(len(b)))
		_, _ = w.Write(b)
		return true
	}
	if adminAccepts(ae, "br") && send(name+".br", "br") || adminAccepts(ae, "gzip") && send(name+".gz", "gzip") || send(name, "") {
		return true
	}
	b, err := fs.ReadFile(ui, name+".gz")
	if err != nil {
		return false
	}
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return false
	}
	h.Set("Content-Type", adminTypes[path.Ext(name)])
	h.Set("Vary", "Accept-Encoding")
	_, _ = io.Copy(w, zr)
	return true
}

// adminShellHandler serves the app: a file when the path names one, index.html for any other path without a served
// extension (client routes), and 404 for a missing asset, so a stale chunk never arrives as HTML.
func adminShellHandler(ui fs.FS) adminHandler {
	return func(w http.ResponseWriter, r *http.Request, _ string) {
		notFound := func() { adminError(w, http.StatusNotFound, "not_found", "There is nothing at this address.", nil) }
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			adminError(w, http.StatusMethodNotAllowed, "method_not_allowed", "That method is not allowed here.", nil)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+strings.TrimPrefix(r.URL.Path, "/admin/")), "/")
		for _, el := range strings.Split(name, "/") {
			if strings.HasPrefix(el, ".") {
				notFound()
				return
			}
		}
		if name != "" {
			_, known := adminTypes[path.Ext(name)]
			if known && adminServe(w, r, ui, name) {
				return
			}
			if known || strings.HasPrefix(name, "_nuxt/") {
				notFound()
				return
			}
		}
		if !adminServe(w, r, ui, "index.html") {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, "The admin UI is not built into this hub. Build the image, or run `pnpm hub` in hub/admin-ui.")
		}
	}
}
