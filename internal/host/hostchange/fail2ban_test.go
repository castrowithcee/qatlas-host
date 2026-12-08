package hostchange

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// jails is an invented fail2ban: jail to the addresses it blocks. The executor applies banip and unbanip to it.
type jails struct {
	bans      map[string][]string
	installed bool
	calls     []string
}

func (j *jails) read(_ context.Context, args ...string) (string, bool, error) {
	if !j.installed {
		return "", false, nil
	}
	list, ok := j.bans[args[1]]
	if !ok {
		return "", true, errors.New("exit status 255")
	}
	var b strings.Builder
	for _, a := range list {
		b.WriteString(a + " \t2030-01-02 03:04:05 + 600 = 2030-01-02 03:14:05\n")
	}
	return b.String(), true, nil
}

func (j *jails) Run(_ context.Context, c Command) ([]byte, error) {
	j.calls = append(j.calls, c.Display())
	jail, verb, addr := c.Argv[2], c.Argv[3], c.Argv[4]
	switch verb {
	case "unbanip":
		var keep []string
		for _, a := range j.bans[jail] {
			if a != addr {
				keep = append(keep, a)
			}
		}
		j.bans[jail] = keep
	case "banip":
		j.bans[jail] = append(j.bans[jail], addr)
	}
	return nil, nil
}

func newJailsRunner(t *testing.T) (*Runner, *jails) {
	t.Helper()
	j := &jails{installed: true, bans: map[string][]string{"sshd": {"192.0.2.7", "2001:db8::1"}, "other": {}}}
	old := fail2banRead
	fail2banRead = j.read
	t.Cleanup(func() { fail2banRead = old })
	reg := NewRegistry()
	if err := registerFail2banActions(reg); err != nil {
		t.Fatal(err)
	}
	jr, err := OpenJournal(filepath.Join(t.TempDir(), "host", "journal"), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	return &Runner{Registry: reg, Journal: jr, Exec: j, SudoUID: 1000,
		Now:    func() time.Time { clock = clock.Add(time.Second); return clock },
		Record: func(AuditEntry) error { return nil }}, j
}

func TestUnbanLiftsTheBanAndUndoBansAgain(t *testing.T) {
	r, j := newJailsRunner(t)
	res, err := r.Apply(context.Background(), ActionFail2banUnban, []string{"sshd", "2001:DB8:0::1"}, nil)
	if err != nil || res.Entry.Result != ResultApplied || !res.Entry.Reversible {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	want := "fail2ban-client set sshd unbanip 2001:db8::1"
	sameList(t, "journaled", res.Entry.Commands, []string{want})
	sameList(t, "left", j.bans["sshd"], []string{"192.0.2.7"})
	if undo, err := r.Undo(context.Background(), res.Entry.ID); err != nil || undo.Entry.Result != ResultApplied {
		t.Fatalf("undo %+v %v", undo.Entry, err)
	}
	sameList(t, "after undo", j.calls, []string{want, "fail2ban-client set sshd banip 2001:db8::1"})
	sameList(t, "banned again", j.bans["sshd"], []string{"192.0.2.7", "2001:db8::1"})
}

func TestUnbanRefusesWhatIsNotThere(t *testing.T) {
	r, j := newJailsRunner(t)
	for _, c := range []struct{ jail, addr, msg string }{
		{"sshd", "198.51.100.9", "is not banned"},
		{"nojail", "192.0.2.7", "does not exist or fail2ban is not running"},
	} {
		if _, err := r.Apply(context.Background(), ActionFail2banUnban, []string{c.jail, c.addr}, nil); err == nil || !strings.Contains(err.Error(), c.msg) {
			t.Errorf("%v: %v", c, err)
		}
	}
	j.installed = false
	if _, err := r.Apply(context.Background(), ActionFail2banUnban, []string{"sshd", "192.0.2.7"}, nil); err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Errorf("without fail2ban: %v", err)
	}
	if len(j.calls) != 0 {
		t.Fatalf("a command ran: %v", j.calls)
	}
}

func TestUnbanChecksTheArgumentsBeforeAnything(t *testing.T) {
	r, j := newJailsRunner(t)
	for _, args := range [][]string{
		nil, {"sshd"}, {"sshd", "192.0.2.7", "x"}, {"-sshd", "192.0.2.7"}, {"ssh d", "192.0.2.7"}, {"", "192.0.2.7"},
		{"sshd", "-192.0.2.7"}, {"sshd", "192.0.2.0/24"}, {"sshd", "fe80::1%eth0"}, {"sshd", "host.example"}, {"sshd", ""},
	} {
		_, err := r.Registry.Describe(ActionFail2banUnban, args, nil)
		var arg *ArgumentError
		if !errors.As(err, &arg) {
			t.Errorf("%q: %v", args, err)
		}
	}
	if len(j.calls) != 0 {
		t.Fatal("a command ran")
	}
}
