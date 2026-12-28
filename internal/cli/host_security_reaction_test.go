package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/breakin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

func useReactionSetting(t *testing.T, s breakin.Setting) {
	t.Helper()
	old := readReactionSetting
	t.Cleanup(func() { readReactionSetting = old })
	readReactionSetting = func() (breakin.Setting, error) { return s, nil }
}

func TestReactionOnSaysWhatRunsThenAndTakesTheTime(t *testing.T) {
	newChangeFixture(t, 0)
	changeEnv.registry = hostchange.Default
	useReactionSetting(t, breakin.Setting{BlockTime: 3 * time.Hour})
	for _, c := range []struct {
		args []string
		want string
	}{{nil, "3 hours"}, {[]string{"--duration", "90m"}, "90 minutes"}} {
		// Without --confirm and a person it only shows the plan.
		_, _, stderr := run(t, append([]string{"host", "security", "reaction", "on"}, c.args...)...)
		for _, text := range []string{c.want, "ends exactly this login", "at once and without asking", "lock out an administrator too"} {
			if !strings.Contains(strings.Join(strings.Fields(stderr), " "), text) {
				t.Errorf("%q: no %q in %q", c.args, text, stderr)
			}
		}
	}
	for _, bad := range []string{"25h", "soon", "-1h"} {
		if code, _, stderr := run(t, "host", "security", "reaction", "on", "--duration="+bad, "--confirm"); code != 2 || !strings.Contains(stderr, "24h") {
			t.Errorf("%s: code %d, stderr %q", bad, code, stderr)
		}
	}
	newChangeFixture(t, 1000)
	for _, verb := range []string{"on", "off"} {
		if code, _, stderr := run(t, "host", "security", "reaction", verb, "--confirm"); code == 0 || !strings.Contains(stderr, "root") {
			t.Errorf("%s without root: code %d, stderr %q", verb, code, stderr)
		}
	}
}

func TestReactionShowNamesTheSwitchAndTheTime(t *testing.T) {
	useHostFixture(t, 1000)
	useReactionSetting(t, breakin.Setting{On: true, BlockTime: 2 * time.Hour})
	code, out, stderr := run(t, "host", "security", "reaction", "show", "--output", "json")
	if got := decode(t, out); code != 0 || got["reaction"] != "on" || fmt.Sprint(got["block_seconds"]) != "7200" {
		t.Fatalf("code %d, %v, stderr %q", code, got, stderr)
	}
}

func TestHostSecurityShowListsWhatWasDoneByItself(t *testing.T) {
	useHostFixture(t, 0)
	startFakeService(t, fakeHandlers{})
	startFakeHostService(t, fakeHandlers{control.HostSecurityCommand: func(json.RawMessage) any {
		return control.HostSecurityResult{Suspicions: []control.HostSuspicion{{ID: 3, User: "demo", Address: "192.0.2.7", Reason: "12 failed logins",
			Reactions: []control.HostReaction{{Action: "address.block", Args: []string{"192.0.2.7", "3600s"}, JournalID: "20300102T030405.000000Z-000001", Until: time.Unix(1893553445, 0)}}}}}
	}})
	_, stdout, _ := run(t, "host", "security", "show", "--output", "json")
	rows := rowsOf(t, stdout)
	if len(rows) != 2 || rows[1]["kind"] != "reaction" || !strings.Contains(toText(rows[1]["detail"]), "until 2030-01-02T03:04:05Z; sudo qhost host undo 20300102T030405.000000Z-000001") {
		t.Fatalf("rows = %v", rows)
	}
}

func TestBreakInReactionNeedsRootAndTheConnectionOfItsSocket(t *testing.T) {
	code, _, errOut := run(t, "break-in-reaction")
	if want := map[bool]string{true: "connection of its socket", false: "needs root"}[os.Geteuid() == 0]; code == 0 || !strings.Contains(errOut, want) {
		t.Errorf("code %d, stderr %q", code, errOut)
	}
}

// No order reaches another action, and nobody is behind the changes.
func TestBreakInReactionKnowsItsTwoActionsOnly(t *testing.T) {
	r, err := newBreakInReaction(nil)
	if err != nil {
		t.Fatal(err)
	}
	changes := r.Changes(nil)
	if got := changes.Registry.IDs(); !slices.Equal(got, []string{hostchange.ActionAddressBlock, hostchange.ActionSessionEnd}) || !changes.Automatic || changes.SudoUID != 0 {
		t.Errorf("actions %v, runner %+v", got, changes)
	}
}
