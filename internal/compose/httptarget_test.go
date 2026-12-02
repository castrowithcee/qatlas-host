package compose

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

type fakeEngine struct {
	list    []docker.Container
	details map[string]docker.Details
	err     error
}

func (f *fakeEngine) List(context.Context) ([]docker.Container, error) { return f.list, f.err }
func (f *fakeEngine) Inspect(_ context.Context, id string) (docker.Details, error) {
	return f.details[id], nil
}

func svcContainer(id, service, state string) docker.Container {
	return docker.Container{ID: id, State: state, Labels: map[string]string{labelProject: "demo", labelService: service}}
}

func hostPort(t *testing.T, addr string) (string, int) {
	t.Helper()
	h, p, err := net.SplitHostPort(strings.TrimPrefix(strings.TrimPrefix(addr, "http://"), "https://"))
	if err != nil {
		t.Fatal(err)
	}
	n, _ := strconv.Atoi(p)
	return h, n
}

func TestTargetsResolvePerEngine(t *testing.T) {
	check := stacks.HTTPCheck{Service: "app", Port: 8080, Path: "/health", Scheme: "http"}
	eng := &fakeEngine{
		list: []docker.Container{svcContainer("a", "app", "running"), svcContainer("b", "app", "running"),
			svcContainer("c", "app", "exited"), svcContainer("d", "db", "running")},
		details: map[string]docker.Details{
			"a": {Networks: []docker.Network{{Name: "z_net", IPAddress: "10.0.0.9"}, {Name: "demo_default", IPAddress: "172.18.0.2"}}},
			"b": {Networks: []docker.Network{{Name: "demo_default", IPAddress: "172.18.0.3"}}},
		},
	}
	k := &Checker{Containers: eng}
	got, err := k.targets(context.Background(), "demo", check)
	if err != nil || strings.Join(got, " ") != "http://172.18.0.2:8080/health http://172.18.0.3:8080/health" {
		t.Fatalf("system: %v, %v", got, err)
	}

	eng.details["a"] = docker.Details{Networks: []docker.Network{{Name: "host"}}}
	got, err = k.targets(context.Background(), "demo", stacks.HTTPCheck{Service: "app", Port: 8080, Scheme: "https"})
	if err != nil || got[0] != "https://127.0.0.1:8080/" {
		t.Fatalf("host mode: %v, %v", got, err)
	}

	eng.list = eng.list[:1]
	k.Rootless = true
	eng.details["a"] = docker.Details{Ports: []docker.Port{{PrivatePort: 8080, PublicPort: 18080, Protocol: "tcp", HostIP: "0.0.0.0"}}}
	got, err = k.targets(context.Background(), "demo", check)
	if err != nil || got[0] != "http://127.0.0.1:18080/health" {
		t.Fatalf("rootless: %v, %v", got, err)
	}
	eng.details["a"] = docker.Details{Ports: []docker.Port{{PrivatePort: 8080}}}
	if _, err = k.targets(context.Background(), "demo", check); err == nil || !strings.Contains(err.Error(), "not published") {
		t.Fatalf("rootless without published port: %v", err)
	}
}

func TestTargetsRedWithAReason(t *testing.T) {
	check := stacks.HTTPCheck{Service: "app", Port: 80}
	for _, c := range []struct {
		name string
		k    *Checker
		want string
	}{
		{"no engine", &Checker{}, "container engine"},
		{"no container", &Checker{Containers: &fakeEngine{list: []docker.Container{svcContainer("c", "app", "exited")}}}, "no running container"},
		{"other project", &Checker{Containers: &fakeEngine{list: []docker.Container{{ID: "x", State: "running", Labels: map[string]string{labelProject: "other", labelService: "app"}}}}}, "no running container"},
		{"list fails", &Checker{Containers: &fakeEngine{err: errors.New("secret detail")}}, "cannot be listed"},
		{"no address", &Checker{Containers: &fakeEngine{list: []docker.Container{svcContainer("a", "app", "running")}, details: map[string]docker.Details{"a": {}}}}, "no network address"},
	} {
		_, err := c.k.targets(context.Background(), "demo", check)
		if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
	}
}

func TestReadyByServiceNeedsEveryContainer(t *testing.T) {
	var up, down atomic.Int32
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { up.Add(1) }))
	defer good.Close()
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { down.Add(1); w.WriteHeader(503) }))
	defer bad.Close()
	gh, gp := hostPort(t, good.URL)
	bh, bp := hostPort(t, bad.URL)
	eng := &fakeEngine{list: []docker.Container{svcContainer("a", "app", "running"), svcContainer("b", "app", "running")},
		details: map[string]docker.Details{
			"a": {Ports: []docker.Port{{PrivatePort: 80, PublicPort: gp, Protocol: "tcp", HostIP: gh}}},
			"b": {Ports: []docker.Port{{PrivatePort: 80, PublicPort: bp, Protocol: "tcp", HostIP: bh}}}}}
	k := &Checker{Containers: eng, Rootless: true}
	h := stacks.HTTPCheck{Service: "app", Port: 80, Status: 200, RequestTimeout: time.Minute}
	if k.Ready(context.Background(), "demo", h) {
		t.Error("one red container must make the check red")
	}
	eng.list = eng.list[:1]
	if !k.Ready(context.Background(), "demo", h) {
		t.Error("a green container must be ready")
	}
	if k.Ready(context.Background(), "other", h) {
		t.Error("a project without container must be red")
	}
}

func TestHTTPSByServiceSkipsTheCertificateCheck(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	h, p := hostPort(t, srv.URL)
	eng := &fakeEngine{list: []docker.Container{svcContainer("a", "app", "running")},
		details: map[string]docker.Details{"a": {Ports: []docker.Port{{PrivatePort: 443, PublicPort: p, HostIP: h}}}}}
	k := &Checker{Containers: eng, Rootless: true}
	check := stacks.HTTPCheck{Service: "app", Port: 443, Scheme: "https", Status: 200, RequestTimeout: time.Minute}
	if !k.Ready(context.Background(), "demo", check) {
		t.Error("https with a self-signed certificate must pass")
	}
	// A URL keeps the certificate check.
	if k.Ready(context.Background(), "demo", stacks.HTTPCheck{URL: srv.URL, Status: 200, RequestTimeout: time.Minute}) {
		t.Error("an https URL must still verify the certificate")
	}
}
