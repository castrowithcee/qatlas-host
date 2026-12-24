package hostservice

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/channeltest"
	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// stationUID is the user ID of control.StationUser in the invented passwd file.
const stationUID = 4300

const testStation = "example-station"

// writeStationKeys makes the key file below home with one line for each of ids and returns its path.
func writeStationKeys(t *testing.T, home string, ids ...string) string {
	t.Helper()
	var b strings.Builder
	for _, id := range ids {
		b.WriteString(stationkeys.Key{ID: id, Type: "ssh-ed25519", Key: "AAAAC3NzaC1lZDI1NTE5AAAAIExampleExampleExample00"}.Line() + "\n")
	}
	p := filepath.Join(home, ".ssh", "authorized_keys")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// ask sends command as the control station id on ep.
func ask(ctx context.Context, ep localipc.ServiceEndpoint, id, command string, args, result any) error {
	return client.Do(client.WithStation(ctx, id), ep, 5*time.Second, command, args, result)
}

func TestEveryQuestionOfAControlStationIsAReadOfTheHostService(t *testing.T) {
	reg, _ := testRegistry(t)
	for _, q := range control.StationQuestions() {
		cmd, ok := reg.Lookup(q)
		if !ok || cmd.AccessFor(nil).Class != control.ClassRead {
			t.Errorf("question %s: registered %v, access %+v", q, ok, cmd.AccessFor(nil))
		}
	}
}

func TestAControlStationGetsTheQuestionsOfTheListWithItsIDInTheLog(t *testing.T) {
	e := start(t, stationUID)
	for _, q := range control.StationQuestions() {
		var out json.RawMessage
		if err := ask(context.Background(), e.endpoint, testStation, q, nil, &out); err != nil || len(out) == 0 {
			t.Fatalf("%s: %s, %v", q, out, err)
		}
	}
	got := e.entries(t)
	if len(got) != len(control.StationQuestions()) {
		t.Fatalf("log = %+v", got)
	}
	for _, r := range got {
		en := r.Entry
		if en.Station != testStation || en.Result != auditlog.ResultSuccess || en.ClientUID == nil || *en.ClientUID != stationUID ||
			en.Action == auditlog.OperationControlRequest || en.Action == auditlog.OperationControlRefuse {
			t.Fatalf("entry = %+v", en)
		}
	}
}

func TestAControlStationIsRefusedEveryOtherCommandAndLearnsNothing(t *testing.T) {
	e := start(t, stationUID)
	reg, _ := testRegistry(t)
	others := []string{"no.such-command", "", control.DeployCommand, control.StackRestartCommand}
	for _, name := range reg.Names() {
		if !control.StationQuestion(name) {
			others = append(others, name)
		}
	}
	for _, command := range others {
		var out json.RawMessage
		err := ask(context.Background(), e.endpoint, testStation, command, nil, &out)
		wantCode(t, err, control.CodeNotAllowed)
		if out != nil || err.Error() != control.ErrNotAllowed().Message {
			t.Fatalf("%q: result %s, message %q", command, out, err)
		}
	}
	got := e.entries(t)
	if len(got) != len(others) {
		t.Fatalf("log has %d entries for %d requests", len(got), len(others))
	}
	for _, r := range got {
		en := r.Entry
		if en.Action != auditlog.OperationControlRefuse || en.ErrorCode != control.CodeNotAllowed || en.Station != testStation ||
			en.ClientUID == nil || *en.ClientUID != stationUID {
			t.Fatalf("entry = %+v", en)
		}
	}
}

func TestARequestOfAControlStationIsDecodedStrictly(t *testing.T) {
	e := start(t, stationUID)
	bad := map[string]func() error{
		"no id": func() error { return ask(context.Background(), e.endpoint, "", control.StatusCommand, nil, nil) },
		"bad id": func() error {
			return ask(context.Background(), e.endpoint, "Other Station", control.StatusCommand, nil, nil)
		},
		"long id": func() error {
			return ask(context.Background(), e.endpoint, strings.Repeat("a", 33), control.StatusCommand, nil, nil)
		},
		"args": func() error {
			return ask(context.Background(), e.endpoint, testStation, control.StatusCommand, map[string]int{"limit": 1}, nil)
		},
		"caller": func() error {
			return ask(client.WithCaller(context.Background(), true, true), e.endpoint, testStation, control.StatusCommand, nil, nil)
		},
		"origin": func() error {
			return ask(client.WithOrigin(context.Background(), control.OriginCLI), e.endpoint, testStation, control.StatusCommand, nil, nil)
		},
	}
	for name, do := range bad {
		if err := do(); err == nil {
			t.Fatalf("%s: answered", name)
		} else {
			wantCode(t, err, control.CodeBadRequest)
		}
	}
	for _, r := range e.entries(t) {
		if en := r.Entry; en.ErrorCode != control.CodeBadRequest || en.Station != "" {
			t.Fatalf("entry = %+v", en)
		}
	}
}

func TestAControlStationInTheAdministratorGroupsStaysAControlStation(t *testing.T) {
	e := startCfg(t, func(net.Conn) (uint32, error) { return stationUID, nil }, func(_ string, c *Config) {
		groups := "sudo:x:27:example-admin,qhost-control\nqhost:x:990:example-admin,qhost-control\n"
		if err := os.WriteFile(c.GroupFile, []byte(groups), 0o600); err != nil {
			t.Fatal(err)
		}
	})
	wantCode(t, ask(context.Background(), e.endpoint, testStation, control.HostLogListCommand, nil, nil), control.CodeNotAllowed)
	wantCode(t, e.do(control.StatusCommand, nil, nil), control.CodeBadRequest)
}

func TestTheChannelOfTheControlStationsServesTheirAccountOnly(t *testing.T) {
	var peer, handled atomic.Uint32
	peer.Store(stationUID)
	stations := channeltest.Endpoint(t)
	e := startWith(t, func(net.Conn) (uint32, error) { defer handled.Add(1); return peer.Load(), nil }, func(c *Config) {
		c.StationEndpoints = map[string]localipc.ServiceEndpoint{control.StationRoleRead: stations}
	})
	channeltest.WaitReady(t, stations)
	// The channel closes a connection unanswered while two others are still counted, and the handler of the
	// probe reads the peer only when it runs. So retry such a close, and move the peer on only after the probes
	// of both channels and the first question have read it.
	askAgain := func() (err error) {
		testwait.Until(t, 5*time.Second, "an answer from the channel", func() bool {
			err = ask(context.Background(), stations, testStation, control.StatusCommand, nil, nil)
			var remote *control.Error
			return err == nil || errors.As(err, &remote)
		})
		return err
	}
	if err := askAgain(); err != nil {
		t.Fatal(err)
	}
	testwait.Until(t, 5*time.Second, "both probes to be handled", func() bool { return handled.Load() >= 3 })
	for _, uid := range []uint32{0, 4100, 4999} {
		peer.Store(uid)
		wantCode(t, askAgain(), control.CodeNoAccess)
	}
	peer.Store(0)
	if err := e.status(); err != nil {
		t.Fatalf("root on the channel of the administrators: %v", err)
	}
	refusals := 0
	for _, r := range e.entries(t) {
		if r.Entry.Action == auditlog.OperationControlRefuse {
			refusals++
		}
	}
	if refusals != 3 {
		t.Fatalf("refusals = %d", refusals)
	}
}

func TestWithoutTheDirectoryOfTheirChannelTheServiceRunsWithoutControlStations(t *testing.T) {
	absent := channeltest.Absent(t)
	e := startWith(t, func(net.Conn) (uint32, error) { return 0, nil }, func(c *Config) {
		c.StationEndpoints = map[string]localipc.ServiceEndpoint{control.StationRoleRead: absent}
	})
	if err := e.status(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(e.logs.String(), "no channel for control stations") {
		t.Fatalf("service log = %s", e.logs.String())
	}
}

func TestTheLogListShowsTheControlStation(t *testing.T) {
	var peer atomic.Uint32
	peer.Store(stationUID)
	e := startWith(t, func(net.Conn) (uint32, error) { return peer.Load(), nil })
	if err := ask(context.Background(), e.endpoint, testStation, control.StatusCommand, nil, nil); err != nil {
		t.Fatal(err)
	}
	peer.Store(0)
	var out control.HostLogListResult
	if err := e.do(control.HostLogListCommand, nil, &out); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(out.Entries, func(en control.HostLogEntry) bool { return en.Station == testStation }) {
		t.Fatalf("log.list = %+v", out.Entries)
	}
}

func TestAControlStationWithoutALineInTheKeyFileIsRefusedAndLearnsNothing(t *testing.T) {
	e := start(t, stationUID)
	var out json.RawMessage
	err := ask(context.Background(), e.endpoint, "other-station", control.StatusCommand, nil, &out)
	wantCode(t, err, control.CodeNotAllowed)
	if out != nil || err.Error() != control.ErrNotAllowed().Message {
		t.Fatalf("result %s, message %q", out, err)
	}
	got := e.entries(t)
	if len(got) != 1 || got[0].Entry.Action != auditlog.OperationControlRefuse || got[0].Entry.Station != "other-station" {
		t.Fatalf("log = %+v", got)
	}
}

func TestRemovingTheLineStopsTheStationAtTheNextRequestOfAnOpenSession(t *testing.T) {
	e := start(t, stationUID)
	ctx := client.WithStation(context.Background(), testStation)
	cl, err := client.Dial(ctx, e.endpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	if err := cl.Call(ctx, control.StatusCommand, nil, nil); err != nil {
		t.Fatalf("listed: %v", err)
	}
	writeStationKeys(t, filepath.Dir(filepath.Dir(e.keysFile)), "other-station")
	wantCode(t, cl.Call(ctx, control.StatusCommand, nil, nil), control.CodeNotAllowed)
}

func TestADoubtfulKeyFileMeansNoControlStation(t *testing.T) {
	for name, damage := range map[string]func(file string){
		"missing":    func(f string) { _ = os.Remove(f) },
		"writable":   func(f string) { _ = os.Chmod(f, 0o666) },
		"a link":     func(f string) { _ = os.Rename(f, f+".real"); _ = os.Symlink(f+".real", f) },
		"too large":  func(f string) { _ = os.WriteFile(f, make([]byte, stationkeys.MaxSize+1), 0o644) },
		"no station": func(f string) { _ = os.WriteFile(f, []byte("# nothing\n"), 0o644) },
		"a folder":   func(f string) { _ = os.Remove(f); _ = os.Mkdir(f, 0o755) },
		"a link as home": func(f string) {
			home := filepath.Dir(filepath.Dir(f))
			_ = os.Rename(home, home+".real")
			_ = os.Symlink(home+".real", home)
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := start(t, stationUID)
			damage(e.keysFile)
			wantCode(t, ask(context.Background(), e.endpoint, testStation, control.StatusCommand, nil, nil), control.CodeNotAllowed)
		})
	}
}

func TestAKeyFileOfAnotherOwnerMeansNoControlStation(t *testing.T) {
	e := startCfg(t, func(net.Conn) (uint32, error) { return stationUID, nil }, func(_ string, c *Config) {
		c.stationOwner = uint32(os.Getuid()) + 1
	})
	wantCode(t, ask(context.Background(), e.endpoint, testStation, control.StatusCommand, nil, nil), control.CodeNotAllowed)
}

// demoKeyLine is the line of a station with a real public key, made for the test.
func demoKeyLine(t *testing.T, id string) (line, fingerprint string) {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sshKey, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	k := stationkeys.Key{ID: id, Type: sshKey.Type(), Key: base64.StdEncoding.EncodeToString(sshKey.Marshal()), Comment: "demo"}
	return k.Line() + "\n", ssh.FingerprintSHA256(sshKey)
}

func TestTheListOfStationsShowsIDRoleFingerprintAndLastAccessNeverTheKey(t *testing.T) {
	var peer atomic.Uint32
	peer.Store(stationUID)
	e := startWith(t, func(net.Conn) (uint32, error) { return peer.Load(), nil })
	lineA, fpA := demoKeyLine(t, testStation)
	lineB, _ := demoKeyLine(t, "quiet-station")
	if err := os.WriteFile(e.keysFile, []byte("# by hand\n"+lineA+lineB), 0o644); err != nil {
		t.Fatal(err)
	}
	// A control station may not ask for the list, and the refusal counts as its access.
	wantCode(t, ask(context.Background(), e.endpoint, testStation, control.StationListCommand, nil, nil), control.CodeNotAllowed)
	peer.Store(0)
	var out json.RawMessage
	if err := e.do(control.StationListCommand, nil, &out); err != nil {
		t.Fatal(err)
	}
	var res control.StationListResult
	if err := json.Unmarshal(out, &res); err != nil || len(res.Stations) != 2 {
		t.Fatalf("list = %s, %v", out, err)
	}
	checkStationList(t, res, fpA)
	if strings.Contains(string(out), "AAAA") || strings.Contains(string(out), "ssh-ed25519") {
		t.Fatalf("the list holds key text: %s", out)
	}
	_ = os.Remove(e.keysFile)
	if err := e.do(control.StationListCommand, nil, &res); err != nil || len(res.Stations) != 0 {
		t.Fatalf("without the key file: %+v, %v", res, err)
	}
}

func checkStationList(t *testing.T, res control.StationListResult, fingerprint string) {
	t.Helper()
	a, b := res.Stations[0], res.Stations[1]
	if a.ID != testStation || a.Role != "read" || a.Fingerprint != fingerprint || a.LastAccess == nil || time.Since(*a.LastAccess) > time.Minute {
		t.Fatalf("first = %+v", a)
	}
	if b.ID != "quiet-station" || b.LastAccess != nil {
		t.Fatalf("second = %+v", b)
	}
}

func TestAnInvitationLineIsNoStationOfTheHostService(t *testing.T) {
	e := start(t, stationUID)
	inv := stationkeys.Invitation{ID: "invited", Expires: time.Now().Add(time.Hour), Key: "AAAAC3NzaC1lZDI1NTE5AAAAIExampleExampleExample00"}
	if err := os.WriteFile(e.keysFile, []byte(inv.Line()+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out json.RawMessage
	wantCode(t, ask(context.Background(), e.endpoint, "invited", control.StatusCommand, nil, &out), control.CodeNotAllowed)
	if out != nil {
		t.Fatalf("an invitation got an answer: %s", out)
	}
	keys, _, err := stationkeys.Read(filepath.Dir(filepath.Dir(e.keysFile)), "read", uint32(os.Getuid()))
	if err != nil || len(keys) != 0 {
		t.Fatalf("keys = %v, err = %v", keys, err)
	}
}
