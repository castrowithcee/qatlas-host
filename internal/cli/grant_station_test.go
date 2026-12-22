package cli

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/grants"
)

// Grants of control stations in the grant commands. The station ids and fingerprints are made up.

var stationGrantKey = "SHA256:" + strings.Repeat("k", 43)

// storeStationGrant writes the grant as a service that knew the station would have; no key file of a station exists in a
// test, so the grant counts as not coupled.
func storeStationGrant(t *testing.T, e *repoEnv, g control.Grant) control.Grant {
	t.Helper()
	store, err := grants.Open(e.state)
	if err != nil {
		t.Fatal(err)
	}
	g.CreatedAt = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	stored, _, err := store.Upsert(g)
	if err != nil {
		t.Fatal(err)
	}
	return stored
}

func TestGrantAddForAControlStationRefusesWhatDoesNotFit(t *testing.T) {
	startGrantService(t)
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"a key without a station", []string{"demo-admin", "stack.restart", "demo-stack", "--key", stationGrantKey}, "for a control station"},
		{"all stacks without a station", []string{"--all-stacks"}, "for a control station"},
		{"a station without a key", []string{"--station", "lab", "stack.restart", "demo-stack"}, "needs --station and --key"},
		{"a user and a station", []string{"--station", "lab", "--key", stationGrantKey, "demo-admin", "stack.restart", "demo-stack"}, "an action and a stack"},
		{"all stacks with a stack", []string{"--station", "lab", "--key", stationGrantKey, "--all-stacks", "stack.restart", "demo-stack"}, "no action and no stack"},
		{"a key of another form", []string{"--station", "lab", "--key", "nonsense", "stack.restart", "demo-stack"}, "fingerprint"},
		{"an unknown station", []string{"--station", "lab", "--key", stationGrantKey, "stack.restart", "demo-stack"}, "no single control station"},
		{"all stacks of the system engine", []string{"--station", "lab", "--key", stationGrantKey, "--all-stacks"}, "permission group stacks"},
	} {
		code, out, stderr := run(t, append([]string{"grant", "add", "--confirm"}, tc.args...)...)
		if code == 0 || out != "" || !strings.Contains(stderr, tc.want) {
			t.Errorf("%s: %d %q %q", tc.name, code, out, stderr)
		}
	}
	if code, _, stderr := run(t, "grant", "add", "--station", "lab", "--key", stationGrantKey, "stack.restart", "demo-stack", "--agent", "--yes"); code == 0 {
		t.Fatalf("an agent added a grant: %q", stderr)
	}
	if rows := grantRows(t); len(rows) != 0 {
		t.Fatalf("a refusal stored %v", rows)
	}
}

func TestGrantListShowsUsersAndControlStationsTogetherAndRemovesByID(t *testing.T) {
	e := startGrantService(t)
	if code, _, stderr := run(t, "grant", "add", "demo-admin", "stack.restart", "plain-stack", "--confirm"); code != 0 {
		t.Fatalf("add: %d %s", code, stderr)
	}
	held := storeStationGrant(t, e, control.Grant{Station: "lab", Key: stationGrantKey, Action: control.GrantActionUpdateRun, Stack: "plain-stack"})
	storeStationGrant(t, e, control.Grant{Station: "desk", Key: stationGrantKey, Action: control.GrantActionStackRestart, Stack: "demo-stack"})

	checkMixedGrantList(t, held.ID)

	code, out, stderr := run(t, "grant", "remove", held.ID)
	if code != 2 || out != "" || !strings.Contains(stderr, "control station lab may no longer take the action update.run") || !strings.Contains(stderr, "without an approval") {
		t.Fatalf("remove plan: %d %q", code, stderr)
	}
	code, out, stderr = run(t, "grant", "remove", held.ID, "--confirm", "--output", "json")
	if removed := objectOf(t, out); code != 0 || removed["holder"] != "control station lab" || removed["removed"] != true {
		t.Fatalf("remove: %d %q %s", code, out, stderr)
	}
}

// checkMixedGrantList expects a user and two control stations in the list, one of them lab with the grant id.
func checkMixedGrantList(t *testing.T, id string) {
	t.Helper()
	rows := grantRows(t)
	holders := map[any]map[string]any{}
	for _, r := range rows {
		holders[r["holder"]] = r
	}
	lab := holders["control station lab"]
	if len(rows) != 3 || lab == nil || holders["control station desk"] == nil || holders["user demo-admin"] == nil {
		t.Fatalf("list = %v", rows)
	}
	if lab["uid"] != nil || lab["user"] != nil || lab["station"] != "lab" || lab["state"] != control.GrantNotCoupled {
		t.Fatalf("a control station reads as a user: %v", lab)
	}
	if rows := grantRows(t, "--station", "lab"); len(rows) != 1 || rows[0]["id"] != id {
		t.Fatalf("filter by station = %v", rows)
	}
	if code, out, _ := run(t, "grant", "list"); code != 0 || !strings.Contains(out, "control station lab") || strings.Contains(out, "root") {
		t.Fatalf("table: %d %q", code, out)
	}
}

func TestGrantPlanAndRowOfAControlStation(t *testing.T) {
	var b bytes.Buffer
	showGrantPlan(&b, "rootless:demo", control.GrantAddResult{Grant: control.Grant{Station: "lab", Key: stationGrantKey, AllStacks: true}})
	for _, want := range []string{"control station lab", stationGrantKey, "every action", "every stack of the engine rootless:demo", "without an approval", "commits and pushes"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("plan lacks %q:\n%s", want, b.String())
		}
	}
	if strings.Contains(b.String(), "backup:") {
		t.Errorf("a plan for all stacks tells of one stack:\n%s", b.String())
	}
	b.Reset()
	showGrantPlan(&b, "system", control.GrantAddResult{Grant: control.Grant{Station: "lab", Key: stationGrantKey, Action: control.GrantActionStackRestart, Stack: "plain-stack"},
		Settings: true, Backup: true})
	if got := b.String(); !strings.Contains(got, "backup: set up") || !strings.Contains(got, "check: not set up") || strings.Contains(got, "uid") {
		t.Errorf("plan:\n%s", got)
	}
	row := grantRow(control.GrantInfo{Grant: control.Grant{Station: "lab", Key: stationGrantKey, AllStacks: true}, Invalid: control.GrantKeyChanged})
	if row["holder"] != "control station lab" || row["action"] != "all actions" || row["stack"] != "all stacks" || row["state"] != "key-changed" || row["uid"] != nil {
		t.Errorf("row = %v", row)
	}
}
