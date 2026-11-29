package delivery

import (
	"testing"
	"time"

	"github.com/recodive/hansho/hub/internal/store"
)

func TestSeriesCollapseAndPlaintext(t *testing.T) {
	f := newFixture(t)
	f.pairing("p1", "alice", "phone")
	a := f.enqueue("alice", "active", func(in *EnqueueInput) { in.SeriesID = "deploy-42" }).Message
	f.clk.Advance(time.Minute)
	b := f.enqueue("alice", "active", func(in *EnqueueInput) { in.SeriesID = "deploy-42" }).Message
	if a.CollapseID == "" || a.CollapseID != b.CollapseID || len(a.CollapseID) > 64 || a.SeriesID != "deploy-42" {
		t.Fatalf("collapse %q %q series %q", a.CollapseID, b.CollapseID, a.SeriesID)
	}
	if other := SeriesCollapseID("other", "deploy-42"); other == a.CollapseID {
		t.Fatal("collapse id must depend on the channel")
	}
	f.run()
	pushes := f.relay.Pushes()
	if len(pushes) != 2 || pushes[0].CollapseID != a.CollapseID {
		t.Fatalf("pushes %+v", pushes)
	}
	_, pt := f.openPush(pushes[1], "p1")
	if pt.SeriesID != "deploy-42" || pt.SentAt != t0.Add(time.Minute).Unix() {
		t.Fatalf("plaintext %+v", pt)
	}
	if plain := f.enqueue("alice", "active").Message; plain.SeriesID != "" || plain.CollapseID != "" {
		t.Fatalf("a message without a series changed: %+v", plain)
	}
}

func TestNewerSeriesMessageEndsEarlierPage(t *testing.T) {
	f := newFixture(t)
	f.pairing("p1", "alice", "phone")
	inSeries := func(in *EnqueueInput) { in.SeriesID = "db-1" }
	old := page(f, "alice", inSeries)
	other := page(f, "alice", func(in *EnqueueInput) { in.SeriesID = "db-2" })
	f.run()
	if f.msg(old.ID).Status != store.MsgPaging {
		t.Fatalf("not paging: %+v", f.msg(old.ID))
	}
	f.clk.Advance(time.Second)
	fresh := f.enqueue("alice", "active", inSeries).Message
	if got := f.msg(old.ID); got.Status != store.MsgExpired {
		t.Fatalf("earlier page of the series: %+v", got)
	}
	if got := f.msg(other.ID); got.Status != store.MsgPaging {
		t.Fatalf("page of another series: %+v", got)
	}
	if got := f.msg(fresh.ID); got.Status == store.MsgExpired {
		t.Fatalf("the new message was ended: %+v", got)
	}
}
