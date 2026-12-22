// Package stationruntest runs the station runner on a socket in front of an invented systemd, for the tests of its
// client.
package stationruntest

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/stationgate"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
	"github.com/castrowithcee/qatlas-host/internal/stationrecords"
	"github.com/castrowithcee/qatlas-host/internal/stationrun"
)

// Host is a host whose every service runs. Its check takes any order that is plain JSON, without a signature, when it
// restarts a service, so it proves nothing about the check of an order.
type Host struct {
	Socket  string
	Records stationrecords.Records

	mu   sync.Mutex
	ran  []string
	hold chan struct{}
	fail error
}

// New starts the runner until the test ends.
func New(t *testing.T) *Host {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := &Host{Socket: filepath.Join(root, "r.sock"),
		Records: stationrecords.Records{Dir: filepath.Join(root, "orders"), Owner: uint32(os.Getuid()), Now: time.Now}}
	services := hostservices.Reader{Exec: show}
	reg := hostchange.NewRegistry()
	if err := hostchange.RegisterServiceActions(reg, services); err != nil {
		t.Fatal(err)
	}
	runner := &stationrun.Runner{Check: check, Records: h.Records, Services: services,
		Journal: func() (*hostchange.Journal, error) {
			return hostchange.OpenJournal(filepath.Join(root, "host", "journal"), os.Getuid())
		},
		Changes: func(j *hostchange.Journal, station string) *hostchange.Runner {
			return &hostchange.Runner{Registry: reg, Journal: j, Exec: h, Now: time.Now, Station: station}
		},
		Allowed: []uint32{uint32(os.Getuid())},
	}
	l, err := net.Listen("unix", h.Socket)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			wg.Go(func() { _ = runner.ServeConn(context.Background(), conn.(*net.UnixConn)); _ = conn.Close() })
		}
	})
	t.Cleanup(func() { _ = l.Close(); wg.Wait() })
	return h
}

func check(_ context.Context, data []byte) (o stationorder.Order, err error) {
	if json.Unmarshal(data, &o) != nil {
		return o, stationorder.ErrDamaged
	}
	if o.Action != hostchange.ActionServiceRestart {
		return o, stationgate.ErrNotAllowed
	}
	return o, nil
}

func show(_ context.Context, argv []string) ([]byte, []byte, error) {
	name := argv[len(argv)-1]
	return []byte("Id=" + name + "\nNames=" + name + "\nLoadState=loaded\nActiveState=active\nSubState=running\nType=simple\nUnitFileState=enabled\nStartLimitIntervalUSec=10s\n"), nil, nil
}

// Run stands in for every command, as hostchange.Executor.
func (h *Host) Run(_ context.Context, c hostchange.Command) ([]byte, error) {
	h.mu.Lock()
	h.ran = append(h.ran, c.Display())
	hold, fail := h.hold, h.fail
	h.mu.Unlock()
	if hold != nil {
		<-hold
	}
	return nil, fail
}

// Hold keeps every command from now on running until release is called; it then ends with fail.
func (h *Host) Hold(fail error) (release func()) {
	hold := make(chan struct{})
	h.mu.Lock()
	h.hold, h.fail = hold, fail
	h.mu.Unlock()
	return sync.OnceFunc(func() { close(hold) })
}

// Commands are the commands that ran, joined by a bar.
func (h *Host) Commands() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return strings.Join(h.ran, "|")
}
