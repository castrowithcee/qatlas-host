package hostchange

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"
)

const (
	attacker   = "198.51.100.66"
	setBantime = "fail2ban-client set qhost-block bantime "
	setBan     = "fail2ban-client set qhost-block banip "
	setUnban   = "fail2ban-client set qhost-block unbanip "
	jailAgain  = "fail2ban-client reload --restart --if-exists qhost-block"
)

func block(t *testing.T, r *Runner, args ...string) Entry {
	t.Helper()
	res, err := r.Apply(t.Context(), ActionAddressBlock, args, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || !res.Entry.Reversible {
		t.Fatalf("%s: %+v %v", args, res.Entry, err)
	}
	return res.Entry
}

func undo(t *testing.T, r *Runner, id string) {
	t.Helper()
	if res, err := r.Undo(t.Context(), id); err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("undo: %+v %v", res.Entry, err)
	}
}

func refusedBlock(t *testing.T, r *Runner, want string, args ...string) {
	t.Helper()
	_, err := r.Apply(t.Context(), ActionAddressBlock, args, nil)
	if _, refused := isRefusal(err); !refused || !strings.Contains(err.Error(), want) {
		t.Fatalf("%s: %v, want a refusal with %q", args, err, want)
	}
}

func TestBlockThroughFail2banHoldsItsOwnTimeAndUndoTakesTheJailAway(t *testing.T) {
	w, r := newBlockWorld(t)
	first := block(t, r, "2001:DB8:0::66")
	sameList(t, "journaled", first.Commands, []string{
		"[builtin] file-write " + w.root + blockActionPath + " < <content>", "[builtin] file-write " + w.root + blockJailPath + " < <content>",
		jailAgain, setUnban + "2001:db8::66", setBantime + "86400", setBan + "2001:db8::66", jailAgain})
	// A shorter block must not take the time of the first one, nor a restart of fail2ban change any.
	second := block(t, r, "::ffff:"+attacker, "1h")
	sameList(t, "the jail is there", second.Commands, []string{setUnban + attacker, setBantime + "3600", setBan + attacker, jailAgain})
	const both = attacker + " 3600/3600, 2001:db8::66 86400/86400"
	if got := w.blocks(); got != both {
		t.Fatalf("blocks %s", got)
	}
	undo(t, r, first.ID)
	if _, err := os.Stat(w.root + blockJailPath); w.blocks() != attacker+" 3600/3600" || err != nil {
		t.Fatalf("blocks %s, %v", w.blocks(), err)
	}
	undo(t, r, second.ID)
	if w.blocks() != "" {
		t.Fatalf("blocks %s", w.blocks())
	}

	w, r = newBlockWorld(t)
	undo(t, r, block(t, r, attacker).ID)
	if _, err := os.Stat(w.root + blockJailPath); w.loaded || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the jail stays: %v %v", w.loaded, err)
	}
}

func TestAnEarlierBlockIsNeverShortenedAndComesBack(t *testing.T) {
	w, r := newBlockWorld(t)
	w.has(attacker, 48*time.Hour, time.Hour)
	refusedBlock(t, r, "already blocks "+attacker+" for another 47h0m0s", attacker)
	if len(w.calls) != 0 || w.blocks() != attacker+" 172800/172800" {
		t.Fatalf("%v, blocks %s", w.calls, w.blocks())
	}
	e := block(t, r, attacker, "3d")
	if w.blocks() != attacker+" 259200/259200" {
		t.Fatalf("blocks %s", w.blocks())
	}
	undo(t, r, e.ID)
	if w.blocks() != attacker+" 169200/169200" { // the 47 hours that were left
		t.Fatalf("blocks %s", w.blocks())
	}
}

func TestUndoLeavesALaterBlockOfTheAddress(t *testing.T) {
	w, r := newBlockWorld(t)
	first := block(t, r, attacker, "1h")
	second := block(t, r, attacker, "2h")
	if _, err := r.Undo(t.Context(), first.ID); err == nil || !strings.Contains(err.Error(), "changed since") {
		t.Fatalf("undo: %v", err)
	}
	undo(t, r, second.ID)
	undo(t, r, first.ID)
	if w.blocks() != "" {
		t.Fatalf("blocks %s", w.blocks())
	}
	// A block that somebody lifted by hand is not lifted again.
	e := block(t, r, attacker, "1h")
	w.memory, w.database = map[string]fakeBan{}, map[string]fakeBan{}
	w.calls = nil
	undo(t, r, e.ID)
	if strings.Contains(strings.Join(w.calls, "\n"), "unbanip") {
		t.Fatalf("calls %v", w.calls)
	}
}

func TestUnbanLiftsABlockAndItsUndoGivesTheTimeLeftBack(t *testing.T) {
	w, r := newBlockWorld(t)
	w.now = time.Now().Truncate(time.Second) // the time left is told by the clock of the host
	block(t, r, attacker, "2h")
	res, err := r.Apply(t.Context(), ActionFail2banUnban, []string{BlockJail, attacker}, nil)
	applied(t, res, err)
	if w.blocks() != "" {
		t.Fatalf("blocks %s", w.blocks())
	}
	undo(t, r, res.Entry.ID)
	if left := w.memory[attacker].seconds; left < 7100 || left > 7200 {
		t.Fatalf("blocks %s", w.blocks())
	}
}

func TestBlockThatDoesNotReachTheFirewallIsTakenBack(t *testing.T) {
	w, r := newBlockWorld(t)
	w.actionFails = true
	res, err := r.Apply(t.Context(), ActionAddressBlock, []string{attacker}, nil)
	if err != nil || res.Entry.Result != ResultRestored || w.loaded || w.blocks() != "" {
		t.Fatalf("%+v %v, blocks %s", res.Entry, err, w.blocks())
	}
}

func TestCrowdSecHoldsTheBlockWhereItsBouncerRuns(t *testing.T) {
	w, r := newBlockWorld(t)
	w.crowdSec, w.bouncer = true, true
	w.decisions = []crowdsecDecision{{ID: 3, Duration: "1h", Scenario: "crowdsecurity/ssh-bf", Scope: "Ip", Type: "ban", Value: attacker}}
	e := block(t, r, attacker)
	want := "cscli decisions add --ip " + attacker + " --duration 86400s --type ban --reason 'qhost block'"
	sameList(t, "journaled", e.Commands, []string{want})
	refusedBlock(t, r, "already blocks", attacker, "2h")
	undo(t, r, e.ID)
	sameList(t, "calls", w.calls, []string{want, "cscli decisions delete --id 7"})
	if len(w.decisions) != 1 || w.decisions[0].ID != 3 {
		t.Fatalf("the ban of CrowdSec itself: %+v", w.decisions)
	}
	r.OrderRevert = voluntary(r, "", "", "").r.OrderRevert
	r.RevertAfter = 10 * time.Minute
	refusedBlock(t, r, "--revert-after", attacker)
	// Without its bouncer CrowdSec only decides, so fail2ban blocks.
	r.RevertAfter, w.bouncer = 0, false
	block(t, r, attacker)
	if w.blocks() != attacker+" 86400/86400" {
		t.Fatalf("blocks %s", w.blocks())
	}
}

// endsAfter ends the process right after the first command.
type endsAfter struct{ Executor }

func (e endsAfter) Run(ctx context.Context, c Command) ([]byte, error) {
	_, _ = e.Executor.Run(ctx, c)
	panic(stopped{})
}

// The process ends right after the decision was made, before the journal knows its ID.
func TestTheWayBackOfACutOffBlockFindsItsDecision(t *testing.T) {
	w, r := newBlockWorld(t)
	w.crowdSec, w.bouncer = true, true
	w.decisions = []crowdsecDecision{{ID: 3, Duration: "1h", Scenario: blockReason, Scope: "Ip", Type: "ban", Value: attacker}}
	r.Exec = endsAfter{w}
	func() {
		defer func() {
			if _, ended := recover().(stopped); !ended {
				t.Fatal("not stopped")
			}
		}()
		block(t, r, attacker)
	}()
	e := newest(t, r)
	inv, err := AddressHost{}.inverseBlock(e.Previous)
	if e.Result != ResultPending || len(w.decisions) != 2 {
		t.Fatalf("%+v, decisions %+v", e, w.decisions)
	}
	if err != nil || len(inv.Commands) != 1 || inv.Commands[0].Display() != "cscli decisions delete --id 7" {
		t.Fatalf("%+v %v", inv, err)
	}
}

func TestBlockRefusesWithoutATool(t *testing.T) {
	for name, c := range map[string]struct {
		change func(w *blockWorld)
		want   string
	}{
		"none installed":        {func(w *blockWorld) { w.installed = false }, "fail2ban is not installed"},
		"fail2ban stopped":      {func(w *blockWorld) { w.up = false }, "fail2ban is not running"},
		"without nft":           {func(w *blockWorld) { w.noNft = true }, "nftables"},
		"without a database":    {func(w *blockWorld) { w.noDB = true }, "dbfile"},
		"CrowdSec, no bouncer":  {func(w *blockWorld) { w.installed, w.crowdSec = false, true }, "no running firewall bouncer on this host"},
		"CrowdSec, no fail2ban": {func(w *blockWorld) { w.installed, w.crowdSec = false, true }, "sudo qhost software install fail2ban"},
	} {
		t.Run(name, func(t *testing.T) {
			w, r := newBlockWorld(t)
			c.change(w)
			refusedBlock(t, r, c.want, attacker)
			if len(w.calls) != 0 {
				t.Fatalf("calls %v", w.calls)
			}
		})
	}
}

func TestBlockRefusesTheHostAndTheOwnLogin(t *testing.T) {
	w, r := newBlockWorld(t)
	refusedBlock(t, r, "this host itself", "203.0.113.1")
	refusedBlock(t, r, "this host itself", "::ffff:203.0.113.1")
	refusedBlock(t, r, "this host itself", "2001:db8:1:0::1")
	refusedBlock(t, r, "your own login came from", "192.0.2.10")
	refusedBlock(t, r, "your own login came from", "::ffff:192.0.2.10")
	if len(w.calls) != 0 {
		t.Fatalf("calls %v", w.calls)
	}
}

func TestBlockChecksTheArgumentsBeforeAnything(t *testing.T) {
	_, r := newBlockWorld(t)
	for _, args := range [][]string{nil, {attacker, "1h", "x"}, {"-" + attacker}, {"--all"}, {"198.51.100.0/24"}, {attacker + "/32"}, {"2001:db8::/64"}, {"host.example"}, {""},
		{"fe80::1%eth0"}, {"fe80::1"}, {"169.254.169.254"}, {"127.0.0.1"}, {"::1"}, {"::ffff:127.0.0.1"}, {"0.0.0.0"}, {"0.1.2.3"}, {"::"}, {"224.0.0.1"}, {"ff02::1"}, {"255.255.255.255"},
		{attacker, "30s"}, {attacker, "91d"}, {attacker, "-1"}, {attacker, "0"}, {attacker, "forever"}, {attacker, ""}} {
		var arg *ArgumentError
		if _, err := r.Registry.Describe(ActionAddressBlock, args, nil); !errors.As(err, &arg) {
			t.Errorf("%q: %v", args, err)
		}
	}
	for in, want := range map[string]string{"2001:DB8:0:0::00a": "2001:db8::a", "::ffff:198.51.100.66": attacker, "::FFFF:c633:6442": attacker} {
		addr, long, err := blockArgs([]string{in})
		if err != nil || addr != netip.MustParseAddr(want) || long != 24*time.Hour {
			t.Errorf("%s: %v %v %v", in, addr, long, err)
		}
	}
	for d, want := range map[time.Duration]string{24 * time.Hour: "24 hours", 72 * time.Hour: "3 days", 90 * time.Minute: "90 minutes", time.Hour: "1 hour", 61 * time.Second: "61 seconds"} {
		if got := blockWords(d); got != want {
			t.Errorf("%v: %q", d, got)
		}
	}
}

// The preview names every command that may run, so nothing comes as a surprise after the confirmation.
func TestBlockPreviewNamesEveryCommand(t *testing.T) {
	_, r := newBlockWorld(t)
	plan, err := r.Registry.Describe(ActionAddressBlock, []string{attacker}, nil)
	if err != nil {
		t.Fatal(err)
	}
	shown := strings.Join(displays(plan.Commands), "\n")
	for _, c := range block(t, r, attacker).Commands {
		if !strings.Contains(shown, c) {
			t.Errorf("%s is not in\n%s", c, shown)
		}
	}
}
