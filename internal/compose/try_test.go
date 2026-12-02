package compose

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// tryEngine is a rootless engine whose one container publishes port 80 at the test server.
func tryEngine(t *testing.T, srv *httptest.Server) *fakeEngine {
	t.Helper()
	host, port := hostPort(t, srv.URL)
	return &fakeEngine{
		list:    []docker.Container{svcContainer("a", "app", "running")},
		details: map[string]docker.Details{"a": {Ports: []docker.Port{{PrivatePort: 80, PublicPort: port, Protocol: "tcp", HostIP: host}}}},
	}
}

func TestTryReportsStatusAndTextHits(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/status.php" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"maintenance":false}`))
	}))
	defer srv.Close()
	k := &Checker{Containers: tryEngine(t, srv), Rootless: true}
	h := stacks.HTTPCheck{Service: "app", Port: 80, Path: "/status.php", Scheme: "http", Status: 200,
		Contains: `"maintenance":false`, Excludes: `"needsDbUpgrade":true`}
	a := k.Try(context.Background(), "demo", h)
	if a.Status != 200 || a.ContainsFound == nil || !*a.ContainsFound || a.ExcludesFound == nil || *a.ExcludesFound || a.Failure != "" {
		t.Fatalf("answer = %+v", a)
	}
	h.Path = "/other"
	if a := k.Try(context.Background(), "demo", h); a.Status != 404 || a.ContainsFound == nil || *a.ContainsFound {
		t.Fatalf("answer = %+v", a)
	}
}

func TestTryReachesOnlyTheContainerOfTheService(t *testing.T) {
	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hit = true }))
	defer srv.Close()
	k := &Checker{Containers: tryEngine(t, srv), Rootless: true}
	for name, h := range map[string]stacks.HTTPCheck{
		"another service": {Service: "db", Port: 80, Path: "/", Scheme: "http", Status: 200},
		"no service":      {URL: srv.URL, Status: 200},
		"unpublished":     {Service: "app", Port: 81, Path: "/", Scheme: "http", Status: 200},
	} {
		if a := k.Try(context.Background(), "demo", h); a.Status != 0 || a.Failure == "" {
			t.Errorf("%s: answer = %+v", name, a)
		}
	}
	if k.Try(context.Background(), "other-project", stacks.HTTPCheck{Service: "app", Port: 80, Path: "/", Scheme: "http"}).Status != 0 || hit {
		t.Error("a container of another project was reached")
	}
}

func TestRuntimePortsKeepsTCPAndPublication(t *testing.T) {
	eng := &fakeEngine{
		list: []docker.Container{svcContainer("a", "app", "running"), svcContainer("b", "db", "exited")},
		details: map[string]docker.Details{"a": {Ports: []docker.Port{{PrivatePort: 80, Protocol: "tcp"},
			{PrivatePort: 53, Protocol: "udp"}, {PrivatePort: 81, PublicPort: 8081, Protocol: "tcp"}}}},
	}
	got, err := RuntimePorts(context.Background(), eng, "demo", []string{"app", "db"})
	want := []stacks.RuntimePort{{Port: 80}, {Port: 81, Published: true}}
	if err != nil || !reflect.DeepEqual(got["app"], want) || len(got["db"]) != 0 {
		t.Fatalf("ports = %+v, %v", got, err)
	}
}
