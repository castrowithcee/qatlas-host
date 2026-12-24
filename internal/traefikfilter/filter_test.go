package traefikfilter

import (
	"bufio"
	"context"
	"crypto/rand"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// secret stands for everything the filter must not hand out.
var secret = rand.Text()

var listBody = `[
 {"Id":"aaa","Names":["/web"],"State":"running","Command":"run ` + secret + `","Mounts":[{"Source":"/` + secret + `"}],
  "NetworkSettings":{"Networks":{"edge":{"NetworkID":"` + secret + `"}}},
  "Labels":{"traefik.enable":"true","traefik.http.routers.web.rule":"Host(x)","com.docker.compose.project":"p","com.docker.compose.service":"web","other.token":"` + secret + `"}},
 {"Id":"ccc","Names":["/old"],"State":"running","Labels":{"traefik.enable":"true","com.docker.compose.project":"q"},"NetworkSettings":{"Networks":{"q_default":{}}}},
 {"Id":"bbb","Names":["/db"],"State":"running","Labels":{"traefik.enable":"false"}}]`

var inspectBody = `{"Id":"aaa","Name":"/web","Args":["` + secret + `"],"Mounts":[{"Source":"/` + secret + `"}],"Image":"` + secret + `","Unknown":"` + secret + `",
 "State":{"Status":"running","Error":"` + secret + `","Health":{"Status":"healthy","Log":[{"Output":"` + secret + `"}]}},
 "HostConfig":{"NetworkMode":"n","Binds":["` + secret + `"]},
 "Config":{"Env":["P=` + secret + `"],"Cmd":["` + secret + `"],"Labels":{"traefik.enable":"true","other.token":"` + secret + `"}},
 "NetworkSettings":{"SandboxKey":"` + secret + `","Ports":{"80/tcp":[{"HostIp":"0.0.0.0","HostPort":"8080"}]},
  "Networks":{"n":{"NetworkID":"nid","IPAddress":"172.20.0.2","DriverOpts":{"k":"` + secret + `"}}}}}`

var eventsBody = `{"Type":"container","Action":"exec_start: sh -c ` + secret + `","Actor":{"ID":"aaa","Attributes":{"traefik.enable":"true"}}}
{"Type":"container","Action":"start","Actor":{"ID":"bbb","Attributes":{}}}
{"Type":"network","Action":"start","Actor":{"ID":"n","Attributes":{"traefik.enable":"true"}}}
{"Type":"container","Action":"die","from":"` + secret + `","Actor":{"ID":"aaa","Attributes":{"traefik.enable":"true","image":"` + secret + `"}},"time":1}
`

// fakeEngine serves a Docker socket and records every request that reaches it.
type fakeEngine struct {
	socket string
	mu     sync.Mutex
	calls  []string
}

func startEngine(t *testing.T) *fakeEngine {
	t.Helper()
	e := &fakeEngine{socket: filepath.Join(t.TempDir(), "e.sock")}
	l, err := net.Listen("unix", e.socket)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		e.calls = append(e.calls, r.Method+" "+r.URL.RequestURI())
		e.mu.Unlock()
		p := strings.TrimPrefix(r.URL.Path, "/v1.50")
		switch p {
		case "/_ping":
			w.Header().Set("Api-Version", "1.50")
		case "/version":
			_, _ = io.WriteString(w, `{"Version":"29.0","ApiVersion":"1.50","KernelVersion":"`+secret+`"}`)
		case "/containers/json":
			_, _ = io.WriteString(w, listBody)
		case "/containers/aaa/json":
			_, _ = io.WriteString(w, inspectBody)
		case "/containers/bbb/json":
			_, _ = io.WriteString(w, `{"Id":"bbb","Config":{"Labels":{},"Env":["`+secret+`"]}}`)
		case "/containers/broken/json":
			http.Error(w, secret, http.StatusInternalServerError)
		case "/containers/garbled/json":
			_, _ = io.WriteString(w, `{"Id":1,"x":"`+secret)
		case "/events":
			_, _ = io.WriteString(w, eventsBody)
		default:
			http.Error(w, "No such container: "+secret, http.StatusNotFound)
		}
	})}
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() { _ = srv.Close() })
	return e
}

// serve starts the filter on dir and returns the function that stops it.
func serve(t *testing.T, dir, engine string) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, dir, engine, slog.New(slog.DiscardHandler), func() {}) }()
	stop = sync.OnceFunc(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(stop)
	testwait.Until(t, 10*time.Second, "the socket of the filter", func() bool {
		c, err := net.Dial("unix", filepath.Join(dir, SocketName))
		if err != nil {
			return false
		}
		_ = c.Close()
		return true
	})
	return stop
}

func call(t *testing.T, dir, method, target string) (int, http.Header, string) {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(context.Context, string, string) (net.Conn, error) {
		return net.Dial("unix", filepath.Join(dir, SocketName))
	}}}
	req, err := http.NewRequest(method, "http://docker"+target, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(bufio.NewReader(resp.Body))
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, resp.Header, string(body)
}

func TestReadCallsOfTheProvider(t *testing.T) {
	engine, dir := startEngine(t), filepath.Join(t.TempDir(), "d")
	serve(t, dir, engine.socket)
	for _, c := range []struct {
		method, target string
		want           []string
	}{
		{"HEAD", "/_ping", nil},
		{"GET", "/v1.50/_ping", []string{"OK"}},
		{"GET", "/v1.50/version", []string{`"ApiVersion":"1.50"`}},
		{"GET", "/v1.50/containers/json?all=1&size=1", []string{`"Id":"aaa"`, "traefik.http.routers.web.rule", "com.docker.compose.service"}},
		{"GET", "/containers/aaa/json?size=1", []string{`"IPAddress":"172.20.0.2"`, `"HostPort":"8080"`, `"NetworkMode":"n"`, `"Status":"healthy"`}},
		{"GET", "/v1.50/events?since=1", []string{`"Action":"die"`}},
	} {
		status, header, body := call(t, dir, c.method, c.target)
		if status != http.StatusOK {
			t.Errorf("%s %s: status %d %s", c.method, c.target, status, body)
		}
		if strings.HasSuffix(c.target, "_ping") && header.Get("Api-Version") != "1.50" {
			t.Errorf("%s %s: no API version", c.method, c.target)
		}
		for _, w := range c.want {
			if !strings.Contains(body, w) {
				t.Errorf("%s %s: %s lacks %s", c.method, c.target, body, w)
			}
		}
		for _, bad := range []string{secret, "bbb", `"Env"`, `"Cmd"`, `"Mounts"`, `"Unknown"`, `"Attributes"`, "exec_start", `"Type":"network"`} {
			if strings.Contains(body, bad) {
				t.Errorf("%s %s: leaked %s in %s", c.method, c.target, bad, body)
			}
		}
	}
	for _, sent := range engine.calls {
		if strings.Contains(sent, "size=") || strings.Contains(sent, "since=") || !strings.HasPrefix(sent, "GET ") {
			t.Errorf("passed on to the engine: %s", sent)
		}
	}
}

func TestRefusedAndHiddenCalls(t *testing.T) {
	engine, dir := startEngine(t), filepath.Join(t.TempDir(), "d")
	serve(t, dir, engine.socket)
	for _, c := range []struct{ method, target string }{
		{"POST", "/containers/create"}, {"POST", "/containers/aaa/start"}, {"DELETE", "/containers/aaa"},
		{"POST", "/containers/json"}, {"HEAD", "/containers/json"}, {"PUT", "/containers/aaa/json"},
		{"GET", "/containers/aaa/logs"}, {"GET", "/containers/aaa/archive"}, {"GET", "/images/json"},
		{"GET", "/info"}, {"GET", "/networks"}, {"GET", "/secrets"}, {"GET", "/v2.0/version"},
		{"GET", "/containers/../json"}, {"GET", "/containers/aaa%2Fexport/json"}, {"GET", "//containers/json"},
		{"GET", "/containers/json/"}, {"GET", "/_ping/../info"}, {"OPTIONS", "/_ping"},
	} {
		if status, _, _ := call(t, dir, c.method, c.target); status != http.StatusForbidden {
			t.Errorf("%s %s: status %d, want 403", c.method, c.target, status)
		}
	}
	if len(engine.calls) != 0 {
		t.Errorf("refused calls reached the engine: %v", engine.calls)
	}
	for target, want := range map[string]int{
		"/containers/bbb/json": 404, "/containers/none/json": 404,
		"/containers/broken/json": 502, "/containers/garbled/json": 502,
	} {
		status, _, body := call(t, dir, "GET", target)
		if status != want || strings.Contains(body, secret) {
			t.Errorf("%s: %d %s, want %d", target, status, body, want)
		}
	}
}

func TestEngineGone(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "d")
	serve(t, dir, filepath.Join(t.TempDir(), "gone.sock"))
	if status, _, _ := call(t, dir, "GET", "/containers/json"); status != http.StatusBadGateway {
		t.Errorf("status %d, want 502", status)
	}
}

func TestRestartKeepsTheFolderAndRepairsItsMode(t *testing.T) {
	engine, dir := startEngine(t), filepath.Join(t.TempDir(), "d")
	// As Docker makes a missing folder of a mount.
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	inode := func() uint64 {
		info, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o700 {
			t.Errorf("mode of the folder: %v", info.Mode())
		}
		return info.Sys().(*syscall.Stat_t).Ino
	}
	stop := serve(t, dir, engine.socket)
	first := inode()
	stop()
	// A socket a killed service left.
	left, err := net.Listen("unix", filepath.Join(dir, SocketName))
	if err != nil {
		t.Fatal(err)
	}
	left.(*net.UnixListener).SetUnlinkOnClose(false)
	_ = left.Close()
	serve(t, dir, engine.socket)
	if inode() != first {
		t.Error("the folder was made again")
	}
	if status, _, _ := call(t, dir, "GET", "/_ping"); status != http.StatusOK {
		t.Errorf("status %d after the restart", status)
	}
	if err := Serve(context.Background(), dir, engine.socket, slog.New(slog.DiscardHandler), func() {}); err == nil {
		t.Error("a second filter took over a served socket")
	}
}

func TestContainersFromBeforeTheLabelsWereReadStayHidden(t *testing.T) {
	for name, c := range map[string]struct {
		labels   map[string]string
		networks []string
		want     bool
	}{
		"own network only":          {map[string]string{projectLabel: "shop"}, []string{"shop_default"}, true},
		"network of a route":        {map[string]string{projectLabel: "shop"}, []string{"edge", "qhost-proxy-shop"}, true},
		"rolled out":                {map[string]string{projectLabel: "shop", "traefik.docker.network": "qhost-proxy-shop"}, []string{"shop_default", "qhost-proxy-shop"}, false},
		"network the user names":    {map[string]string{projectLabel: "shop", "traefik.docker.network": "edge"}, []string{"shop_default"}, false},
		"network of the user":       {map[string]string{projectLabel: "shop"}, []string{"traefik_default"}, false},
		"network of the host":       {map[string]string{projectLabel: "shop"}, []string{"host"}, false},
		"stack of the proxy itself": {map[string]string{projectLabel: "traefik"}, []string{"traefik_default"}, false},
		"no stack":                  {nil, []string{"bridge"}, false},
	} {
		networks := map[string]*network{}
		for _, n := range c.networks {
			networks[n] = nil
		}
		if got := waiting(c.labels, networks); got != c.want {
			t.Errorf("%s: hidden %v, want %v", name, got, c.want)
		}
	}
}

func TestAProxyThatStartsToWatchIsReported(t *testing.T) {
	watched := 0
	f := newFilter(startEngine(t).socket, slog.New(slog.DiscardHandler), func() { watched++ })
	defer f.engine.CloseIdleConnections()
	for _, path := range []string{"/containers/json", "/events"} {
		srv := httptest.NewServer(f)
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		srv.Close()
	}
	if watched != 1 {
		t.Errorf("reported %d times, want once for the events alone", watched)
	}
}
