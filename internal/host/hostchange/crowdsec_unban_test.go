package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// decisions is an invented CrowdSec: the ban decisions by value with the time each has left. cscli lists them as
// alerts and the executor applies delete and add to them.
type decisions struct {
	bans      map[string]string
	installed bool
	calls     []string
}

func (d *decisions) cscli(_ context.Context, args ...string) ([]byte, []byte, error) {
	if !d.installed {
		return nil, nil, &exec.Error{Name: "cscli", Err: exec.ErrNotFound}
	}
	if len(args) != 6 || strings.Join(args[:3], " ") != "decisions list --ip" || strings.Join(args[4:], " ") != "-o json" {
		return nil, nil, errors.New("unexpected cscli " + strings.Join(args, " "))
	}
	var list []crowdsecDecision
	for v, left := range d.bans {
		scope := "Ip"
		if strings.Contains(v, "/") {
			scope = "Range"
		}
		list = append(list, crowdsecDecision{Duration: left, Scope: scope, Type: "ban", Value: v})
	}
	out, err := json.Marshal([]map[string]any{{"decisions": list}})
	return out, nil, err
}

func (d *decisions) Run(_ context.Context, c Command) ([]byte, error) {
	d.calls = append(d.calls, c.Display())
	switch strings.Join(c.Argv[:3], " ") {
	case "cscli decisions delete":
		delete(d.bans, c.Argv[4])
	case "cscli decisions add":
		d.bans[c.Argv[4]] = c.Argv[6]
	}
	return nil, nil
}

func newDecisionsRunner(t *testing.T) (*Runner, *decisions) {
	t.Helper()
	d := &decisions{installed: true, bans: map[string]string{"192.0.2.7": "3h59m50.4s", "198.51.100.0/24": "1h"}}
	old := cscli
	cscli = d.cscli
	t.Cleanup(func() { cscli = old })
	reg := NewRegistry()
	if err := registerCrowdSecActions(reg); err != nil {
		t.Fatal(err)
	}
	jr, err := OpenJournal(filepath.Join(t.TempDir(), "host", "journal"), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	return &Runner{Registry: reg, Journal: jr, Exec: d, SudoUID: 1000,
		Now:    func() time.Time { clock = clock.Add(time.Second); return clock },
		Record: func(AuditEntry) error { return nil }}, d
}

func TestCrowdSecUnbanLiftsTheBanAndUndoBansForTheTimeLeft(t *testing.T) {
	r, d := newDecisionsRunner(t)
	res, err := r.Apply(context.Background(), ActionCrowdSecUnban, []string{"192.0.2.7"}, nil)
	if err != nil || res.Entry.Result != ResultApplied || !res.Entry.Reversible {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	want := "cscli decisions delete --ip 192.0.2.7 --contained --type ban"
	sameList(t, "journaled", res.Entry.Commands, []string{want})
	if _, ok := d.bans["192.0.2.7"]; ok || d.bans["198.51.100.0/24"] != "1h" {
		t.Fatalf("left %v", d.bans)
	}
	if undo, err := r.Undo(context.Background(), res.Entry.ID); err != nil || undo.Entry.Result != ResultApplied {
		t.Fatalf("undo %+v %v", undo.Entry, err)
	}
	sameList(t, "after undo", d.calls, []string{want,
		"cscli decisions add --ip 192.0.2.7 --duration 14390s --type ban --reason 'qhost undo of an unban'"})
}

func TestCrowdSecUnbanRefusesWhatIsNotThere(t *testing.T) {
	r, d := newDecisionsRunner(t)
	d.bans["203.0.113.5"] = "-5s"
	for _, addr := range []string{"198.51.100.9", "198.51.100.7", "203.0.113.5"} {
		if _, err := r.Apply(context.Background(), ActionCrowdSecUnban, []string{addr}, nil); err == nil || !strings.Contains(err.Error(), "nothing to change") {
			t.Errorf("%s: %v", addr, err)
		}
	}
	d.installed = false
	if _, err := r.Apply(context.Background(), ActionCrowdSecUnban, []string{"192.0.2.7"}, nil); err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Errorf("without CrowdSec: %v", err)
	}
	if len(d.calls) != 0 {
		t.Fatalf("a command ran: %v", d.calls)
	}
}

func TestCrowdSecUnbanRefusesADeadline(t *testing.T) {
	r, d := newDecisionsRunner(t)
	r.OrderRevert = func(context.Context, string, time.Time, bool) error {
		t.Error("the take-back was ordered")
		return nil
	}
	r.RevertAfter = 10 * time.Minute
	_, err := r.Apply(context.Background(), ActionCrowdSecUnban, []string{"192.0.2.7"}, nil)
	var arg *ArgumentError
	if !errors.As(err, &arg) || !strings.Contains(err.Error(), "opens no connection to CrowdSec") {
		t.Fatalf("with a deadline: %v", err)
	}
	if entries, err := r.Journal.List(); len(d.calls)+len(entries) != 0 || err != nil {
		t.Fatalf("calls %v, journal %v %v", d.calls, entries, err)
	}
}

func TestCrowdSecUnbanUndoThatStoppedRunsAgain(t *testing.T) {
	for name, stop := range map[string]func(Executor) Executor{
		"before its command": func(e Executor) Executor { return &stopper{Executor: e} },
		"after its command":  func(e Executor) Executor { return endsAfter{e} },
	} {
		t.Run(name, func(t *testing.T) {
			r, d := newDecisionsRunner(t)
			res, err := r.Apply(context.Background(), ActionCrowdSecUnban, []string{"192.0.2.7"}, nil)
			if err != nil {
				t.Fatal(err)
			}
			r.Exec = stop(d)
			func() {
				defer func() {
					if _, ended := recover().(stopped); !ended {
						t.Fatal("the undo was not stopped")
					}
				}()
				_, _ = r.Undo(context.Background(), res.Entry.ID)
			}()
			r.Exec = d
			if _, err := r.Undo(context.Background(), res.Entry.ID); err != nil {
				t.Fatal(err)
			}
			if d.bans["192.0.2.7"] != "14390s" || len(d.calls) != 2 {
				t.Fatalf("bans %v, calls %v", d.bans, d.calls)
			}
		})
	}
}

func TestCrowdSecUnbanChecksTheArgumentsBeforeAnything(t *testing.T) {
	r, d := newDecisionsRunner(t)
	for _, args := range [][]string{
		nil, {"192.0.2.7", "x"}, {"-192.0.2.7"}, {"--all"}, {"198.51.100.0/24"}, {"fe80::1%eth0"}, {"host.example"}, {""},
	} {
		_, err := r.Registry.Describe(ActionCrowdSecUnban, args, nil)
		var arg *ArgumentError
		if !errors.As(err, &arg) {
			t.Errorf("%q: %v", args, err)
		}
	}
	if len(d.calls) != 0 {
		t.Fatalf("a command ran: %v", d.calls)
	}
}

func TestCrowdSecUnbanUndoBoundsTheRecordedTime(t *testing.T) {
	for seconds, want := range map[int64]string{0: "1s", -9: "1s", 1 << 40: "31536000s"} {
		state, _ := json.Marshal(crowdsecUnbanState{Address: "2001:db8::1", Seconds: seconds})
		p, err := crowdsecUnbanInverse(state)
		if err != nil || p.Commands[0].Argv[6] != want {
			t.Errorf("%d: %v %v", seconds, p.Commands, err)
		}
	}
	for _, addr := range []string{"-x", "2001:DB8::1", "192.0.2.0/24"} {
		state, _ := json.Marshal(crowdsecUnbanState{Address: addr, Seconds: 60})
		if _, err := crowdsecUnbanInverse(state); err == nil {
			t.Errorf("%q was restored", addr)
		}
	}
}
