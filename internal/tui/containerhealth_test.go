package tui

import (
	"context"
	"io"
	"log/slog"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"
	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/channeltest"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/service"
)

var healthAt = time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)

// healthBackend is containersBackend where the app of the own stack has a health check whose output is long.
func healthBackend() *fakeBackend {
	b := containersBackend()
	d := b.containerDetails["demo-stack-app-1"]
	d.HealthCheck = &control.ContainerHealthCheck{
		Test:         []string{"CMD-SHELL", "curl --fail --silent --show-error http://localhost:8080/ready --max-time 4 || exit 1"},
		IntervalSecs: 30, TimeoutSecs: 5, Retries: 3, FailingStreak: 1,
		Results: []control.ContainerHealthResult{{Start: healthAt, End: healthAt.Add(time.Second), ExitCode: 1,
			Output: "line 1\nline 2\nline 3\nline 4\nline 5\nline 6\nline 7\n", Truncated: true}},
	}
	b.containerDetails["demo-stack-app-1"] = d
	return b
}

func TestGoldenContainerDetailHealthCheck(t *testing.T) {
	goldenContainers(t, "containers.detail.health", healthBackend, "go:containers", "down", "down", "down", "down", "down", "enter")
}

func TestGoldenStackDetailContainersHealthCheck(t *testing.T) {
	goldenContainers(t, "detail.containers.health", healthBackend, "enter")
}

func TestContainerDetailSaysWithoutHealthCheck(t *testing.T) {
	m := newTestModel(t, i18n.English, containersBackend(), ctWide, ctWideRows)
	send(m, "go:containers", "down", "down", "down", "down", "down", "enter")
	contains(t, m, "Health check", "no health check")
	m = newTestModel(t, i18n.German, containersBackend(), ctWide, ctWideRows)
	send(m, "go:containers", "down", "down", "down", "down", "down", "enter")
	contains(t, m, "Healthcheck", "kein Healthcheck")
}

func TestContainerDetailShowsTheCommandInFullAndCutsTheOutput(t *testing.T) {
	// Two rows more than ctNarrowRows, so the whole health check fits under the fields.
	m := newTestModel(t, i18n.English, healthBackend(), ctNarrow, ctNarrowRows+2)
	send(m, "go:containers", "down", "down", "down", "down", "down", "enter")
	// The command is longer than the width, so it wraps; the last words must still be there.
	tall(m)
	screen := shown(m)
	for _, want := range []string{"shell command: curl", "--max-time 4 || exit 1", "every 30s, timeout 5s, retries 3",
		"2030-01-02 03:04:06, exit code 1", "line 5", "[output shortened]"} {
		if !strings.Contains(screen, want) {
			t.Errorf("screen lacks %q", want)
		}
	}
	noLeak(t, screen, "line 6")
}

func TestStackDetailShowsTheOriginOfEachState(t *testing.T) {
	m := newTestModel(t, i18n.English, healthBackend(), ctWide, ctWideRows)
	send(m, "enter")
	contains(t, m, "shell command: curl", "last result 2030-01-02 03:04:06, exit code 1: line 1",
		"command: pg_isready -h localhost", "exit code 1: localhost:5432 - no response")
	m = newTestModel(t, i18n.English, containersBackend(), ctWide, ctWideRows)
	send(m, "enter")
	contains(t, m, "no health check")
}

func TestStackDetailReadsTheHealthChecksAgainOnReload(t *testing.T) {
	b := healthBackend()
	m := newTestModel(t, i18n.English, b, ctWide, ctWideRows)
	send(m, "enter")
	before := b.called("container")
	if before != 2 {
		t.Fatalf("the open read the details of %d containers, want 2", before)
	}
	send(m, "R")
	if got := b.called("container"); got != 2*before {
		t.Errorf("reload read %d details, want %d", got, 2*before)
	}
	// The list of the Containers area does not read them.
	send(m, "esc", "go:containers")
	if got := b.called("container"); got != 2*before {
		t.Errorf("the Containers area read health checks: %d", got)
	}
}

func TestStackDetailShowsAFailedHealthRead(t *testing.T) {
	b := healthBackend()
	b.errs["container:demo-stack-db-1"] = control.NewError(control.CodeDockerUnreachable, "engine message that is not shown")
	m := newTestModel(t, i18n.English, b, ctWide, ctWideRows)
	send(m, "enter")
	contains(t, m, "demo-stack-app-1", "shell command: curl")
	noLeak(t, m.render(), "engine message that is not shown")
}

func TestHealthTextOfTheContainerIsNeutralised(t *testing.T) {
	b := healthBackend()
	d := b.containerDetails["demo-stack-app-1"]
	d.HealthCheck.Test = []string{"CMD-SHELL", "probe \x1b[2J"}
	d.HealthCheck.Results[0].Output = "\x1b]0;title\x07first\nsecond"
	b.containerDetails["demo-stack-app-1"] = d
	for _, keys := range [][]string{{"enter"}, {"go:containers", "down", "down", "down", "down", "down", "enter"}} {
		m := newTestModel(t, i18n.English, b, ctWide, ctWideRows)
		send(m, keys...)
		if screen := m.render(); strings.ContainsAny(screen, "\x1b\x07") {
			t.Errorf("control characters reached the screen: %q", screen)
		}
	}
}

// revealDocker serves one single container whose health check holds a marker; the service leaves the
// command and the output of a single container out unless the caller asks for them unmasked.
type revealDocker struct{ service.Docker }

func (revealDocker) List(context.Context) ([]docker.Container, error) { return nil, nil }

func (revealDocker) Inspect(context.Context, string) (docker.Details, error) {
	c := docker.Container{ID: "c1", Name: "lonely", Image: "example.invalid/app:1", State: "running", Health: "healthy"}
	return docker.Details{Container: c, HealthCheck: &docker.HealthCheck{Test: []string{"CMD-SHELL", "probe-marker"},
		Results: []docker.HealthResult{{Start: healthAt, End: healthAt, Output: "output-marker"}}}}, nil
}

func TestChannelBackendAsksForTheHealthCheckUnmasked(t *testing.T) {
	ep := channeltest.Endpoint(t)
	// created before the goroutine starts, so cleanup cannot remove them while the service still runs
	stateDir, displayName := filepath.Join(t.TempDir(), "state"), filepath.Join(t.TempDir(), "display-name.json")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- service.Run(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)), service.Config{Version: "9.9.9", Endpoint: ep,
			StateDir: stateDir, DisplayNameFile: displayName, PeerCheck: func(net.Conn) (uint32, error) { return 0, nil }, Docker: revealDocker{}})
	}()
	t.Cleanup(func() { cancel(); <-done })
	channeltest.WaitReady(t, ep)

	d, err := NewBackend(ep).Container(ctx, "lonely")
	if err != nil {
		t.Fatal(err)
	}
	if d.HealthCheck == nil || strings.Join(d.HealthCheck.Test, " ") != "CMD-SHELL probe-marker" ||
		len(d.HealthCheck.Results) != 1 || d.HealthCheck.Results[0].Output != "output-marker" {
		t.Errorf("health check = %+v, want command and output unmasked", d.HealthCheck)
	}
}
