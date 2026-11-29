package store

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func marked(t *testing.T, st *Store) {
	t.Helper()
	by := By{ManagedBy: "terraform"}
	if err := st.UpsertChannel(Channel{ID: "ops", Name: "Ops", DefaultLevel: "active", MaxLevel: "page"}, by); err != nil {
		t.Fatal(err)
	}
	if err := st.PutGroup("oncall", []string{"alice"}, by); err != nil {
		t.Fatal(err)
	}
	if err := st.PutTemplate("tpl", 1, []byte("{}"), by); err != nil {
		t.Fatal(err)
	}
	if err := st.PutSound(Sound{ID: "ding", Filename: "ding.wav", ContentType: "audio/wav", Data: []byte("x"), SHA256: "h"}, by); err != nil {
		t.Fatal(err)
	}
}

// Behaviour 37: the guard is in the store. Every admin write and delete on a marked row is refused and changes nothing.
func TestAdminWritesRefusedOnMarkedRows(t *testing.T) {
	st := openTest(t)
	marked(t, st)
	for name, err := range map[string]error{
		"channel":  st.UpsertChannel(Channel{ID: "ops", Name: "Changed", DefaultLevel: "active", MaxLevel: "page"}, ByAdmin),
		"group":    st.PutGroup("oncall", []string{"mallory"}, ByAdmin),
		"template": st.PutTemplate("tpl", 2, []byte("{}"), ByAdmin),
		"sound":    st.PutSound(Sound{ID: "ding", Filename: "x", ContentType: "audio/wav", Data: []byte("y"), SHA256: "z"}, ByAdmin),
	} {
		if !errors.Is(err, ErrManaged) {
			t.Errorf("%s write: %v", name, err)
		}
	}
	for name, del := range map[string]func() (bool, error){
		"channel":  func() (bool, error) { return st.DeleteChannel("ops", t0, ByAdmin) },
		"group":    func() (bool, error) { return st.DeleteGroup("oncall", ByAdmin) },
		"template": func() (bool, error) { return st.DeleteTemplate("tpl", ByAdmin) },
		"sound":    func() (bool, error) { return st.DeleteSound("ding", ByAdmin) },
	} {
		if ok, err := del(); ok || !errors.Is(err, ErrManaged) {
			t.Errorf("%s delete: %v %v", name, ok, err)
		}
	}
	if c, _ := st.GetChannel("ops"); c.Name != "Ops" || c.ManagedBy != "terraform" || !c.DeletedAt.IsZero() {
		t.Errorf("channel changed: %+v", c)
	}
	if m, _ := st.GetGroup("oncall"); len(m) != 1 || m[0] != "alice" {
		t.Errorf("group members changed: %v", m)
	}
	if tp, _ := st.GetTemplate("tpl"); tp.Version != 1 || tp.ManagedBy != "terraform" {
		t.Errorf("template changed: %+v", tp)
	}
	if s, _ := st.GetSound("ding"); s.SHA256 != "h" || s.ManagedBy != "terraform" {
		t.Errorf("sound changed: %+v", s)
	}

	// Take-over, after which the admin may write, which leaves the object unmarked; a sender write marks it again.
	for _, table := range []string{"channels", "groups", "templates", "sounds"} {
		if ok, err := st.ClearManagedBy(table, map[string]string{"channels": "ops", "groups": "oncall", "templates": "tpl", "sounds": "ding"}[table]); err != nil || !ok {
			t.Fatalf("take over %s: %v %v", table, ok, err)
		}
	}
	if err := st.PutTemplate("tpl", 2, []byte("{}"), ByAdmin); err != nil {
		t.Fatal(err)
	}
	if err := st.PutTemplate("tpl", 2, []byte("{}"), ByAdmin); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("stale version: %v", err)
	}
	if err := st.UpsertChannel(Channel{ID: "ops", Name: "Mine", DefaultLevel: "active", MaxLevel: "page"}, ByAdmin); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertChannel(Channel{ID: "ops", Name: "Theirs", DefaultLevel: "active", MaxLevel: "page"}, By{ManagedBy: "terraform"}); err != nil {
		t.Fatal(err)
	}
	if c, _ := st.GetChannel("ops"); c.ManagedBy != "terraform" || c.Name != "Theirs" {
		t.Errorf("sender write after take-over: %+v", c)
	}
	if ok, err := st.ClearManagedBy("sounds", "nope"); ok || err != nil {
		t.Errorf("missing object: %v %v", ok, err)
	}
	st.DeleteChannel("ops", t0, By{})
	if ok, _ := st.ClearManagedBy("channels", "ops"); ok {
		t.Error("a deleted channel counts as missing")
	}
}

// A channel a sender marked and then deleted is free for the admin to create again, and the mark goes.
func TestAdminRecreatesSenderDeletedChannel(t *testing.T) {
	st := openTest(t)
	marked(t, st)
	if ok, err := st.DeleteChannel("ops", t0, By{ManagedBy: "terraform"}); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if err := st.UpsertChannel(Channel{ID: "ops", Name: "Mine", DefaultLevel: "active", MaxLevel: "page"}, ByAdmin); err != nil {
		t.Fatal(err)
	}
	c, _ := st.GetChannel("ops")
	if c.Name != "Mine" || c.ManagedBy != "" || !c.DeletedAt.IsZero() {
		t.Errorf("recreated channel: %+v", c)
	}
	// A live marked channel is still refused.
	if err := st.UpsertChannel(Channel{ID: "ops", Name: "Theirs", DefaultLevel: "active", MaxLevel: "page"}, By{ManagedBy: "terraform"}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertChannel(Channel{ID: "ops", Name: "X", DefaultLevel: "active", MaxLevel: "page"}, ByAdmin); !errors.Is(err, ErrManaged) {
		t.Errorf("live marked channel: %v", err)
	}
}

func TestClearManagedByUnknownTablePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()
	openTest(t).ClearManagedBy("messages", "x")
}

// Delete does not touch the mark; a missing row is not "managed".
func TestAdminDeleteOfUnmarkedAndMissing(t *testing.T) {
	st := openTest(t)
	if ok, err := st.DeleteGroup("none", ByAdmin); ok || err != nil {
		t.Fatalf("missing: %v %v", ok, err)
	}
	st.PutGroup("g", nil, By{})
	if ok, err := st.DeleteGroup("g", ByAdmin); !ok || err != nil {
		t.Fatalf("unmarked: %v %v", ok, err)
	}
}

// The admin's template delete also refuses while a feed names the template, published or as an override; the sender's
// does not look at feeds.
func TestTemplateInUseByFeeds(t *testing.T) {
	st := openTest(t)
	for _, id := range []string{"a", "b", "c"} {
		st.PutTemplate(id, 1, []byte("{}"), By{})
	}
	st.UpsertFeed(Feed{ID: "f1", TemplateID: "a", DataJSON: "{}", UpdatedAt: t0})
	st.UpsertFeed(Feed{ID: "f2", TemplateID: "c", Title: "Two", DataJSON: "{}", UpdatedAt: t0})
	over := "b"
	st.SetFeedOverride("f2", "", nil, &over, nil)
	for _, id := range []string{"a", "b"} {
		if ok, err := st.DeleteTemplate(id, ByAdmin); ok || !errors.Is(err, ErrInUse) {
			t.Errorf("admin delete %s: %v %v", id, ok, err)
		}
	}
	_, feeds, err := st.TemplateUses("b")
	if err != nil || len(feeds) != 1 || feeds[0].ID != "f2" || feeds[0].Title != "Two" {
		t.Errorf("uses of b: %+v %v", feeds, err)
	}
	if ok, err := st.DeleteTemplate("a", By{}); !ok || err != nil {
		t.Errorf("sender delete: %v %v", ok, err)
	}
}

// Overrides: effective values, a publish cannot undo them, and a reset restores the published ones.
func TestFeedOverrides(t *testing.T) {
	st := openTest(t)
	pub := func(title string) {
		t.Helper()
		if err := st.UpsertFeed(Feed{ID: "f", TemplateID: "t1", Title: title, Audience: &Audience{Mode: AudienceEveryone}, DataJSON: "{}", UpdatedAt: t0}); err != nil {
			t.Fatal(err)
		}
	}
	pub("Published")
	empty := ""
	aud := Audience{Mode: AudienceOnly, Users: []string{"alice"}}
	if ok, err := st.SetFeedOverride("f", "", &empty, &empty, &aud); !ok || err != nil {
		t.Fatal(ok, err)
	}
	pub("Changed")
	f, _ := st.GetFeed("f", "")
	if f.Title != "Changed" || f.AdminTitle == nil || f.EffectiveTitle != "" || f.EffectiveTemplateID != "" || f.TemplateID != "t1" ||
		f.Effective.Mode != AudienceOnly || f.AdminAudience == nil || !f.UpdatedAt.Equal(t0) {
		t.Fatalf("%+v", f)
	}
	l, _ := st.ListFeedsForUser("bob")
	if len(l) != 1 || l[0].Title != "" || l[0].Audience.Mode != AudienceOnly {
		t.Fatalf("%+v", l)
	}
	if ok, _ := st.SetFeedOverride("nope", "", nil, nil, nil); ok {
		t.Fatal("missing feed")
	}
	st.SetFeedOverride("f", "", nil, nil, nil)
	f, _ = st.GetFeed("f", "")
	if f.AdminTitle != nil || f.AdminAudience != nil || f.EffectiveTitle != "Changed" || f.EffectiveTemplateID != "t1" || f.Effective.Mode != AudienceEveryone {
		t.Fatalf("after reset %+v", f)
	}
}

// One expression decides a feed's audience (the device listing used to have its own).
func TestFeedsHaveOneAudienceExpression(t *testing.T) {
	src, err := os.ReadFile("feeds.go")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(src), "COALESCE(f.admin_audience_json"); n != 1 {
		t.Errorf("%d audience expressions", n)
	}
	if strings.Contains(string(src), "COALESCE(f.audience_json") {
		t.Error("a second audience COALESCE")
	}
}

// A read by a named sender marks an unmarked object (Terraform's refresh locks what it tracks); a mark already set stays.
func TestAdoptManagedBy(t *testing.T) {
	st := openTest(t)
	if err := st.UpsertChannel(Channel{ID: "ops", Name: "Ops", DefaultLevel: "active", MaxLevel: "page"}, By{}); err != nil {
		t.Fatal(err)
	}
	if err := st.AdoptManagedBy("channels", "ops", "terraform"); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertChannel(Channel{ID: "ops", Name: "Edit", DefaultLevel: "active", MaxLevel: "page"}, ByAdmin); !errors.Is(err, ErrManaged) {
		t.Fatalf("admin write after adopt: %v", err)
	}
	if err := st.AdoptManagedBy("channels", "ops", "other"); err != nil {
		t.Fatal(err)
	}
	c, _ := st.GetChannel("ops")
	if c.ManagedBy != "terraform" {
		t.Errorf("mark = %q, want terraform kept", c.ManagedBy)
	}
}
