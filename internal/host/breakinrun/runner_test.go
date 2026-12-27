package breakinrun

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/breakin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

const (
	blocked = "address.block 198.51.100.66 3600s"
	ended   = "session.end demo 42 2030-01-02T03:03:06.000123Z"
)

func TestASuspicionBlocksTheAddressAndEndsTheSession(t *testing.T) {
	w := newWorld(t)
	o := w.breakIn("demo", attacker, "42")
	out := w.want(o, "", blocked, ended)
	if out.Block.State != StateDone || out.Session.State != StateDone || !out.Until.Equal(w.now.Add(time.Hour)) || out.Seconds != 3600 {
		t.Fatalf("outcome %+v", out)
	}
	list := w.entries()
	if len(list) != 2 {
		t.Fatalf("%d journal entries", len(list))
	}
	for _, e := range list {
		if !e.Automatic || e.SudoUID != 0 || e.ID != out.Block.JournalID && e.ID != out.Session.JournalID {
			t.Errorf("entry %+v", e)
		}
	}
	w.want(o, CodeRepeated)
}

func TestSwitchedOffNothingHappens(t *testing.T) {
	w := newWorld(t)
	o := w.breakIn("demo", attacker, "42")
	w.setting.On = false
	w.want(o, CodeOff)
	w.setting.On, w.settingErr = true, errors.New("in doubt")
	w.want(o, CodeUnavailable)
}

func TestAKnownAddressIsNeverHit(t *testing.T) {
	w := newWorld(t)
	o := w.breakIn("demo", attacker, "42")
	w.known = []string{"192.0.2.1", attacker}
	w.want(o, CodeKnown)
	// Without the list nobody can tell.
	w.known, w.knownErr = nil, os.ErrNotExist
	w.want(o, CodeUnavailable)
}

func TestAnAddressOfTheHostIsNeverHit(t *testing.T) {
	for _, addr := range []string{"127.0.0.1", "::1", hostAddr} {
		w := newWorld(t)
		w.want(w.breakIn("demo", addr, "42"), CodeOwnAddress)
	}
}

// What the host service makes up is not in the journal of the system.
func TestAnInventedSuspicionIsRefused(t *testing.T) {
	w := newWorld(t)
	good := w.breakIn("demo", attacker, "42")
	w.login(2*time.Minute, "anna", "192.0.2.9", true, "7")
	w.runner.Banned = noBans
	for name, c := range map[string]struct {
		change func(o *Order)
		code   string
	}{
		"another account": {func(o *Order) { o.User = "anna" }, CodeNotConfirmed},
		"another time":    {func(o *Order) { o.Time++ }, CodeNotConfirmed},
		"another address": {func(o *Order) { o.Address = "192.0.2.7" }, CodeNotConfirmed},
		"a login without reason": {func(o *Order) {
			*o = Order{User: "anna", Address: "192.0.2.9", Time: w.now.Add(-2 * time.Minute).Unix()}
		}, CodeNotConfirmed},
		"a range":          {func(o *Order) { o.Address = "198.51.100.0/24" }, CodeInvalid},
		"another spelling": {func(o *Order) { o.Address = "::ffff:198.51.100.66" }, CodeInvalid},
		"no address":       {func(o *Order) { o.Address = "$(reboot)" }, CodeInvalid},
		"no account":       {func(o *Order) { o.User = "" }, CodeInvalid},
		"the future":       {func(o *Order) { o.Time = w.now.Add(time.Minute).Unix() }, CodeTooOld},
	} {
		t.Run(name, func(t *testing.T) {
			o := good
			c.change(&o)
			if resp := w.runner.answer(context.Background(), o); resp.Error != c.code || len(w.ran) != 0 {
				t.Fatalf("answer %+v, ran %q", resp, w.ran)
			}
		})
	}
	if _, err := os.Stat(w.runner.Runs.Dir); err == nil {
		t.Error("a refused order counts as a reaction")
	}
	// A session that is made up neither ends another one nor stops the reaction.
	good.Session = "999"
	w.want(good, "", blocked, ended)
}

func TestTheSuspicionNeedsEnoughFailuresInTheDayBeforeOrABan(t *testing.T) {
	w := newWorld(t)
	o := w.breakIn("demo", attacker, "42")
	// One of the ten failed too early.
	w.logins[0].Time = w.now.Add(-25 * time.Hour)
	w.want(o, CodeNotConfirmed)
	w.banned = true
	w.want(o, "", blocked, ended)
}

func TestALoginLongAgoIsLeftAlone(t *testing.T) {
	w := newWorld(t)
	o := w.breakIn("demo", attacker, "42")
	w.now = w.now.Add(maxAge)
	w.want(o, CodeTooOld)
}

func TestTheTimeOfTheBlockComesFromTheSettingAlone(t *testing.T) {
	w := newWorld(t)
	w.setting.BlockTime = breakin.MaxBlockTime
	w.want(w.breakIn("demo", attacker, "42"), "", "address.block 198.51.100.66 86400s", ended)
	resp, err := w.ask(`{"user":"demo","address":"198.51.100.66","time":1893553386,"seconds":999999}`)
	if err != nil || resp.Error != CodeInvalid {
		t.Fatalf("an order with a time of its own: %+v, %v", resp, err)
	}
}

func TestOneStepRunsWhateverBecomesOfTheOther(t *testing.T) {
	const block, end = hostchange.ActionAddressBlock, hostchange.ActionSessionEnd
	moot := &hostchange.RefusedError{Msg: "nothing to change", Moot: true}
	for name, c := range map[string]struct {
		refuse, broken map[string]error
		block, session string
		ran            []string
	}{
		"no blocking tool":  {refuse: map[string]error{block: hostchange.Refusef("no tool")}, block: StateFailed, session: StateDone, ran: []string{ended}},
		"the block breaks":  {broken: map[string]error{block: errors.New("exit 1")}, block: StateFailed, session: StateDone, ran: []string{blocked, ended}},
		"the session stays": {broken: map[string]error{end: errors.New("exit 1")}, block: StateDone, session: StateFailed, ran: []string{blocked, ended}},
		"both fail":         {broken: map[string]error{block: errors.New("exit 1"), end: errors.New("exit 1")}, block: StateFailed, session: StateFailed, ran: []string{blocked, ended}},
		"both without need": {refuse: map[string]error{block: moot, end: moot}, block: StateNothing, session: StateNothing},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.refuse, w.broken = c.refuse, c.broken
			out := w.want(w.breakIn("demo", attacker, "42"), "", c.ran...)
			if out.Block.State != c.block || out.Session.State != c.session || out.Until.IsZero() == (c.block == StateDone) {
				t.Fatalf("outcome %+v", out)
			}
		})
	}
	w := newWorld(t)
	if out := w.want(w.breakIn("demo", attacker, ""), "", blocked); out.Session.State != StateNoSession {
		t.Fatalf("outcome %+v", out)
	}
}

func TestTheHourHasALimit(t *testing.T) {
	w := newWorld(t)
	w.runner.Banned = noBans
	next := func(i int) Order { return w.breakIn("demo", fmt.Sprintf("198.51.100.%d", i), "") }
	for i := range breakin.MaxPerHour {
		w.want(next(i+1), "", fmt.Sprintf("address.block 198.51.100.%d 3600s", i+1))
	}
	w.want(next(100), CodeLimit)
	// It counts the hour before, also with a new process, which reads the file again.
	w.now = w.now.Add(time.Hour + time.Second)
	w.want(next(101), "", "address.block 198.51.100.101 3600s")
}

func TestTheReactionCountsBeforeItRuns(t *testing.T) {
	w := newWorld(t)
	w.broken = map[string]error{hostchange.ActionAddressBlock: errors.New("exit 1")}
	o := w.breakIn("demo", attacker, "")
	w.want(o, "", blocked)
	w.want(o, CodeRepeated)
	// A count in doubt stops everything.
	if err := os.WriteFile(filepath.Join(w.runner.Runs.Dir, runsFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.want(w.breakIn("anna", attacker, ""), CodeUnavailable)
}

func TestOrdersAtTheSameTimeCountOneAfterTheOther(t *testing.T) {
	w := newWorld(t)
	w.runner.Banned = noBans
	var orders []Order
	for i := range breakin.MaxPerHour + 3 {
		orders = append(orders, w.breakIn("demo", fmt.Sprintf("198.51.100.%d", i+1), ""))
	}
	orders = append(orders, orders...)
	codes := make([]string, len(orders))
	var wg sync.WaitGroup
	for i, o := range orders {
		wg.Go(func() { codes[i] = w.runner.answer(context.Background(), o).Error })
	}
	wg.Wait()
	done := 0
	for _, c := range codes {
		switch c {
		case "":
			done++
		case CodeRepeated, CodeLimit:
		default:
			t.Errorf("answer %q", c)
		}
	}
	if done != breakin.MaxPerHour || len(w.ran) != breakin.MaxPerHour {
		t.Fatalf("%d reactions, ran %q", done, w.ran)
	}
}

// The switch is read again once another change of the host is done.
func TestSwitchingOffStopsAnOrderThatWaits(t *testing.T) {
	w := newWorld(t)
	o := w.breakIn("demo", attacker, "42")
	reads := 0
	w.runner.Setting = func() (breakin.Setting, error) {
		reads++
		return breakin.Setting{On: reads == 1, BlockTime: time.Hour}, nil
	}
	w.want(o, CodeOff)
	w.runner.Setting = func() (breakin.Setting, error) { return w.setting, nil }
	w.runner.LockWait = time.Millisecond
	j, err := w.runner.Journal()
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := j.Lock()
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	w.want(o, CodeBusy)
}

func TestTheSocketTakesOneOrderOfTheHostServiceOnly(t *testing.T) {
	w := newWorld(t)
	var refused *Error
	if _, err := w.ask(""); !errors.As(err, &refused) || refused.Code != CodeTooOld {
		t.Fatalf("error %v", err)
	}
	for _, raw := range []string{"x", `{"user":"demo"} {}`, strings.Repeat("a", maxRequest+1)} {
		if resp, err := w.ask(raw); err != nil || resp.Error != CodeInvalid {
			t.Errorf("%.20q: %+v, %v", raw, resp, err)
		}
	}
	w.runner.Allowed = nil
	if os.Getuid() != 0 {
		if resp, err := w.ask(`{}`); err != nil || resp.Error != CodeUnavailable {
			t.Errorf("another user: %+v, %v", resp, err)
		}
	}
	if _, err := (Client{Socket: filepath.Join(t.TempDir(), "none")}).React(context.Background(), Order{}); !errors.Is(err, ErrNotSent) {
		t.Errorf("no socket: %v", err)
	}
}

func TestTheKnownAddressesAreReadWithoutFollowingALink(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, KnownFile)
	if err := WriteKnown(path, []string{"192.0.2.1", attacker}); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadKnown(path); err != nil || len(got) != 2 || got[1] != attacker {
		t.Fatalf("known %v, %v", got, err)
	}
	if err := WriteKnown(path, nil); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadKnown(path); err != nil || len(got) != 0 {
		t.Fatalf("known %v, %v", got, err)
	}
	if err := os.Rename(path, path+".real"); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadKnown(path); err == nil {
		t.Error("a missing list reads as an empty one")
	}
	if err := os.Symlink(path+".real", path); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadKnown(path); err == nil {
		t.Error("a link is followed")
	}
}
