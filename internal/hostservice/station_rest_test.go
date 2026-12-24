package hostservice

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
	"github.com/castrowithcee/qatlas-host/internal/stationrun"
)

// assignedBy gives the layer role the profile text as the order of station does.
func assignedBy(t *testing.T, dir, station, text string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{profile.LayerRole.File(): []byte(text), profile.LayerRole.OriginFile(): profile.Origin{Station: station}.Encode()} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o640); err != nil {
			t.Fatal(err)
		}
	}
}

// profileRun records a finished order of station for text that left waiting changes.
func (h *orderHost) profileRun(number, station, text string, waiting int) {
	h.t.Helper()
	args := control.StationProfileOrderArgs("role", text)
	c, err := h.Records.Claim(stationorder.Order{Number: number, Station: station, Action: "profile.receive", Expires: time.Now().Add(time.Minute).Unix()}, args, 0)
	if err != nil {
		h.t.Fatal(err)
	}
	c.Rec.Profile = &stationrun.ProfileRun{StationProfileRun: control.StationProfileRun{Waiting: waiting}}
	if err := h.Records.Finish(c, control.StationOrderDone, "", ""); err != nil {
		h.t.Fatal(err)
	}
}

func listProposals(t *testing.T, e env, id string) []control.StationProposal {
	t.Helper()
	var res control.StationProposalsResult
	if err := ask(context.Background(), e.endpoint, id, control.StationProposalsCommand, nil, &res); err != nil {
		t.Fatal(err)
	}
	return res.Proposals
}

func TestTheWaitingChangesOfAProfileBecomeOneProposal(t *testing.T) {
	h, layers, state := newOrderHost(t), filepath.Join(t.TempDir(), "profile"), t.TempDir()
	tweak := func(c *Config) { c.profileDir, c.StateDir = layers, state }
	first, second := "00000000000000000000000000000001", "00000000000000000000000000000002"
	assignedBy(t, layers, "office", offeredProfile)
	h.profileRun(first, "office", offeredProfile, 2)
	e := h.serve(&fakeSender{}, tweak)
	allReported(t, h)
	got := listProposals(t, e, "office")
	if len(got) != 1 || got[0].Profile == nil || !got[0].Profile.Rest || got[0].State != control.ProposalOpen {
		t.Fatalf("proposals %+v", got)
	}
	var order control.StationOrderResult
	if err := ask(context.Background(), e.endpoint, "office", control.StationOrderStatusCommand, control.StationOrderStatusArgs{Number: first}, &order); err != nil {
		t.Fatal(err)
	}
	var orders control.StationOrdersResult
	if err := ask(context.Background(), e.endpoint, "office", control.StationOrdersCommand, nil, &orders); err != nil {
		t.Fatal(err)
	}
	if order.Profile == nil || order.Profile.Proposal != got[0].ID || orders.Orders[0].Profile.Proposal != got[0].ID {
		t.Fatalf("order %+v, list %+v", order.Profile, orders.Orders)
	}

	forgetTold(t, h, first)
	e = h.serve(&fakeSender{}, tweak)
	allReported(t, h)
	if again := listProposals(t, e, "office"); len(again) != 1 || again[0].ID != got[0].ID {
		t.Fatalf("after a restart %+v", again)
	}

	// The next order replaces the open rest of the layer.
	next := offeredProfile + "# next\n"
	assignedBy(t, layers, "office", next)
	h.profileRun(second, "office", next, 1)
	e = h.serve(&fakeSender{}, tweak)
	allReported(t, h)
	got = listProposals(t, e, "office")
	if len(got) != 2 || slices.IndexFunc(got, openProposal) < 0 || openProposal(got[0]) == openProposal(got[1]) {
		t.Fatalf("after the next order %+v", got)
	}
}

func openProposal(p control.StationProposal) bool { return p.State == control.ProposalOpen }

// forgetTold makes the record of number one of a service that stopped before the runner knew of its outcome.
func forgetTold(t *testing.T, h *orderHost, number string) {
	t.Helper()
	path := filepath.Join(h.Records.Dir, number+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.NewReplacer(`,"logged":true`, "", `,"reported":true`, "").Replace(string(data))), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestNoRestWithoutWaitingChangesOrTheAssignedProfile(t *testing.T) {
	h, layers := newOrderHost(t), filepath.Join(t.TempDir(), "profile")
	assignedBy(t, layers, "lab", offeredProfile)
	h.profileRun("00000000000000000000000000000001", "lab", offeredProfile, 0)
	h.profileRun("00000000000000000000000000000002", "lab", offeredProfile+"# other\n", 1)
	h.profileRun("00000000000000000000000000000003", "office", offeredProfile, 1)
	e := h.serve(&fakeSender{}, func(c *Config) { c.profileDir = layers })
	allReported(t, h)
	for _, id := range []string{"lab", "office"} {
		if got := listProposals(t, e, id); len(got) != 0 {
			t.Errorf("%s: %+v", id, got)
		}
	}
}

func TestAStationCannotMarkARestAndAFullStoreEndsTheRun(t *testing.T) {
	h, layers, state := newOrderHost(t), filepath.Join(t.TempDir(), "profile"), t.TempDir()
	tweak := func(c *Config) { c.profileDir, c.StateDir = layers, state }
	e := h.serve(&fakeSender{}, tweak)
	p := proposing{env: e, peer: &h.peer}
	marked := map[string]any{"layer": "role", "profile": offeredProfile, "order": "00000000000000000000000000000001"}
	if _, err := p.profile("office", marked); err == nil {
		t.Fatal("a station marked a rest")
	}
	for range control.ProposalMaxOpen {
		if _, err := p.profile("office", control.StationProfileArgs{Layer: "role", Profile: offeredProfile}); err != nil {
			t.Fatal(err)
		}
	}
	assignedBy(t, layers, "office", offeredProfile)
	h.profileRun("00000000000000000000000000000001", "office", offeredProfile, 1)
	// The next start looks at the open outcomes.
	e = h.serve(&fakeSender{}, tweak)
	allReported(t, h)
	if got := listProposals(t, e, "office"); len(got) != control.ProposalMaxOpen || got[0].Profile.Rest {
		t.Fatalf("%d proposals %+v", len(got), got[0])
	}
}
