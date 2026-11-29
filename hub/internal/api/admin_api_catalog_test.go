package api

import (
	"bytes"
	"encoding/json"
	"mime"
	"mime/multipart"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"

	"github.com/recodive/hansho/hub/internal/store"
)

// jsonOf decodes a response body.
func jsonOf[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}
	return v
}

// golden checks the status and writes or compares the response body against testdata/admin/catalog-<name>.json.
func (b *apiBrowser) golden(w *httptest.ResponseRecorder, status int, name string) *httptest.ResponseRecorder {
	b.e.t.Helper()
	if w.Code != status {
		b.e.t.Fatalf("%s: want %d, got %d %s", name, status, w.Code, w.Body)
	}
	checkAPIHeaders(b.e.t, w, name)
	if status != 204 {
		adminGolden(b.e.t, "catalog-"+name, w.Body.Bytes(), nil)
	}
	return w
}

// catalogEnv is a signed-in admin with a sender key.
func catalogEnv(t *testing.T) (*env, *apiBrowser) {
	e := newAPIEnv(t, testUI)
	return e, e.apiBrowser().signIn()
}

func chBody(name string, aud map[string]any) map[string]any {
	return map[string]any{"name": name, "default_level": "active", "max_level": "critical", "sound": "", "template_id": "", "thread": "",
		"actions": []any{}, "audience": aud}
}

var everyone = map[string]any{"mode": "everyone", "users": []string{}, "groups": []string{}}

func TestAdminAPIChannels(t *testing.T) {
	logs := captureLog(t)
	e, b := catalogEnv(t)
	b.golden(b.do("POST", "/admin/api/groups", map[string]any{"id": "oncall", "members": []string{"alex"}}, nil), 201, "groups-create")

	create := chBody("Alerts", map[string]any{"mode": "only", "users": []string{" alex ", "alex", "bob", ""}, "groups": []string{"oncall"}})
	create["id"] = "alerts"
	create["actions"] = []any{map[string]any{"id": "ack", "title": "Acknowledge", "kind": "", "url": "", "ack": true}}
	b.golden(b.do("POST", "/admin/api/channels", create, nil), 201, "channels-create")
	if got, _ := e.st.GetChannel("alerts"); strings.Join(got.Audience.Users, ",") != "alex,bob" {
		t.Errorf("users were not trimmed and deduplicated: %v", got.Audience.Users)
	}
	apiErr(t, b.do("POST", "/admin/api/channels", create, nil), 409, "exists")

	// A refused save stores nothing and names the field by its JSON path.
	bad := chBody("", map[string]any{"mode": "only", "users": []string{}, "groups": []string{}})
	bad["id"] = "bad id"
	b.golden(b.do("POST", "/admin/api/channels", bad, nil), 400, "channels-create-invalid")
	bad = chBody("Nope", everyone)
	bad["id"] = "nope"
	bad["actions"] = []any{map[string]any{"id": "go", "title": "Go", "kind": "url", "url": "http://x"}}
	b.golden(b.do("POST", "/admin/api/channels", bad, nil), 400, "channels-create-action")
	bad["actions"], bad["template_id"] = []any{}, "ghost"
	apiErr(t, b.do("POST", "/admin/api/channels", bad, nil), 400, "invalid_request")
	if _, err := e.st.GetChannel("nope"); err == nil {
		t.Error("a refused channel was stored")
	}
	noAud := chBody("Nope", nil)
	noAud["id"], noAud["audience"] = "nope", nil
	apiErr(t, b.do("POST", "/admin/api/channels", noAud, nil), 400, "invalid_request")
	if w := b.do("PUT", "/admin/api/channels/alerts", map[string]any{"name": "x", "default_level": "active", "max_level": "critical"}, nil); w.Code != 400 {
		t.Errorf("a PUT without an audience: %d", w.Code)
	}

	// The path id wins over a body id; an API-set action kind survives an admin save.
	e.api("PUT", "/api/v1/channels/api-set", map[string]any{"name": "Api", "default_level": "active", "max_level": "critical",
		"actions": []any{map[string]any{"id": "x", "title": "X", "kind": "custom", "ack": false}}, "audience": everyone})
	save := chBody("Api renamed", everyone)
	save["id"] = "other"
	save["actions"] = []any{map[string]any{"id": "x", "title": "X", "kind": "custom", "ack": false}}
	b.golden(b.do("PUT", "/admin/api/channels/api-set", save, nil), 200, "channels-put")
	if _, err := e.st.GetChannel("other"); err == nil {
		t.Error("the body id created a channel")
	}
	if got, _ := e.st.GetChannel("api-set"); !strings.Contains(got.ActionsJSON, `"kind":"custom"`) {
		t.Errorf("the action kind was lost: %s", got.ActionsJSON)
	}
	b.golden(b.do("GET", "/admin/api/channels", nil, nil), 200, "channels-list")

	// The copied API call (the object without id and managed_by) replays to an identical channel.
	got := jsonOf[map[string]any](t, b.do("GET", "/admin/api/channels/alerts", nil, nil))
	delete(got, "id")
	delete(got, "managed_by")
	if w := e.api("PUT", "/api/v1/channels/replay", got); w.Code != 200 {
		t.Fatalf("replay: %d %s", w.Code, w.Body)
	}
	a, _ := e.st.GetChannel("alerts")
	r, _ := e.st.GetChannel("replay")
	a.ID, r.ID, a.Thread, r.Thread = "", "", "", ""
	if a.Name != r.Name || a.ActionsJSON != r.ActionsJSON || a.Audience.Mode != r.Audience.Mode || strings.Join(a.Audience.Users, ",") != strings.Join(r.Audience.Users, ",") {
		t.Errorf("replay differs: %+v vs %+v", a, r)
	}

	// Deleted channels are gone for GET, PUT and DELETE, and the id is reusable.
	if w := b.do("DELETE", "/admin/api/channels/alerts", nil, nil); w.Code != 204 {
		t.Fatalf("delete: %d", w.Code)
	}
	for _, m := range []string{"GET", "PUT", "DELETE"} {
		apiErr(t, b.do(m, "/admin/api/channels/alerts", chBody("x", everyone), nil), 404, "not_found")
	}
	create["audience"] = everyone
	b.do("POST", "/admin/api/channels", create, nil)
	if c, _ := e.st.GetChannel("alerts"); c.Name != "Alerts" || !c.DeletedAt.IsZero() {
		t.Errorf("recreate: %+v", c)
	}
	for _, want := range []string{"admin: channel created", "admin: channel saved", "admin: channel deleted"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("no %q log line", want)
		}
	}
}

func TestAdminAPIGroups(t *testing.T) {
	e, b := catalogEnv(t)
	b.golden(b.do("POST", "/admin/api/groups", map[string]any{"id": "team", "members": []string{" bob ", "alex", "bob", ""}}, nil), 201, "groups-create-trimmed")
	if m, _ := e.st.GetGroup("team"); strings.Join(m, ",") != "alex,bob" {
		t.Errorf("members: %v", m)
	}
	apiErr(t, b.do("POST", "/admin/api/groups", map[string]any{"id": "team", "members": []string{}}, nil), 409, "exists")
	b.golden(b.do("POST", "/admin/api/groups", map[string]any{"id": "bad id", "members": []string{}}, nil), 400, "groups-create-invalid")
	if w := b.do("POST", "/admin/api/groups", map[string]any{"id": "empty"}, nil); w.Code != 201 {
		t.Errorf("an empty group: %d", w.Code)
	}
	var many []string
	for i := 0; i < 3000; i++ {
		many = append(many, "person-"+strings.Repeat("x", 5)+string(rune('a'+i%26))+string(rune('a'+i/26%26))+string(rune('a'+i/676)))
	}
	if w := b.do("PUT", "/admin/api/groups/empty", map[string]any{"members": many}, nil); w.Code != 200 {
		t.Errorf("3000 members: %d %s", w.Code, w.Body.String()[:80])
	}
	apiErr(t, b.do("PUT", "/admin/api/groups/ghost", map[string]any{"members": []string{}}, nil), 404, "not_found")

	// used_by lists the naming channels; deleting works while in use.
	ch := chBody("Pages", map[string]any{"mode": "except", "users": []string{}, "groups": []string{"team"}})
	ch["id"] = "pages"
	b.do("POST", "/admin/api/channels", ch, nil)
	b.golden(b.do("GET", "/admin/api/groups/team", nil, nil), 200, "groups-get")
	if w := b.do("DELETE", "/admin/api/groups/team", nil, nil); w.Code != 204 {
		t.Fatalf("delete in use: %d", w.Code)
	}
	apiErr(t, b.do("DELETE", "/admin/api/groups/team", nil, nil), 404, "not_found")
	if w := b.do("GET", "/admin/api/groups", nil, nil); strings.Contains(w.Body.String(), `"team"`) {
		t.Errorf("team listed after delete: %s", w.Body)
	}
}

const adminTpl = `{"type":"vstack","children":[{"type":"text","style":"headline","text":"{{title}}"}]}`

func TestAdminAPITemplates(t *testing.T) {
	e, b := catalogEnv(t)
	b.golden(b.do("POST", "/admin/api/templates", map[string]any{"id": "status", "body": json.RawMessage(adminTpl)}, nil), 201, "templates-create")
	apiErr(t, b.do("POST", "/admin/api/templates", map[string]any{"id": "status", "body": json.RawMessage(adminTpl)}, nil), 409, "exists")
	b.golden(b.do("POST", "/admin/api/templates", map[string]any{"id": "bad", "body": json.RawMessage(`{"type":"vstack","children":[{"type":"nope"}]}`)}, nil), 400, "templates-create-invalid")
	if _, err := e.st.GetTemplate("bad"); err == nil {
		t.Error("an invalid template was stored")
	}

	// An unchanged body keeps the version; a changed one raises it; a stale base_version is a 409 and writes nothing.
	same := b.golden(b.do("PUT", "/admin/api/templates/status", map[string]any{"base_version": 1, "body": json.RawMessage(" " + adminTpl + "\n")}, nil), 200, "templates-put-unchanged")
	if got := jsonOf[struct {
		Version int
		Changed bool
	}](t, same); got.Version != 1 || got.Changed {
		t.Errorf("unchanged: %+v", got)
	}
	edited := strings.Replace(adminTpl, "headline", "title", 1)
	put := func(base int) *httptest.ResponseRecorder {
		return b.do("PUT", "/admin/api/templates/status", map[string]any{"base_version": base, "body": json.RawMessage(edited)}, nil)
	}
	b.golden(put(1), 200, "templates-put")
	b.golden(put(1), 409, "templates-put-conflict")
	if tpl, _ := e.st.GetTemplate("status"); tpl.Version != 2 || !strings.Contains(string(tpl.Body), "title") {
		t.Errorf("stored: %+v", tpl)
	}
	b.golden(b.do("PUT", "/admin/api/templates/status", map[string]any{"base_version": 2, "body": json.RawMessage(`{"type":"nope"}`)}, nil), 400, "templates-put-invalid")
	if tpl, _ := e.st.GetTemplate("status"); tpl.Version != 2 {
		t.Errorf("a bad edit changed the template: %+v", tpl)
	}
	apiErr(t, b.do("PUT", "/admin/api/templates/ghost", map[string]any{"base_version": 1, "body": json.RawMessage(adminTpl)}, nil), 404, "not_found")
	// "Save mine over it": resend with the current version.
	if w := put(2); w.Code != 200 {
		t.Errorf("resend: %d", w.Code)
	}
	b.golden(b.do("GET", "/admin/api/templates", nil, nil), 200, "templates-list")

	// A feed's published template or override blocks the admin delete, with a feed entry; the sender delete still works.
	e.api("PUT", "/api/v1/feeds/pub", map[string]any{"template_id": "status", "title": "Pub", "data": map[string]any{}})
	e.api("PUT", "/api/v1/templates/spare", map[string]any{"version": 1, "body": json.RawMessage(adminTpl)})
	e.api("PUT", "/api/v1/feeds/ovr", map[string]any{"data": map[string]any{}})
	spare := "spare"
	e.st.SetFeedOverride("ovr", "", nil, &spare, nil)
	ch := chBody("Uses it", everyone)
	ch["id"], ch["template_id"] = "uses-it", "status"
	b.do("POST", "/admin/api/channels", ch, nil)
	if w := b.do("DELETE", "/admin/api/templates/status", nil, nil); w.Code != 409 || !strings.Contains(w.Body.String(), `"kind":"channel"`) {
		t.Errorf("a channel blocks the delete: %d %s", w.Code, w.Body)
	}
	b.do("DELETE", "/admin/api/channels/uses-it", nil, nil)
	b.golden(b.do("DELETE", "/admin/api/templates/status", nil, nil), 409, "templates-delete-in-use-published")
	if w := b.do("DELETE", "/admin/api/templates/spare", nil, nil); w.Code != 409 || !strings.Contains(w.Body.String(), `"kind":"feed"`) {
		t.Errorf("override blocks the delete: %d %s", w.Code, w.Body)
	}
	if w := e.api("DELETE", "/api/v1/templates/spare", nil); w.Code != 204 {
		t.Errorf("the sender delete of a feed-only template: %d", w.Code)
	}
	e.st.SetFeedOverride("ovr", "", nil, nil, nil)
	e.api("PUT", "/api/v1/feeds/pub", map[string]any{"template_id": "", "title": "Pub", "data": map[string]any{}})
	if w := b.do("DELETE", "/admin/api/templates/status", nil, nil); w.Code != 204 {
		t.Errorf("delete: %d %s", w.Code, w.Body)
	}
	apiErr(t, b.do("DELETE", "/admin/api/templates/status", nil, nil), 404, "not_found")
}

type part struct {
	name, file string
	data       []byte
}

// upload sends a multipart PUT to a sound.
func (b *apiBrowser) upload(id string, parts ...part) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for _, p := range parts {
		h := textproto.MIMEHeader{}
		prm := map[string]string{"name": p.name}
		if p.file != "" {
			prm["filename"] = p.file
		}
		h.Set("Content-Disposition", mime.FormatMediaType("form-data", prm))
		w, _ := mw.CreatePart(h)
		w.Write(p.data)
	}
	mw.Close()
	return b.do("PUT", "/admin/api/sounds/"+id, buf.Bytes(), map[string]string{"Content-Type": mw.FormDataContentType()})
}

func TestAdminAPISounds(t *testing.T) {
	logs := captureLog(t)
	e, b := catalogEnv(t)
	b.golden(b.upload("ding", part{"file", "ding.caf", cafBytes()}), 201, "sounds-create")
	b.golden(b.upload("ding", part{"file", "ding.caf", cafBytes()}), 200, "sounds-replace")
	b.golden(b.do("GET", "/admin/api/sounds", nil, nil), 200, "sounds-list")

	// The admin's verdict on every fixture equals the sender API's.
	fixtures := map[string]struct {
		ct   string
		data []byte
		name string
	}{
		"wav": {"audio/wav", wavBytes(2), "a.wav"}, "wav-long": {"audio/wav", wavBytes(31), "a.wav"}, "aiff": {"audio/aiff", aiffBytes(8000, 100), "a.aiff"},
		"aiff-long": {"audio/aiff", aiffBytes(8000*31, 100), "a.aiff"}, "caf": {"audio/x-caf", cafBytes(), "a.caf"},
		"text": {"text/plain", []byte("hello"), "a.txt"}, "bad-wav": {"audio/wav", []byte("RIFFxxxxWAVEnope"), "a.wav"},
		"big": {"audio/wav", wavBytes(66), "a.wav"}, "no-ext": {"audio/wav", wavBytes(1), "blob"},
	}
	for name, f := range fixtures {
		id := "fx-" + name
		want := e.putSound(id, f.ct, f.data).Code == 200
		got := b.upload(id, part{"file", f.name, f.data})
		if (got.Code == 200 || got.Code == 201) != want {
			t.Errorf("%s: admin %d, sender accepts %v: %s", name, got.Code, want, got.Body)
		}
	}
	if w := b.upload("none"); w.Code != 400 || !strings.Contains(w.Body.String(), "Choose a sound file.") {
		t.Errorf("no file: %d %s", w.Code, w.Body)
	}
	b.golden(b.upload("junk", part{"file", "x.txt", []byte("not audio")}), 400, "sounds-invalid")
	apiErr(t, b.upload("bad.id", part{"file", "x.caf", cafBytes()}), 400, "invalid_request")

	// Other parts are ignored, the first file part wins, and the client's name is never stored, logged or returned.
	w := b.upload("hostile", part{"note", "", []byte("x")}, part{"file", "../../MARKER9\n.caf", cafBytes()}, part{"file", "second.wav", wavBytes(1)})
	if w.Code != 201 || strings.Contains(w.Body.String(), "MARKER9") || strings.Contains(logs.String(), "MARKER9") {
		t.Errorf("hostile name: %d %s", w.Code, w.Body)
	}
	if name, err := e.st.SoundFilename("hostile"); err != nil || name != "hostile.caf" {
		t.Errorf("stored filename %q %v", name, err)
	}
	if x, _ := e.st.GetSound("hostile"); x.ContentType != "audio/x-caf" {
		t.Errorf("the second file part won: %s", x.ContentType)
	}

	// Between 1 MB and the cap is a field error; over the cap is 413.
	if w := b.upload("huge", part{"file", "x.caf", append(cafBytes(), make([]byte, maxSoundBytes)...)}); w.Code != 400 || !strings.Contains(w.Body.String(), "1 MB") {
		t.Errorf("1 MB: %d %s", w.Code, w.Body)
	}
	apiErr(t, b.upload("huge", part{"file", "x.caf", make([]byte, maxSoundBytes+128<<10)}), 413, "too_large")

	// In use: 409 with the channel; free: gone.
	ch := chBody("Ringing", everyone)
	ch["id"], ch["sound"] = "ring", "ding"
	b.do("POST", "/admin/api/channels", ch, nil)
	b.golden(b.do("DELETE", "/admin/api/sounds/ding", nil, nil), 409, "sounds-delete-in-use")
	if w := b.do("DELETE", "/admin/api/sounds/hostile", nil, nil); w.Code != 204 {
		t.Errorf("delete: %d", w.Code)
	}
	apiErr(t, b.do("DELETE", "/admin/api/sounds/hostile", nil, nil), 404, "not_found")
}

// A channel a sender marked and deleted can be created again from the admin.
func TestAdminAPIRecreateSenderDeletedChannel(t *testing.T) {
	e, b := catalogEnv(t)
	if c := e.apiAs("terraform", "PUT", "/api/v1/channels/ops", map[string]any{"name": "Ops", "default_level": "active", "max_level": "critical", "audience": everyone}); c != 200 {
		t.Fatal(c)
	}
	if c := e.apiAs("terraform", "DELETE", "/api/v1/channels/ops", nil); c != 200 && c != 204 {
		t.Fatal(c)
	}
	create := chBody("Mine", everyone)
	create["id"] = "ops"
	if w := b.do("POST", "/admin/api/channels", create, nil); w.Code != 201 {
		t.Fatalf("create after the sender deleted it: %d %s", w.Code, w.Body)
	}
	if got, _ := e.st.GetChannel("ops"); got.Name != "Mine" || got.ManagedBy != "" || !got.DeletedAt.IsZero() {
		t.Errorf("channel: %+v", got)
	}
}

// Behaviour 37 (the API half): a marked object is read-only until taken over, on all four kinds.
func TestAdminAPIManagedAndTakeOver(t *testing.T) {
	e, b := catalogEnv(t)
	sender := func(method, path string, body any) {
		t.Helper()
		if c := e.apiAs("terraform", method, path, body); c != 200 {
			t.Fatalf("%s %s: %d", method, path, c)
		}
	}
	sender("PUT", "/api/v1/groups/ops", map[string]any{"members": []string{"alex"}})
	sender("PUT", "/api/v1/channels/ops", map[string]any{"name": "Ops", "default_level": "active", "max_level": "critical", "audience": everyone})
	sender("PUT", "/api/v1/templates/tpl", map[string]any{"version": 1, "body": json.RawMessage(adminTpl)})
	w := e.do("PUT", "/api/v1/sounds/ding", cafBytes(), map[string]string{"Authorization": "Bearer " + e.apiKey, "Content-Type": "audio/x-caf", "X-Hansho-Managed-By": "terraform"})
	if w.Code != 200 {
		t.Fatal(w.Code)
	}

	edits := map[string]func() *httptest.ResponseRecorder{
		"channels": func() *httptest.ResponseRecorder {
			return b.do("PUT", "/admin/api/channels/ops", chBody("Mine", everyone), nil)
		},
		"groups": func() *httptest.ResponseRecorder {
			return b.do("PUT", "/admin/api/groups/ops", map[string]any{"members": []string{"bob"}}, nil)
		},
		"templates": func() *httptest.ResponseRecorder {
			return b.do("PUT", "/admin/api/templates/tpl", map[string]any{"base_version": 1, "body": json.RawMessage(strings.Replace(adminTpl, "headline", "title", 1))}, nil)
		},
		"sounds": func() *httptest.ResponseRecorder { return b.upload("ding", part{"file", "a.caf", cafBytes()}) },
	}
	for table, edit := range edits {
		w := edit()
		apiErr(t, w, 409, "managed")
		if !strings.Contains(w.Body.String(), `"managed_by":"terraform"`) {
			t.Errorf("%s: no managed_by: %s", table, w.Body)
		}
		apiErr(t, b.do("DELETE", "/admin/api/"+table+"/"+map[string]string{"channels": "ops", "groups": "ops", "templates": "tpl", "sounds": "ding"}[table], nil, nil), 409, "managed")
	}
	if c, _ := e.st.GetChannel("ops"); c.Name != "Ops" {
		t.Errorf("the refused edit wrote: %q", c.Name)
	}
	b.golden(b.do("GET", "/admin/api/groups/ops", nil, nil), 200, "groups-managed")
	b.golden(b.do("PUT", "/admin/api/groups/ops", map[string]any{"members": []string{"bob"}}, nil), 409, "groups-put-managed")

	b.golden(b.do("POST", "/admin/api/groups/ops/take-over", nil, nil), 200, "groups-take-over")
	for table, id := range map[string]string{"channels": "ops", "templates": "tpl", "sounds": "ding"} {
		w := b.do("POST", "/admin/api/"+table+"/"+id+"/take-over", nil, nil)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"managed_by":""`) {
			t.Errorf("take over %s: %d %s", table, w.Code, w.Body)
		}
		apiErr(t, b.do("POST", "/admin/api/"+table+"/ghost/take-over", nil, nil), 404, "not_found")
	}
	for table, edit := range edits {
		if w := edit(); w.Code != 200 && w.Code != 201 {
			t.Errorf("%s after take-over: %d %s", table, w.Code, w.Body)
		}
	}
	// A sender write after the take-over marks the object again.
	sender("PUT", "/api/v1/groups/ops", map[string]any{"members": []string{"alex"}})
	apiErr(t, b.do("PUT", "/admin/api/groups/ops", map[string]any{"members": []string{}}, nil), 409, "managed")
	apiErr(t, b.do("DELETE", "/admin/api/groups/ops", nil, nil), 409, "managed")
}

func TestAdminAPIFeeds(t *testing.T) {
	logs := captureLog(t)
	e, b := catalogEnv(t)
	b.do("POST", "/admin/api/templates", map[string]any{"id": "status", "body": json.RawMessage(adminTpl)}, nil)
	b.do("POST", "/admin/api/templates", map[string]any{"id": "ops", "body": json.RawMessage(adminTpl)}, nil)
	alice, bob := e.newDevice("alice-phone"), e.newDevice("bob-phone")
	alice.pair("alice")
	bob.pair("bob")
	e.putFeed("news", map[string]any{"title": "News", "template_id": "status", "data": map[string]any{"secret": "TOPSECRETDATA"}})
	e.putFeed("mine", map[string]any{"external_user_id": "alice", "data": map[string]any{}})

	list := b.golden(b.do("GET", "/admin/api/feeds", nil, nil), 200, "feeds-list")
	if strings.Contains(list.Body.String(), "TOPSECRETDATA") {
		t.Error("the feed data was returned")
	}
	apiErr(t, b.do("GET", "/admin/api/feeds/ghost", nil, nil), 404, "not_found")
	b.golden(b.do("GET", "/admin/api/feeds/mine?external_user_id=alice", nil, nil), 200, "feeds-get-personal")

	override := func(id, query string, body map[string]any) *httptest.ResponseRecorder {
		return b.do("PUT", "/admin/api/feeds/"+id+"/override"+query, body, nil)
	}
	only := map[string]any{"mode": "only", "users": []string{"alice"}, "groups": []string{}}
	before := len(widgetPushes(e))
	w := override("news", "", map[string]any{"title": "Ops news", "template_id": "ops", "audience": only})
	b.golden(w, 200, "feeds-override")
	if strings.Contains(w.Body.String(), "TOPSECRETDATA") {
		t.Error("the override response carries data")
	}
	// Behaviours 39 and 40: the devices see the effective audience and template, with the publisher's updated_at.
	published, _ := e.st.GetFeed("news", "")
	if l := decode[feedListResp](t, bob.request("GET", "/device/v1/feeds", nil)); len(l.Feeds) != 0 {
		t.Errorf("bob sees a feed outside the admin audience: %+v", l)
	}
	if w := bob.request("GET", "/device/v1/feeds/news", nil); w.Code != 403 {
		t.Errorf("bob fetch: %d", w.Code)
	}
	got := decode[struct {
		TemplateID string `json:"template_id"`
		UpdatedAt  int64  `json:"updated_at"`
	}](t, alice.request("GET", "/device/v1/feeds/news", nil))
	if got.TemplateID != "ops" || got.UpdatedAt != published.UpdatedAt.Unix() {
		t.Errorf("alice fetch: %+v", got)
	}
	// Behaviour 43: the reload reaches the devices of the old audience (everyone) and the new one.
	if n := len(widgetPushes(e)) - before; n != 2 {
		t.Errorf("reload reached %d devices, want alice and bob", n)
	}
	// Behaviour 38: a re-publish changes the published values, not the effective ones.
	e.putFeed("news", map[string]any{"title": "Other", "template_id": "status", "audience": map[string]any{"mode": "everyone"}, "data": map[string]any{}})
	b.golden(b.do("GET", "/admin/api/feeds/news", nil, nil), 200, "feeds-get-republished")
	if f, _ := e.st.GetFeed("news", ""); f.EffectiveTitle != "Ops news" || f.Effective.Mode != store.AudienceOnly {
		t.Errorf("effective: %+v", f)
	}
	// Overrides may be partial, and "" is a real value (automatic layout).
	b.golden(override("news", "", map[string]any{"title": nil, "template_id": "", "audience": nil}), 200, "feeds-override-partial")
	// Behaviour 41: three nulls reset to the publisher's values.
	b.golden(override("news", "", map[string]any{"title": nil, "template_id": nil, "audience": nil}), 200, "feeds-override-reset")
	if f, _ := e.st.GetFeed("news", ""); f.AdminTitle != nil || f.AdminTemplateID != nil || f.AdminAudience != nil || f.EffectiveTitle != "Other" {
		t.Errorf("after reset: %+v", f)
	}

	// Behaviour 42 and the field errors.
	b.golden(override("mine", "?external_user_id=alice", map[string]any{"title": nil, "template_id": nil, "audience": only}), 400, "feeds-override-personal")
	if w := override("mine", "?external_user_id=alice", map[string]any{"title": "Mine", "template_id": nil, "audience": nil}); w.Code != 200 {
		t.Errorf("a personal feed title: %d %s", w.Code, w.Body)
	}
	b.golden(override("news", "", map[string]any{"title": strings.Repeat("x", 65), "template_id": "ghost", "audience": map[string]any{"mode": "only", "users": []string{}, "groups": []string{"ghost"}}}), 400, "feeds-override-invalid")
	b.golden(override("news", "", map[string]any{"title": "x"}), 400, "feeds-override-missing-keys")
	apiErr(t, override("ghost", "", map[string]any{"title": nil, "template_id": nil, "audience": nil}), 404, "not_found")
	if !strings.Contains(logs.String(), "admin: feed override saved") || strings.Contains(logs.String(), "TOPSECRETDATA") {
		t.Errorf("log: %s", logs)
	}
}
