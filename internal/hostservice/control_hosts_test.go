package hostservice

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/areas"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

const (
	hostStatusAnswer = `{"v":1,"ok":true,"result":{"version":"1.2.3","started_at":"2026-01-01T00:00:00Z"}}` + "\n"
	hostAlertsAnswer = `{"v":1,"ok":true,"result":{"oom":[{"time":"2026-01-01T10:00:00Z","program":"demo","service":"demo-app.service"}]}}` + "\n"
	hostUsageAnswer  = `{"v":1,"ok":true,"result":{"cpu_percent":12.5,"cores":4,"memory":{"total_bytes":100,"used_bytes":40,"available_bytes":60}}}` + "\n"
)

// hostsFixture is a service with one pairing to a fake host. statuses counts the questions about the version.
type hostsFixture struct {
	env      env
	host     *pairclienttest.Host
	statuses atomic.Int32
	area     string
	tick     chan time.Time
	// backupKeys is the answer to the question for the backup keys; empty means that of an older host.
	backupKeys atomic.Value
}

// startHosts starts the service with the pairing in place before it runs; with areaOn the purpose area is on.
// mutate may change the pairing, for example the fingerprint.
func startHosts(t *testing.T, areaOn bool, mutate func(*pairings.Pairing)) *hostsFixture {
	t.Helper()
	f := &hostsFixture{area: areaFile(t, areaOn), tick: make(chan time.Time)}
	f.env = startCfg(t, func(net.Conn) (uint32, error) { return 0, nil }, func(stateDir string, c *Config) {
		if err := os.MkdirAll(stateDir, 0o700); err != nil {
			t.Fatal(err)
		}
		signer, err := pairings.LoadOrCreateKey(stateDir)
		if err != nil {
			t.Fatal(err)
		}
		f.host = pairclienttest.Start(t, pairclienttest.Options{Invite: signer.PublicKey(), MaxLines: 6, Answer: func(line string) []byte {
			if strings.Contains(line, `"status"`) {
				f.statuses.Add(1)
				return []byte(hostStatusAnswer)
			}
			if strings.Contains(line, `"alerts.read"`) {
				return []byte(hostAlertsAnswer)
			}
			if strings.Contains(line, `"backup.read"`) {
				return []byte(pairclienttest.BackupAnswer)
			}
			if strings.Contains(line, `"updates.read"`) {
				return []byte(pairclienttest.UpdatesAnswer)
			}
			if strings.Contains(line, `"station.backup-keys"`) {
				if s, ok := f.backupKeys.Load().(string); ok {
					return []byte(s)
				}
				return []byte(pairclienttest.NotAllowedAnswer)
			}
			return []byte(hostUsageAnswer)
		}})
		p := pairings.Pairing{Address: f.host.Address, Port: f.host.Port, HostKeyType: f.host.KeyType, HostKeyFingerprint: f.host.Fingerprint,
			ID: "office", Role: "read", PairedAt: serviceNow}
		if mutate != nil {
			mutate(&p)
		}
		store, err := pairings.Open(stateDir)
		if err == nil {
			err = store.Add(p)
		}
		if err != nil {
			t.Fatal(err)
		}
		c.areaFile = f.area
		c.hostsTicker = func(time.Duration) (<-chan time.Time, func()) { return f.tick, func() {} }
	})
	return f
}

// areaFile returns a file of the purpose areas in a folder of its own, with control on when on is set.
func areaFile(t *testing.T, on bool) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "etc")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "areas.json")
	if on {
		if err := areas.Write(path, areas.Control, true); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func (f *hostsFixture) hosts(t *testing.T, refresh bool) control.HostsResult {
	t.Helper()
	var res control.HostsResult
	if err := f.env.do(control.HostsCommand, control.HostsArgs{Refresh: refresh}, &res); err != nil {
		t.Fatal(err)
	}
	return res
}

func TestHostsRefreshShowsAReachableHost(t *testing.T) {
	f := startHosts(t, true, nil)
	res := f.hosts(t, true)
	if !res.AreaOn || len(res.Hosts) != 1 {
		t.Fatalf("result = %+v", res)
	}
	h := res.Hosts[0]
	if h.State != control.HostReachable || h.Name != f.host.Address+":"+itoa(f.host.Port) || h.StationID != "office" || h.Fingerprint != f.host.Fingerprint || h.CheckedAt == nil {
		t.Fatalf("host = %+v", h)
	}
	if !h.Version.Available || h.Version.Value != "1.2.3" || !h.Usage.Available || h.Usage.Value.Cores != 4 {
		t.Fatalf("readings = %+v", h)
	}
}

func TestHostsRefreshShowsTheLastBackupAndTheOpenUpdatesOfAHost(t *testing.T) {
	h := startHosts(t, true, nil).hosts(t, true).Hosts[0]
	if b := h.LastBackup; !b.Available || b.Value.Last == nil || b.Value.Last.Result != control.StationBackupOK || !b.Value.Enabled {
		t.Fatalf("last backup = %+v", b)
	}
	if u := h.OpenUpdates; !u.Available || u.Value.Open != 5 || u.Value.Security != 2 || !u.Value.RebootRequired {
		t.Fatalf("open updates = %+v", u)
	}
}

func TestHostsRefreshShowsTheAlertsOfAHost(t *testing.T) {
	h := startHosts(t, true, nil).hosts(t, true).Hosts[0]
	if a := h.Alerts; !a.Available || len(a.Value) != 1 || a.Value[0].Program != "demo" || a.Value[0].Service != "demo-app.service" {
		t.Fatalf("alerts = %+v", a)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func TestHostsWithAnotherHostKeyIsUnreachable(t *testing.T) {
	f := startHosts(t, true, func(p *pairings.Pairing) { p.HostKeyFingerprint = "SHA256:other" })
	h := f.hosts(t, true).Hosts[0]
	if h.State != control.HostUnreachable || h.Reason != string(stationquery.ReasonHostKey) || h.Version.Available || h.Usage.Available {
		t.Fatalf("host = %+v", h)
	}
	if f.statuses.Load() != 0 {
		t.Fatal("a question was sent to a host with another key")
	}
}

func TestHostsAreNotAskedWithTheAreaOff(t *testing.T) {
	f := startHosts(t, false, nil)
	res := f.hosts(t, true)
	if res.AreaOn || len(res.Hosts) != 0 || f.statuses.Load() != 0 {
		t.Fatalf("result = %+v, questions %d", res, f.statuses.Load())
	}
	select {
	case line := <-f.host.Lines:
		t.Fatalf("the host got %q", line)
	default:
	}
}

func TestHostsWithoutPairingsOpenNoConnectionAndMakeNoKey(t *testing.T) {
	e := startCfg(t, func(net.Conn) (uint32, error) { return 0, nil }, func(_ string, c *Config) {
		c.areaFile = areaFile(t, true)
	})
	var res control.HostsResult
	if err := e.do(control.HostsCommand, control.HostsArgs{Refresh: true}, &res); err != nil {
		t.Fatal(err)
	}
	if !res.AreaOn || len(res.Hosts) != 0 {
		t.Fatalf("result = %+v", res)
	}
	if _, err := os.Stat(filepath.Join(e.stateDir, pairings.KeyFile)); !os.IsNotExist(err) {
		t.Fatalf("key file: %v", err)
	}
}

func TestHostsAreAskedAgainOnTheTick(t *testing.T) {
	f := startHosts(t, true, nil)
	f.hosts(t, true)
	before := f.statuses.Load()
	f.tick <- time.Time{}
	testwait.Until(t, 10*time.Second, "the second round", func() bool { return f.statuses.Load() > before })
}

func TestHostsDropARemovedPairing(t *testing.T) {
	f := startHosts(t, true, nil)
	if len(f.hosts(t, true).Hosts) != 1 {
		t.Fatal("no host")
	}
	empty := `{"schema":1,"pairings":[]}`
	if err := os.WriteFile(filepath.Join(f.env.stateDir, pairings.File), []byte(empty), 0o600); err != nil {
		t.Fatal(err)
	}
	if res := f.hosts(t, true); len(res.Hosts) != 0 {
		t.Fatalf("hosts = %+v", res.Hosts)
	}
}

func TestHostsNeverAnswerTheQuestionsOfAStation(t *testing.T) {
	if control.StationQuestion(control.HostsCommand) {
		t.Fatal("a control station may ask control.hosts")
	}
}
