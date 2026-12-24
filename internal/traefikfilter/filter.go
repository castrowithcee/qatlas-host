// Package traefikfilter lets the Docker provider of Traefik read containers without access to the Docker
// socket, which would hand it every secret and full control of the engine.
package traefikfilter

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

const (
	// Dir is the folder a proxy container mounts. The folder, not the socket, so that a running container
	// reaches the socket of a restarted service.
	Dir = routes.LabelsSocketDir
	// SocketName is the name of the socket in Dir.
	SocketName = routes.LabelsSocketName
)

const (
	// enableLabel marks the containers the proxy may see.
	enableLabel = "traefik.enable"
	// networkLabel names the network the proxy reaches a container over.
	networkLabel = "traefik.docker.network"
	projectLabel = "com.docker.compose.project"
	// proxyProject is the stack of the proxy itself.
	proxyProject = "traefik"
)

const (
	maxListBytes    = 16 << 20
	maxInspectBytes = 4 << 20
	maxEventBytes   = 1 << 20
	engineTimeout   = 30 * time.Second
)

// route is every path of the Engine API the provider reads, with the API version it may put in front.
var route = regexp.MustCompile(`^(/v1\.[0-9]{1,3})?(/_ping|/version|/events|/containers/json|/containers/([a-zA-Z0-9][a-zA-Z0-9_.-]{0,127})/json)$`)

var apiVersion = regexp.MustCompile(`^1\.[0-9]{1,3}$`)

type filter struct {
	engine *http.Client
	log    *slog.Logger
	// watched is called each time the provider starts to watch the containers.
	watched func()
}

func newFilter(dockerSocket string, log *slog.Logger, watched func()) *filter {
	return &filter{log: log, watched: watched, engine: &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", dockerSocket)
			},
			ResponseHeaderTimeout: engineTimeout,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// ServeHTTP answers the read calls of the provider and refuses everything else. Nothing of the request reaches
// the engine but the matched path; the parameters are the filter's own.
func (f *filter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m := route.FindStringSubmatch(r.URL.EscapedPath())
	ping := m != nil && m[2] == "/_ping"
	if m == nil || (r.Method != http.MethodGet && (!ping || r.Method != http.MethodHead)) {
		fail(w, http.StatusForbidden, "not allowed")
		return
	}
	version := m[1]
	switch {
	case ping:
		f.ping(w, r)
	case m[2] == "/version":
		f.version(w, r, version)
	case m[2] == "/events":
		f.events(w, r, version)
	case m[2] == "/containers/json":
		f.list(w, r, version)
	default:
		f.inspect(w, r, version, m[3])
	}
}

// get asks the engine. Only a success is returned; every other answer is replaced by a text of the filter,
// because the engine's texts name paths and objects the proxy must not learn.
func (f *filter) get(ctx context.Context, w http.ResponseWriter, path string, query url.Values) *http.Response {
	u := url.URL{Scheme: "http", Host: "docker", Path: path, RawQuery: query.Encode()}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err == nil {
		var resp *http.Response
		if resp, err = f.engine.Do(req); err == nil {
			if resp.StatusCode == http.StatusOK {
				return resp
			}
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusNotFound {
				notFound(w)
				return nil
			}
			f.log.Warn("the container engine refused a call of the proxy filter", "path", path, "status", resp.StatusCode)
		}
	}
	if err != nil {
		f.log.Warn("the proxy filter cannot reach the container engine", "path", path, "error", err)
	}
	fail(w, http.StatusBadGateway, "the container engine did not answer")
	return nil
}

// read decodes one answer of the engine into v, which names every field that may leave the filter.
func (f *filter) read(w http.ResponseWriter, r *http.Request, path string, query url.Values, limit int64, v any) bool {
	ctx, cancel := context.WithTimeout(r.Context(), engineTimeout)
	defer cancel()
	resp := f.get(ctx, w, path, query)
	if resp == nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err == nil && int64(len(body)) <= limit {
		err = json.Unmarshal(body, v)
		if err == nil {
			return true
		}
	}
	// Neither the answer nor the decoder's text is logged: they can quote secrets.
	f.log.Warn("the proxy filter cannot use an answer of the container engine", "path", path, "bytes", len(body))
	fail(w, http.StatusBadGateway, "the answer of the container engine cannot be used")
	return false
}

func (f *filter) ping(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), engineTimeout)
	defer cancel()
	resp := f.get(ctx, w, "/_ping", nil)
	if resp == nil {
		return
	}
	_ = resp.Body.Close()
	if v := resp.Header.Get("Api-Version"); apiVersion.MatchString(v) {
		w.Header().Set("Api-Version", v)
	}
	w.Header().Set("Content-Type", "text/plain")
	if r.Method == http.MethodGet {
		_, _ = io.WriteString(w, "OK")
	}
}

func fail(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"message": message})
}

// notFound is the one answer for a missing container and for one the proxy may not see.
func notFound(w http.ResponseWriter) { fail(w, http.StatusNotFound, "no such container") }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
