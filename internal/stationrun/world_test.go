package stationrun

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationgate"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
	"github.com/castrowithcee/qatlas-host/internal/stationrecords"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

const web = "demo-web.service"

// world is one host with an invented systemd and the control stations desk, which may restart services, and lab, which
// may not.
type world struct {
	t      *testing.T
	runner *Runner
	gate   *stationgate.Gate
	host   string
	keys   map[string]ssh.Signer

	mu    sync.Mutex
	now   time.Time
	units map[string]map[string]string
	ran   []string
	// onRun, when set, stands in for a command that is running.
	onRun func(ctx context.Context) error
}

func newWorld(t *testing.T) *world {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"home", "home/.ssh", "etc"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	w := &world{t: t, keys: map[string]ssh.Signer{"desk": signer(t), "lab": signer(t)}, host: pairings.Fingerprint(signer(t)),
		now:   time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC),
		units: map[string]map[string]string{web: unit("active", "running")}}
	owner := uint32(os.Getuid())
	w.gate = &stationgate.Gate{Home: filepath.Join(root, "home"), Permissions: filepath.Join(root, "etc", "station-permissions.json"),
		Owner: owner, HostKeys: func(context.Context) ([]string, error) { return []string{w.host}, nil }, Now: w.clock}
	var lines string
	for id, key := range w.keys {
		f := strings.Fields(string(ssh.MarshalAuthorizedKey(key.PublicKey())))
		lines += stationkeys.Key{ID: id, Type: f[0], Key: f[1], Comment: stationkeys.RoleComment(control.StationRolePropose)}.Line() + "\n"
	}
	if err := os.WriteFile(filepath.Join(root, "home", ".ssh", "authorized_keys"), []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}
	w.permit(stationperms.Permission{Station: "desk", Key: pairings.Fingerprint(w.keys["desk"]), Group: stationperms.GroupServices})

	services := hostservices.Reader{Exec: w.show}
	registry := hostchange.NewRegistry()
	if err := hostchange.RegisterServiceActions(registry, services); err != nil {
		t.Fatal(err)
	}
	w.runner = &Runner{Check: w.gate.Check, Services: services, Log: t.Output(), Allowed: []uint32{owner},
		Records: stationrecords.Records{Dir: filepath.Join(root, "host", "station-orders"), Owner: owner, Now: w.clock},
		Journal: func() (*hostchange.Journal, error) {
			return hostchange.OpenJournal(filepath.Join(root, "host", "journal"), os.Getuid())
		},
		Changes: func(j *hostchange.Journal, station string) *hostchange.Runner {
			return &hostchange.Runner{Registry: registry, Journal: j, Exec: w, Now: w.clock, Station: station}
		}}
	return w
}

func signer(t *testing.T) ssh.Signer {
	t.Helper()
	key, err := pairings.LoadOrCreateKey(pairings.Folder(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func unit(active, sub string) map[string]string {
	return map[string]string{"LoadState": "loaded", "ActiveState": active, "SubState": sub, "Type": "simple", "UnitFileState": "enabled",
		"SuccessAction": "none", "FailureAction": "none", "StartLimitAction": "none", "JobTimeoutAction": "none", "StartLimitIntervalUSec": "10s"}
}

func (w *world) clock() time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.now
}

func (w *world) pass(d time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.now = w.now.Add(d)
}

func (w *world) permit(list ...stationperms.Permission) {
	w.t.Helper()
	if err := stationperms.Change(w.gate.Permissions, w.gate.Owner, func([]stationperms.Permission) []stationperms.Permission { return list }); err != nil {
		w.t.Fatal(err)
	}
}

// show is 'systemctl show' of the invented systemd for the units behind "--"; an alias answers with the service it names.
func (w *world) show(_ context.Context, argv []string) ([]byte, []byte, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	var blocks []string
	for _, name := range argv[slices.Index(argv, "--")+1:] {
		p, ok := w.units[name]
		if !ok {
			p = map[string]string{"LoadState": "not-found", "ActiveState": "inactive", "SubState": "dead"}
		}
		block := ""
		for k, v := range p {
			block += k + "=" + v + "\n"
		}
		if p["Id"] == "" {
			block += "Id=" + name + "\nNames=" + name + "\n"
		}
		blocks = append(blocks, block)
	}
	return []byte(strings.Join(blocks, "\n")), nil, nil
}

// Run stands in for every command of an action, so no test reaches the real systemctl.
func (w *world) Run(ctx context.Context, c hostchange.Command) ([]byte, error) {
	w.mu.Lock()
	w.ran = append(w.ran, c.Display())
	onRun := w.onRun
	w.mu.Unlock()
	if onRun != nil {
		return nil, onRun(ctx)
	}
	return nil, nil
}

func (w *world) commands() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return strings.Join(w.ran, "|")
}

// order is an order of the station id as it signs one.
func (w *world) order(id, action string, args ...string) (data []byte, number string) {
	w.t.Helper()
	o := stationorder.New(w.host, id, action, args, w.clock())
	data, err := stationorder.Sign(w.keys[id], o)
	if err != nil {
		w.t.Fatal(err)
	}
	return data, o.Number
}

func (w *world) restart(unit string) (data []byte, number string) {
	return w.order("desk", hostchange.ActionServiceRestart, unit)
}

// ask serves one request without a socket and carries out what it started.
func (w *world) ask(req request) (code string, state State) {
	w.t.Helper()
	resp, run := w.start(req)
	if run != nil {
		run()
	}
	if resp.Error == "" {
		if err := json.Unmarshal(resp.Result, &state); err != nil {
			w.t.Fatal(err)
		}
	}
	return resp.Error, state
}

func (w *world) start(req request) (response, func()) {
	w.t.Helper()
	raw, err := json.Marshal(req)
	if err != nil {
		w.t.Fatal(err)
	}
	return w.runner.serve(w.t.Context(), strings.NewReader(string(raw)))
}

func (w *world) send(data []byte) string {
	w.t.Helper()
	code, _ := w.ask(request{Task: TaskRun, Station: "desk", Order: data})
	return code
}

// refused sends the order and wants the code and that nothing was run or stored.
func (w *world) refused(name string, data []byte, want string) {
	w.t.Helper()
	before := w.commands()
	if code := w.send(data); code != want {
		w.t.Errorf("%s: code %q, want %q", name, code, want)
	}
	if after := w.commands(); after != before {
		w.t.Errorf("%s: ran %q", name, after)
	}
}

func (w *world) state(station, number string) string {
	w.t.Helper()
	code, s := w.ask(request{Task: TaskState, Station: station, Number: number})
	if code != "" {
		return code
	}
	return s.State
}

// socket serves the runner on a socket the way the unit does, one process for each connection.
func (w *world) socket() Client {
	w.t.Helper()
	path := filepath.Join(w.t.TempDir(), "r.sock")
	l, err := net.Listen("unix", path)
	if err != nil {
		w.t.Fatal(err)
	}
	runner := w.runner
	var wg sync.WaitGroup
	ctx, cancel := context.WithTimeout(context.Background(), testwait.Scale(20*time.Second))
	wg.Go(func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			wg.Go(func() {
				defer func() { _ = conn.Close() }()
				if err := runner.ServeConn(ctx, conn.(*net.UnixConn)); err != nil && !errors.Is(err, net.ErrClosed) {
					w.t.Logf("serve: %v", err)
				}
			})
		}
	})
	w.t.Cleanup(func() { _ = l.Close(); wg.Wait(); cancel() })
	return Client{Socket: path}
}
