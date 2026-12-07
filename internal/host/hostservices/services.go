// Package hostservices is a read-only model of the systemd services of the host: which exist, whether they run
// or failed, whether they start at boot and what they logged last. It starts systemctl and journalctl without a
// shell and changes nothing. Reading needs no root, except the journal, which needs the group adm or
// systemd-journal; ErrNoJournalAccess says so.
package hostservices

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
)

// State is the state of a service in plain words.
type State string

const (
	StateRunning State = "running"
	StateStopped State = "stopped"
	StateFailed  State = "failed"
)

// Service is one service unit. Since is set by Reader.Show only.
type Service struct {
	// Unit is the full name, such as "nginx.service".
	Unit        string `json:"unit"`
	Description string `json:"description"`
	State       State  `json:"state"`
	// Active and Sub are the ActiveState and SubState of systemd as they are.
	Active string `json:"active"`
	Sub    string `json:"sub"`
	// Boot is the UnitFileState of systemd as it is: enabled, disabled, static, masked, and so on. Empty for a
	// unit without a unit file.
	Boot string `json:"boot"`
	// AtBoot says the service starts at boot.
	AtBoot bool `json:"at_boot"`
	// Own marks the services of qhost, which this model lists but the actions never change.
	Own bool `json:"own"`
	// Since is when the service last changed its state; zero when unknown.
	Since time.Time `json:"since"`
	// Oneshot is the unit type oneshot, whose run ends in inactive when it succeeded.
	Oneshot bool `json:"-"`
}

// Boot states a person can switch with enable and disable.
const (
	BootEnabled  = "enabled"
	BootDisabled = "disabled"
)

// Exec runs one program and returns its standard output and standard error. Tests replace it.
type Exec func(ctx context.Context, argv []string) (stdout, stderr []byte, err error)

// Reader reads the services; the zero value reads the real host.
type Reader struct{ Exec Exec }

// ErrNotFound marks a unit systemd does not know.
var ErrNotFound = errors.New("no such service")

func systemExec(ctx context.Context, argv []string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	return out.Bytes(), errOut.Bytes(), err
}

func (r Reader) run(ctx context.Context, argv ...string) ([]byte, []byte, error) {
	run := r.Exec
	if run == nil {
		run = systemExec
	}
	out, stderr, err := run(ctx, argv)
	if err != nil {
		return nil, stderr, fmt.Errorf("%s: %w: %s", argv[0], err, strings.TrimSpace(string(stderr)))
	}
	return out, stderr, nil
}

// List returns every service of the host, failed first, then running, then stopped, each group by name.
// shortcut: it parses the text output of systemctl, which every version prints the same way, and not its JSON
// output (systemd 248 and later); upgrade when a field is needed that the text lacks.
func (r Reader) List(ctx context.Context) ([]Service, error) {
	units, _, err := r.run(ctx, "systemctl", "list-units", "--type=service", "--all", "--plain", "--no-legend", "--no-pager")
	if err != nil {
		return nil, err
	}
	files, _, err := r.run(ctx, "systemctl", "list-unit-files", "--type=service", "--plain", "--no-legend", "--no-pager")
	if err != nil {
		return nil, err
	}
	return merge(parseUnits(units), parseUnitFiles(files)), nil
}

type loadedUnit struct{ load, active, sub, description string }

func parseUnits(data []byte) map[string]loadedUnit {
	out := map[string]loadedUnit{}
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) < 4 || !strings.HasSuffix(f[0], ".service") {
			continue
		}
		out[f[0]] = loadedUnit{load: f[1], active: f[2], sub: f[3], description: strings.Join(f[4:], " ")}
	}
	return out
}

// parseUnitFiles maps each unit file to its UnitFileState.
func parseUnitFiles(data []byte) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 && strings.HasSuffix(f[0], ".service") {
			out[f[0]] = f[1]
		}
	}
	return out
}

func merge(units map[string]loadedUnit, files map[string]string) []Service {
	var out []Service
	for name, u := range units {
		if u.load == "not-found" && u.active != "failed" {
			continue
		}
		out = append(out, build(name, u, files[name]))
	}
	for name, boot := range files {
		// A template is no service that can run, and an alias is listed under the name it points to.
		if _, ok := units[name]; ok || strings.HasSuffix(name, "@.service") || boot == "alias" {
			continue
		}
		out = append(out, build(name, loadedUnit{active: "inactive", sub: "dead"}, boot))
	}
	sort.Slice(out, func(i, j int) bool {
		if a, b := rank(out[i].State), rank(out[j].State); a != b {
			return a < b
		}
		return out[i].Unit < out[j].Unit
	})
	return out
}

func rank(s State) int {
	switch s {
	case StateFailed:
		return 0
	case StateRunning:
		return 1
	}
	return 2
}

func build(name string, u loadedUnit, boot string) Service {
	return Service{
		Unit: name, Description: u.description, State: stateOf(u.active, u.sub), Active: u.active, Sub: u.sub,
		Boot: boot, AtBoot: boot == BootEnabled || boot == "enabled-runtime", Own: ownunits.Is(name),
	}
}

// stateOf maps the ActiveState and SubState of systemd to the three words. A service that waits to restart
// after a crash counts as failed: it is not running and will not be until it succeeds.
func stateOf(active, sub string) State {
	switch {
	case active == "failed", active == "activating" && sub == "auto-restart":
		return StateFailed
	case active == "inactive":
		return StateStopped
	}
	return StateRunning
}
