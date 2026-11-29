package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/recodive/hansho/hub/internal/store"
)

func (e *env) apiAs(managed, method, path string, body any) int {
	e.t.Helper()
	h := map[string]string{"Authorization": "Bearer " + e.apiKey}
	if managed != "" {
		h["X-Hansho-Managed-By"] = managed
	}
	return e.do(method, path, body, h).Code
}

func (e *env) marks() map[string]string {
	e.t.Helper()
	out := map[string]string{}
	if c, err := e.st.GetChannel("ops"); err == nil {
		out["channel"] = c.ManagedBy
	}
	if t, err := e.st.GetTemplate("tpl"); err == nil {
		out["template"] = t.ManagedBy
	}
	if s, err := e.st.GetSound("ding"); err == nil {
		out["sound"] = s.ManagedBy
	}
	gs, _ := e.st.ListGroups()
	for _, g := range gs {
		out["group"] = g.ManagedBy
	}
	return out
}

// Behaviour 36: a sender write with X-Hansho-Managed-By marks the object, one without clears it; a bad value is a 400.
func TestSenderWritesMarkAndClear(t *testing.T) {
	e := newEnv(t)
	tpl := func(v int) map[string]any { return map[string]any{"version": v, "body": json.RawMessage(goodTemplate)} }
	put := func(managed string, v int) {
		t.Helper()
		h := map[string]string{"Authorization": "Bearer " + e.apiKey}
		if managed != "" {
			h["X-Hansho-Managed-By"] = managed
		}
		for path, body := range map[string]any{
			"/api/v1/channels/ops":  channelBody("Ops", "page", nil),
			"/api/v1/groups/oncall": map[string]any{"members": []string{"a"}},
			"/api/v1/templates/tpl": tpl(v),
		} {
			if w := e.do("PUT", path, body, h); w.Code != 200 {
				t.Fatalf("PUT %s: %d %s", path, w.Code, w.Body)
			}
		}
		h["Content-Type"] = "audio/wav"
		if w := e.do("PUT", "/api/v1/sounds/ding", wavBytes(1), h); w.Code != 200 {
			t.Fatalf("PUT sound: %d %s", w.Code, w.Body)
		}
	}
	all := func(want string) {
		t.Helper()
		got := e.marks()
		if len(got) != 4 {
			t.Fatalf("marks %v", got)
		}
		for k, v := range got {
			if v != want {
				t.Errorf("%s marked %q, want %q", k, v, want)
			}
		}
	}
	put("terraform", 1)
	all("terraform")
	put("", 2)
	all("")
	put("terraform", 3)
	all("terraform")

	// A template PUT must still carry a higher version: a stale one is 409 and marks nothing.
	put("", 4)
	if c := e.apiAs("terraform", "PUT", "/api/v1/templates/tpl", map[string]any{"version": 4, "body": json.RawMessage(goodTemplate)}); c != 409 {
		t.Fatalf("same version: %d", c)
	}
	if got := e.marks()["template"]; got != "" {
		t.Fatalf("a refused PUT marked the template: %q", got)
	}

	// A bad value is a 400 naming the header, and nothing is written.
	for _, bad := range []string{"Terraform", "1x", "a b", strings.Repeat("a", 33)} {
		w := e.do("PUT", "/api/v1/channels/ops", channelBody("Other", "page", nil),
			map[string]string{"Authorization": "Bearer " + e.apiKey, "X-Hansho-Managed-By": bad})
		if w.Code != 400 || !strings.Contains(w.Body.String(), "X-Hansho-Managed-By") {
			t.Errorf("%q: %d %s", bad, w.Code, w.Body)
		}
	}
	if c, _ := e.st.GetChannel("ops"); c.Name != "Ops" {
		t.Errorf("a refused PUT wrote the channel: %q", c.Name)
	}

	// DELETE does not care about the header, and does not touch the mark.
	put("terraform", 5)
	if c := e.apiAs("whatever", "DELETE", "/api/v1/channels/ops", nil); c != 204 {
		t.Fatalf("delete: %d", c)
	}
	if c, _ := e.st.GetChannel("ops"); c.ManagedBy != "terraform" {
		t.Errorf("delete changed the mark: %q", c.ManagedBy)
	}
}

// Behaviours 38, 39, 40 and 41: an admin override survives a publish, and the device routes use the effective values.
func TestFeedOverrideReachesDevices(t *testing.T) {
	e := newFeedEnv(t)
	if w := e.api("PUT", "/api/v1/templates/other", map[string]any{"version": 1, "body": json.RawMessage(goodTemplate)}); w.Code != 200 {
		t.Fatalf("%d", w.Code)
	}
	alice, bob := e.newDevice("alice-phone"), e.newDevice("bob-phone")
	alice.pair("alice")
	bob.pair("bob")
	e.putFeed("news", map[string]any{"title": "News", "template_id": "status", "data": map[string]any{}})

	title, tpl := "Ops news", "other"
	if ok, err := e.st.SetFeedOverride("news", "", &title, &tpl, &store.Audience{Mode: store.AudienceOnly, Users: []string{"alice"}}); err != nil || !ok {
		t.Fatalf("override: %v %v", ok, err)
	}
	// A re-publish changes the published values, not what applies.
	e.putFeed("news", map[string]any{"title": "Other", "template_id": "status", "audience": map[string]any{"mode": "everyone"}, "data": map[string]any{"a": 1}})
	f, _ := e.st.GetFeed("news", "")
	if f.Title != "Other" || f.EffectiveTitle != "Ops news" || f.EffectiveTemplateID != "other" || f.Effective.Mode != store.AudienceOnly {
		t.Fatalf("feed %+v", f)
	}

	list := func(d *testDevice) feedListResp {
		w := d.request("GET", "/device/v1/feeds", nil)
		return decode[feedListResp](t, w)
	}
	if l := list(alice); len(l.Feeds) != 1 || l.Feeds[0].Title != "Ops news" {
		t.Fatalf("alice: %+v", l)
	}
	if l := list(bob); len(l.Feeds) != 0 {
		t.Fatalf("bob sees a feed outside its audience: %+v", l)
	}
	if w := bob.request("GET", "/device/v1/feeds/news", nil); w.Code != 403 {
		t.Fatalf("bob fetch: %d", w.Code)
	}
	w := alice.request("GET", "/device/v1/feeds/news", nil)
	got := decode[struct {
		TemplateID string `json:"template_id"`
		UpdatedAt  int64  `json:"updated_at"`
	}](t, w)
	if w.Code != 200 || got.TemplateID != "other" || got.UpdatedAt != f.UpdatedAt.Unix() {
		t.Fatalf("alice fetch: %d %s", w.Code, w.Body)
	}
	// The sender API keeps reporting the published values.
	if w := e.api("GET", "/api/v1/feeds/news", nil); !strings.Contains(w.Body.String(), `"title":"Other"`) {
		t.Fatalf("sender view: %s", w.Body)
	}

	// Behaviour 41: a reset restores the published values.
	e.st.SetFeedOverride("news", "", nil, nil, nil)
	if l := list(bob); len(l.Feeds) != 1 || l.Feeds[0].Title != "Other" {
		t.Fatalf("after reset bob sees %+v", l)
	}
}
