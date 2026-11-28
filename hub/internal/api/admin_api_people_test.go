package api

import (
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/recodive/hansho/hub/internal/config"
	"github.com/recodive/hansho/hub/internal/webhook"
)

// maskJSON sets every key named in mask, at any depth, so a golden holds no random id or token.
func maskJSON(t *testing.T, body []byte, mask map[string]any) []byte {
	t.Helper()
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, m := range mask {
				if _, ok := x[k]; ok {
					x[k] = m
				}
			}
			for _, c := range x {
				walk(c)
			}
		case []any:
			for _, c := range x {
				walk(c)
			}
		}
	}
	walk(v)
	out, _ := json.Marshal(v)
	return out
}

func peopleChannel(t *testing.T, e *env, id, name, max string, aud any) {
	t.Helper()
	body := map[string]any{"name": name, "default_level": "active", "max_level": max}
	if aud != nil {
		body["audience"] = aud
	}
	if w := e.api("PUT", "/api/v1/channels/"+id, body); w.Code != 200 {
		t.Fatalf("PUT channel %s: %d %s", id, w.Code, w.Body)
	}
}

func apiJSON[T any](t *testing.T, w *httptest.ResponseRecorder, status int) T {
	t.Helper()
	if w.Code != status {
		t.Fatalf("want %d, got %d %s", status, w.Code, w.Body)
	}
	checkAPIHeaders(t, w, "response")
	return decode[T](t, w)
}

func apiFields(t *testing.T, w *httptest.ResponseRecorder, field string) {
	t.Helper()
	apiErr(t, w, 400, "invalid_request")
	var b struct{ Fields map[string]string }
	json.Unmarshal(w.Body.Bytes(), &b)
	if b.Fields[field] == "" {
		t.Errorf("no fields.%s in %s", field, w.Body)
	}
}

func TestAdminAPIPeople(t *testing.T) {
	logs := captureLog(t)
	e := newAPIEnv(t, testUI)
	b := e.apiBrowser().signIn()
	if w := b.do("GET", "/admin/api/people", nil, nil); w.Body.String() != "{\"display_name_edit\":false,\"people\":[]}\n" {
		t.Fatalf("empty list: %d %s", w.Code, w.Body)
	}
	phone, watch := e.newDevice("Alice's iPhone"), e.newDevice("Alice's Watch")
	phone.pair("alice")
	e.clk.Advance(time.Second) // devices of one second have no fixed order
	if r := watch.addTo(phone.PairingID, phone.PairingKey); r.Code != 201 {
		t.Fatalf("add device: %d %s", r.Code, r.Body)
	}
	e.clk.Advance(time.Second)
	e.newDevice("Bob <b>phone</b>").pair("bob")
	gone := e.newDevice("Gone phone") // a pairing that ended is not listed
	gone.pair("gone")
	if r := gone.request("DELETE", "/device/v1/pairings/"+gone.PairingID, nil); r.Code != 204 {
		t.Fatalf("unpair: %d", r.Code)
	}
	e.newDevice("Zed phone").pair("Zed") // sorted without regard to case
	e.newDevice("Carl phone").pair("carl")

	w := b.do("GET", "/admin/api/people", nil, nil)
	checkAPIHeaders(t, w, "people")
	list := apiJSON[struct {
		People []struct {
			Name string
		}
	}](t, w, 200)
	var order []string
	for _, p := range list.People {
		order = append(order, p.Name)
	}
	if strings.Join(order, ",") != "alice,bob,carl,Zed" || strings.Contains(w.Body.String(), "Gone phone") || !strings.Contains(w.Body.String(), "Bob <b>phone</b>") {
		t.Errorf("order or content: %v\n%s", order, w.Body)
	}
	adminGolden(t, "people-list", w.Body.Bytes(), nil)

	w = b.do("POST", "/admin/api/people/display-name", map[string]string{"person": "alice", "display_name": "Álice M."}, nil)
	if apiJSON[struct {
		DisplayName string `json:"display_name"`
	}](t, w, 200).DisplayName != "Álice M." {
		t.Errorf("person: %s", w.Body)
	}
	adminGolden(t, "people-display-name", w.Body.Bytes(), nil)
	if !strings.Contains(b.do("GET", "/admin/api/people", nil, nil).Body.String(), "Álice M.") {
		t.Error("display name not listed")
	}
	if !strings.Contains(logs.String(), "admin: display name saved") {
		t.Errorf("no log line:\n%s", logs)
	}
	b.do("POST", "/admin/api/people/display-name", map[string]string{"person": "alice", "display_name": ""}, nil)
	if strings.Contains(b.do("GET", "/admin/api/people", nil, nil).Body.String(), "Álice") {
		t.Error("empty name did not clear")
	}
	apiFields(t, b.do("POST", "/admin/api/people/display-name", map[string]string{"person": "alice", "display_name": strings.Repeat("x", 41)}, nil), "display_name")
	apiFields(t, b.do("POST", "/admin/api/people/display-name", map[string]string{"person": "alice", "display_name": "a\nb"}, nil), "display_name")
	apiFields(t, b.do("POST", "/admin/api/people/display-name", map[string]string{"person": "", "display_name": "x"}, nil), "person")
	apiErr(t, b.do("POST", "/admin/api/people/display-name", "{nope", nil), 400, "invalid_json")
	apiErr(t, b.do("POST", "/admin/api/people/display-name", "{}", map[string]string{"Content-Type": "text/plain"}), 415, "unsupported_media_type")

	// An unused ticket of alice's is dead after the removal, like with the API's unpair call.
	tk := decode[struct{ Ticket string }](t, e.api("POST", "/api/v1/pairing-tickets", map[string]string{"external_user_id": "alice"}))
	before := len(e.relay.revokes())
	apiFields(t, b.do("POST", "/admin/api/people/remove", map[string]string{"person": ""}, nil), "person")
	if got := apiJSON[struct{ Removed int }](t, b.do("POST", "/admin/api/people/remove", map[string]string{"person": "alice"}, nil), 200); got.Removed != 1 {
		t.Errorf("removed %d", got.Removed)
	}
	if n := len(e.relay.revokes()) - before; n != 2 {
		t.Errorf("relay revokes: %d", n)
	}
	if r := e.do("POST", "/device/v1/pairings", e.newDevice("late").redeemBody(tk.Ticket), nil); r.Code != 410 {
		t.Errorf("ticket still works: %d", r.Code)
	}
	if got := apiJSON[struct{ Removed int }](t, b.do("POST", "/admin/api/people/remove", map[string]string{"person": "alice"}, nil), 200); got.Removed != 0 {
		t.Errorf("second removal: %d", got.Removed)
	}
	if strings.Contains(b.do("GET", "/admin/api/people", nil, nil).Body.String(), "alice") || !strings.Contains(logs.String(), "admin: person removed") {
		t.Error("alice still listed, or no log line")
	}
	if w := phone.request("GET", "/device/v1/feeds", nil); w.Code == 200 {
		t.Errorf("a removed device can still sync: %d", w.Code)
	}
}

func TestAdminAPIDisplayNameEditFlag(t *testing.T) {
	e := newEnvCfg(t, func(c *config.Config) {
		c.Admin, c.AdminPassword, c.AdminSPA, c.AllowDisplayNameEdit = true, adminPW, true, true
	})
	e.h = New(Deps{Cfg: e.cfg, Store: e.st, Key: e.hubKey, Relay: e.relay, Now: e.clk.Now, AdminUI: testUI,
		Webhooks: webhook.New(e.st, e.cfg.WebhookURL, e.cfg.WebhookSecret, nil, e.clk.Now)})
	if !strings.HasPrefix(e.apiBrowser().signIn().do("GET", "/admin/api/people", nil, nil).Body.String(), `{"display_name_edit":true`) {
		t.Error("flag not reported")
	}
}

func TestAdminAPIPair(t *testing.T) {
	logs := captureLog(t)
	e := newAPIEnv(t, testUI)
	b := e.apiBrowser().signIn()
	w := b.do("POST", "/admin/api/pair", map[string]string{"name": "  Alex  "}, nil)
	got := apiJSON[struct {
		Name, Link string
		ExpiresAt  string `json:"expires_at"`
		QR         *struct {
			Size int
			Path string
		}
	}](t, w, 200)
	pre := "hansho://pair?hub=https%3A%2F%2Fhub.example.com&t="
	if got.Name != "Alex" || !strings.HasPrefix(got.Link, pre) || !strings.Contains(got.Link, "&fp=") || got.ExpiresAt != "2023-11-14T22:23:20Z" {
		t.Fatalf("pair: %s", w.Body)
	}
	if got.QR == nil || got.QR.Size < 29 || (got.QR.Size-8-17)%4 != 0 || !strings.HasPrefix(got.QR.Path, "M4 4h7v1h-7z") {
		t.Errorf("qr: %+v", got.QR)
	}
	adminGolden(t, "people-pair", w.Body.Bytes(), map[string]any{"link": "hansho://pair?hub=…", "qr": map[string]any{"size": 0, "path": "M…"}})
	ticket, _, _ := strings.Cut(strings.TrimPrefix(got.Link, pre), "&")
	if strings.Contains(logs.String(), ticket) || !strings.Contains(logs.String(), "admin: pair code created") {
		t.Errorf("log:\n%s", logs)
	}
	// The ticket is the API's: it pairs the person under the trimmed name, once.
	if r := e.do("POST", "/device/v1/pairings", e.newDevice("Alex phone").redeemBody(ticket), nil); r.Code != 201 {
		t.Fatalf("redeem: %d %s", r.Code, r.Body)
	}
	if ds, err := e.st.ActiveDevicesForUser("Alex"); err != nil || len(ds) != 1 {
		t.Fatalf("paired devices: %v %v", ds, err)
	}
	if r := e.do("POST", "/device/v1/pairings", e.newDevice("Alex tablet").redeemBody(ticket), nil); r.Code != 410 || !strings.Contains(r.Body.String(), "ticket_used") {
		t.Errorf("second redeem: %d %s", r.Code, r.Body)
	}
	sam := apiJSON[struct{ Link string }](t, b.do("POST", "/admin/api/pair", map[string]string{"name": "Sam"}, nil), 200)
	st, _, _ := strings.Cut(strings.TrimPrefix(sam.Link, pre), "&")
	e.clk.Advance(ticketTTL + time.Second)
	if r := e.do("POST", "/device/v1/pairings", e.newDevice("Sam phone").redeemBody(st), nil); r.Code != 410 || !strings.Contains(r.Body.String(), "ticket_expired") {
		t.Errorf("late redeem: %d %s", r.Code, r.Body)
	}
	for name, v := range map[string]string{"empty": "", "blanks": "   ", "too long": strings.Repeat("a", maxFieldLen+1)} {
		w := b.do("POST", "/admin/api/pair", map[string]string{"name": v}, nil)
		apiFields(t, w, "name")
		if strings.Contains(w.Body.String(), "hansho://") {
			t.Errorf("%s: link in the error", name)
		}
	}
	apiJSON[map[string]any](t, b.do("POST", "/admin/api/pair", map[string]string{"name": strings.Repeat("a", maxFieldLen)}, nil), 200)
	// A refused request makes no ticket.
	apiErr(t, b.do("POST", "/admin/api/pair", map[string]string{"name": "Eve"}, map[string]string{"X-CSRF-Token": "no"}), 403, "bad_csrf")
}

func TestAdminAPIKeys(t *testing.T) {
	logs := captureLog(t)
	e := newAPIEnv(t, testUI)
	b := e.apiBrowser().signIn()
	w := b.do("POST", "/admin/api/keys", map[string]string{"name": "  ci  "}, nil)
	made := apiJSON[struct {
		Key struct {
			ID   int64
			Name string
		}
		Secret string
	}](t, w, 201)
	if made.Key.Name != "ci" || !strings.HasPrefix(made.Secret, "ck_") {
		t.Fatalf("create: %s", w.Body)
	}
	adminGolden(t, "people-key-created", w.Body.Bytes(), map[string]any{"secret": "ck_…", "key": map[string]any{"id": 2, "name": "ci", "created_at": "2023-11-14T22:13:20Z", "revoked_at": nil}})
	if r := e.do("GET", "/api/v1/channels", nil, map[string]string{"Authorization": "Bearer " + made.Secret}); r.Code != 200 {
		t.Errorf("the new key does not work: %d", r.Code)
	}
	lst := b.do("GET", "/admin/api/keys", nil, nil)
	if strings.Contains(lst.Body.String(), made.Secret) || strings.Contains(logs.String(), made.Secret) || !strings.Contains(logs.String(), "admin: api key created") {
		t.Error("the secret leaked, or no log line")
	}
	adminGolden(t, "people-keys", lst.Body.Bytes(), nil)
	for _, v := range []string{"", "  ", strings.Repeat("a", maxFieldLen+1)} {
		apiFields(t, b.do("POST", "/admin/api/keys", map[string]string{"name": v}, nil), "name")
	}
	id := "/admin/api/keys/" + strconv.FormatInt(made.Key.ID, 10)
	if w := b.do("DELETE", id, nil, nil); w.Code != 204 || w.Body.Len() != 0 {
		t.Fatalf("revoke: %d %s", w.Code, w.Body)
	}
	if r := e.do("GET", "/api/v1/channels", nil, map[string]string{"Authorization": "Bearer " + made.Secret}); r.Code != 401 {
		t.Errorf("a revoked key works: %d", r.Code)
	}
	if r := e.api("GET", "/api/v1/channels", nil); r.Code != 200 {
		t.Errorf("another key stopped working: %d", r.Code)
	}
	w = b.do("DELETE", id, nil, nil)
	apiErr(t, w, 409, "already_revoked")
	if !strings.Contains(w.Body.String(), `"revoked_at":"2023-11-14T22:13:20Z"`) {
		t.Errorf("revoked_at: %s", w.Body)
	}
	apiErr(t, b.do("DELETE", "/admin/api/keys/x", nil, nil), 404, "not_found")
	apiErr(t, b.do("DELETE", "/admin/api/keys/9999", nil, nil), 404, "not_found")
	if !strings.Contains(logs.String(), "admin: api key revoked") {
		t.Error("no revoke log line")
	}
}

func TestAdminAPISend(t *testing.T) {
	logs := captureLog(t)
	e := newAPIEnv(t, testUI)
	b := e.apiBrowser().signIn()
	e.newDevice("phone").pair("alex")
	peopleChannel(t, e, "alerts", "Alerts", "critical", nil)
	peopleChannel(t, e, "pager", "Pager", "page", nil)
	peopleChannel(t, e, "private", "Private", "active", map[string]any{"mode": "only", "users": []string{"bob"}})
	peopleChannel(t, e, "calm", "Calm", "active", nil)

	w := b.do("GET", "/admin/api/send/options?person=alex", nil, nil)
	opts := apiJSON[struct {
		Devices  int
		Channels []struct{ ID string }
	}](t, w, 200)
	if opts.Devices != 1 || len(opts.Channels) != 3 || strings.Contains(w.Body.String(), "private") {
		t.Fatalf("options: %s", w.Body)
	}
	adminGolden(t, "people-send-options", w.Body.Bytes(), nil)
	if w := b.do("GET", "/admin/api/send/options?person=zed", nil, nil); !strings.Contains(w.Body.String(), `"devices":0`) {
		t.Errorf("unpaired: %s", w.Body)
	}
	if w := b.do("GET", "/admin/api/send/options?person=bob", nil, nil); !strings.Contains(w.Body.String(), "private") {
		t.Errorf("bob: %s", w.Body)
	}
	apiFields(t, b.do("GET", "/admin/api/send/options", nil, nil), "person")
	apiFields(t, b.do("GET", "/admin/api/send/options?person="+strings.Repeat("a", 257), nil, nil), "person")

	send := func(kv ...any) *httptest.ResponseRecorder {
		body := map[string]any{"person": "alex", "channel": "alerts", "level": nil, "title": "Disk full", "body": "db-1 is at 98%", "data": nil, "page": map[string]any{"interval_s": nil, "max_retries": nil}}
		for i := 0; i < len(kv); i += 2 {
			body[kv[i].(string)] = kv[i+1]
		}
		return b.do("POST", "/admin/api/send", body, nil)
	}
	type sent struct {
		Message struct {
			ID, Level, Status string
			Attempts          int
			Deliveries        []struct {
				DeviceID string `json:"device_id"`
			}
		}
		LoweredFrom *string `json:"lowered_from"`
	}
	mask := map[string]any{"id": "msg_…", "device_id": "dev_…"}
	w = send("level", "time-sensitive", "data", map[string]any{"name": "Ada"})
	got := apiJSON[sent](t, w, 200)
	if got.Message.Level != "time-sensitive" || got.Message.Status != "queued" || got.LoweredFrom != nil || len(got.Message.Deliveries) != 1 {
		t.Fatalf("send: %s", w.Body)
	}
	adminGolden(t, "people-send", maskJSON(t, w.Body.Bytes(), mask), nil)
	if !strings.Contains(logs.String(), "admin: test message sent") || !strings.Contains(logs.String(), "message_id="+got.Message.ID) ||
		strings.Contains(logs.String(), "Disk full") || strings.Contains(logs.String(), "98%") || strings.Contains(logs.String(), "Ada") {
		t.Errorf("log line:\n%s", logs)
	}
	if err := e.worker.RunOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(e.relay.pushes()) != 1 {
		t.Errorf("pushes: %d", len(e.relay.pushes()))
	}
	w = b.do("GET", "/admin/api/messages/"+got.Message.ID, nil, nil)
	if st := apiJSON[sent](t, w, 200); st.Message.ID != "" {
		t.Error("the message is the body itself")
	}
	m := apiJSON[struct {
		ID, Status, Person, Channel string
		Deliveries                  []struct{ Status string }
	}](t, w, 200)
	if m.ID != got.Message.ID || m.Status != "delivered" || m.Person != "alex" || m.Channel != "alerts" || len(m.Deliveries) != 1 || m.Deliveries[0].Status != "sent" {
		t.Errorf("status: %s", w.Body)
	}
	adminGolden(t, "people-message", maskJSON(t, w.Body.Bytes(), mask), nil)
	apiErr(t, b.do("GET", "/admin/api/messages/msg_nope", nil, nil), 404, "not_found")

	// The channel's max level applies and is reported; its default applies when none is asked.
	if g := apiJSON[sent](t, send("channel", "calm", "level", "page"), 200); g.Message.Level != "active" || g.LoweredFrom == nil || *g.LoweredFrom != "page" {
		t.Errorf("lowered: %+v", g)
	}
	if g := apiJSON[sent](t, send("channel", "calm"), 200); g.Message.Level != "active" || g.LoweredFrom != nil {
		t.Errorf("default: %+v", g)
	}
	if g := apiJSON[sent](t, send("channel", "pager", "level", ""), 200); g.Message.Level != "active" {
		t.Errorf("empty level: %+v", g)
	}
	// Page defaults are 120 s and 5 retries.
	pg := apiJSON[sent](t, send("channel", "pager", "level", "page"), 200)
	if pm, err := e.st.GetMessage(pg.Message.ID); err != nil || pm.PageIntervalS != 120 || pm.PageMaxRetries != 5 {
		t.Errorf("page defaults: %+v %v", pm, err)
	}
	// An unpaired person still gets a message, undeliverable.
	if g := apiJSON[sent](t, send("person", "zed"), 200); g.Message.Status != "undeliverable" {
		t.Errorf("unpaired: %+v", g)
	}

	// A refused request sends nothing.
	if err := e.worker.RunOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
	pushes := len(e.relay.pushes())
	apiFields(t, send("title", "  "), "title")
	apiFields(t, send("body", ""), "body")
	apiFields(t, send("channel", ""), "channel")
	apiFields(t, send("channel", "nope"), "channel")
	apiFields(t, send("level", "loud"), "level")
	apiFields(t, send("person", ""), "person")
	apiFields(t, send("data", []any{1}), "data")
	apiFields(t, send("data", "text"), "data")
	apiFields(t, send("channel", "pager", "level", "page", "page", map[string]any{"interval_s": 0, "max_retries": nil}), "page.interval_s")
	apiFields(t, send("channel", "pager", "level", "page", "page", map[string]any{"interval_s": nil, "max_retries": 101}), "page.max_retries")
	apiErr(t, send("page", map[string]any{"interval_s": 1.5}), 400, "invalid_json")
	apiErr(t, send("channel", "private"), 409, "not_allowed")
	if err := e.worker.RunOnce(t.Context()); err != nil || len(e.relay.pushes()) != pushes {
		t.Errorf("a refused send pushed: %d %v", len(e.relay.pushes())-pushes, err)
	}
	if g := apiJSON[sent](t, send("channel", "private", "person", "bob"), 200); g.Message.Level != "active" {
		t.Errorf("bob: %+v", g)
	}
}

func TestAdminAPISettings(t *testing.T) {
	e := newAPIEnv(t, testUI)
	b := e.apiBrowser().signIn()
	w := b.do("GET", "/admin/api/settings", nil, nil)
	got := apiJSON[struct {
		Settings []struct {
			Name, Value string
			Env         []string
		}
		Logo bool
	}](t, w, 200)
	if got.Logo || len(got.Settings) == 0 {
		t.Fatalf("settings: %s", w.Body)
	}
	for _, s := range got.Settings {
		if s.Env == nil {
			t.Errorf("%s: env is null", s.Name)
		}
	}
	for _, secret := range []string{"whsec", "chal-token", adminPW, "backend.example.com/hooks"} {
		if strings.Contains(w.Body.String(), secret) {
			t.Errorf("the response holds %q", secret)
		}
	}
	// The build and the key's fingerprint differ from machine to machine.
	var m map[string][]map[string]any
	json.Unmarshal(w.Body.Bytes(), &m)
	for _, s := range m["settings"] {
		if s["name"] == "Build" || s["name"] == "Pairing fingerprint" {
			s["value"] = "…"
		}
	}
	m2 := map[string]any{"logo": got.Logo, "settings": m["settings"]}
	body, _ := json.Marshal(m2)
	adminGolden(t, "people-settings", body, nil)
}

func TestAdminQR(t *testing.T) {
	size, path, err := adminQR("hansho://pair?hub=x")
	if err != nil || size != 21+8 && size != 25+8 || !strings.HasPrefix(path, "M4 4h7v1h-7z") {
		t.Errorf("qr: %d %.20s %v", size, path, err)
	}
}
