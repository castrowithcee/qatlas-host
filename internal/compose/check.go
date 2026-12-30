package compose

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// Defaults of the health check.
const (
	DefaultContainerDeadline = 2 * time.Minute
	DefaultPollInterval      = 2 * time.Second

	// maxProbeBody bounds what is read of an HTTP check response; the start of it is judged for the contains and excludes texts.
	maxProbeBody = 64 << 10
)

// Container is the state of one container of the project as `docker compose ps` reports it.
type Container struct {
	ID       string `json:"ID"`
	Image    string `json:"Image"`
	Name     string `json:"Name"`
	Service  string `json:"Service"`
	State    string `json:"State"`
	Health   string `json:"Health"`
	ExitCode int    `json:"ExitCode"`
	Labels   string `json:"Labels"`

	finished, working bool // see markOneShots
}

func (c Container) String() string {
	name := c.Service
	if name == "" {
		name = c.Name
	}
	if c.finished {
		return name + "=finished"
	}
	if c.working {
		return name + "=" + c.State + "/unfinished"
	}
	if c.Health != "" {
		return name + "=" + c.State + "/" + c.Health
	}
	return name + "=" + c.State
}

// isReady reports whether the container runs and, when it has a healthcheck, is healthy, or, for a one-shot another
// service waits for, is finished.
func (c Container) isReady() bool {
	return c.finished || !c.working && c.State == "running" && (c.Health == "" || c.Health == "healthy")
}

// Ps lists every container of the project, stopped ones included.
func (x *Executor) Ps(ctx context.Context, st stacks.Stack, log Logger) ([]Container, error) {
	c, err := x.command(st, st.Name, maxPSOutput, "ps", "--all", "--format", "json")
	if err != nil {
		return nil, err
	}
	// Only standard output is the listing; a warning of Compose on standard error would break the JSON.
	buf := &limitBuffer{limit: maxPSOutput}
	c.Stdout = buf
	_, err = x.runLive(ctx, log, c, orDefault(x.PSTimeout, DefaultPSTimeout), "ps")
	if err != nil {
		return nil, err
	}
	if buf.over {
		return nil, errors.New("docker compose ps: the container listing is too large")
	}
	return parsePS(buf.b.Bytes())
}

// parsePS reads both shapes Compose emits: one JSON object per line, or one array.
func parsePS(out []byte) ([]Container, error) {
	out = bytes.TrimSpace(out)
	if len(out) == 0 {
		return nil, nil
	}
	var cs []Container
	if out[0] == '[' {
		if err := json.Unmarshal(out, &cs); err != nil {
			return nil, errors.New("docker compose ps: unexpected output")
		}
		return cs, nil
	}
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var c Container
		if err := dec.Decode(&c); errors.Is(err, io.EOF) {
			return cs, nil
		} else if err != nil {
			return nil, errors.New("docker compose ps: unexpected output")
		}
		cs = append(cs, c)
	}
}

// judge decides whether the containers are up. ready means all run or are finished and every running container with a
// healthcheck is healthy; fatal is a state that cannot become ready by waiting.
func judge(cs []Container) (ready bool, fatal error, summary string) {
	if len(cs) == 0 {
		return false, nil, "no containers"
	}
	sort.Slice(cs, func(i, j int) bool { return cs[i].String() < cs[j].String() })
	parts := make([]string, len(cs))
	ready = true
	for i, c := range cs {
		parts[i] = c.String()
		switch {
		case c.finished:
		case c.State == "exited" || c.State == "dead":
			fatal = errors.Join(fatal, fmt.Errorf("container %s exited with code %d", c.String(), c.ExitCode))
		case c.Health == "unhealthy":
			fatal = errors.Join(fatal, fmt.Errorf("container %s is unhealthy", c.String()))
		}
		if !c.isReady() {
			ready = false
		}
	}
	return ready, fatal, strings.Join(parts, " ")
}

// Checker decides when a deployed stack counts as healthy. Exec is required; the rest has defaults.
type Checker struct {
	Exec *Executor
	// Deadline is how long containers may take to become ready; zero means DefaultContainerDeadline.
	Deadline time.Duration
	// Interval is the pause between two polls; zero means DefaultPollInterval.
	Interval time.Duration
	// Inspect reads the healthcheck of a container that still reports starting, so the check waits for its
	// first probe within the time left for the run. Nil keeps the plain Deadline.
	Inspect Inspector
	// Now and Sleep are the clock; tests replace them. Sleep returns the context's error when it ends first.
	Now   func() time.Time
	Sleep func(ctx context.Context, d time.Duration) error
	// Containers resolves the service of an HTTP check to container addresses; nil makes such a check red.
	Containers ContainerReader
	// Rootless says the engine is rootless: a check reaches a container only through its published port.
	Rootless bool
	// HTTPClient performs the HTTP check. Redirects are never followed and the proxy variables are ignored
	// unless a client is set here.
	HTTPClient *http.Client
}

func (k *Checker) now() time.Time {
	if k.Now != nil {
		return k.Now()
	}
	return time.Now()
}

func (k *Checker) sleep(ctx context.Context, d time.Duration) error {
	if k.Sleep != nil {
		return k.Sleep(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (k *Checker) interval() time.Duration { return orDefault(k.Interval, DefaultPollInterval) }

// Check applies the check rules of the stack: containers (default on) and the optional HTTP probe.
func (k *Checker) Check(ctx context.Context, st stacks.Stack, log Logger) error {
	rules := stacks.Check{Containers: true}
	if st.Rules != nil {
		rules = st.Rules.Check
	}
	if rules.Containers {
		if err := k.checkContainers(ctx, st, log); err != nil {
			return err
		}
	}
	if rules.HTTP != nil {
		return k.checkHTTP(ctx, st.Name, *rules.HTTP, log)
	}
	return nil
}

// checkContainers waits until the containers of the stack but those with the IDs off are up.
func (k *Checker) checkContainers(ctx context.Context, st stacks.Stack, log Logger, off ...string) error {
	deadline := k.now().Add(orDefault(k.Deadline, DefaultContainerDeadline))
	var ready time.Duration
	if st.Rules != nil && st.Rules.Check.HTTP != nil {
		ready = st.Rules.Check.HTTP.ReadyWithin
	}
	wait := k.newProbeLimit(ctx, ready)
	once := k.Exec.oneShotsOnce(ctx, st, log)
	for {
		cs, err := k.Exec.Ps(ctx, st, log)
		if err != nil {
			return err
		}
		all := len(cs)
		if cs = slices.DeleteFunc(cs, func(c Container) bool { return slices.Contains(off, c.ID) }); len(cs) == 0 && all > 0 {
			log.Printf("containers: all of them are left off")
			return nil
		}
		markOneShots(cs, once)
		ready, fatal, summary := judge(cs)
		log.Printf("containers: %s", summary)
		if fatal != nil {
			return fatal
		}
		if ready {
			return nil
		}
		if k.Inspect != nil {
			if deadline, err = k.waitForProbes(ctx, cs, deadline, log, wait); err != nil {
				return err
			}
		}
		if !k.now().Before(deadline) {
			return fmt.Errorf("containers not ready in time: %s", summary)
		}
		if err := k.sleep(ctx, k.interval()); err != nil {
			return fmt.Errorf("canceled while waiting for containers (%s): %w", summary, err)
		}
	}
}

// notReadyError is the HTTP check that stayed red until its time ran out: the containers run, but the application
// does not answer as wanted. It matches engine.ErrNotReady.
type notReadyError struct{ error }

func (e notReadyError) Unwrap() []error { return []error{e.error, engine.ErrNotReady} }

// client makes the HTTP client; insecure skips the certificate check, for the https check of a container,
// which mostly signs for itself.
func (k *Checker) client(insecure bool) *http.Client {
	var c http.Client
	if k.HTTPClient != nil {
		c = *k.HTTPClient
	} else {
		t := http.DefaultTransport.(*http.Transport).Clone()
		t.Proxy = nil
		if insecure {
			t.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} // #nosec G402 -- the target is a container of the own stack
		}
		c.Transport = t
	}
	// The first status is judged as the server sends it; a redirect is never followed.
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &c
}

// checkHTTP polls the address of the stack settings, resolved anew for each request, until it answers with the wanted status and texts; ready_within is
// the whole time allowed for the check, request_timeout the time of one request. A run that is canceled or runs
// out of time while it polls counts as not ready too.
func (k *Checker) checkHTTP(ctx context.Context, project string, h stacks.HTTPCheck, log Logger) error {
	if h.Service == "" && !absoluteHTTP(h.URL) {
		return errors.New("http check: the URL is not an absolute http or https URL")
	}
	client := k.client(h.Service != "" && h.Scheme == stacks.SchemeHTTPS)
	deadline := k.now().Add(h.ReadyWithin)
	for {
		last := k.probeAll(ctx, client, project, h)
		if last == nil {
			log.Printf("http check: %s answered %d", h.Target(), h.Status)
			return nil
		}
		log.Printf("http check: %v", last)
		if !k.now().Before(deadline) {
			return notReadyError{fmt.Errorf("http check failed: %w", last)}
		}
		if err := k.sleep(ctx, k.interval()); err != nil {
			return notReadyError{fmt.Errorf("canceled during the http check (%v): %w", last, err)}
		}
	}
}

// Ready makes one request of the HTTP check h, bounded by its request_timeout, and tells whether the
// stack answered with the wanted status and texts. Nothing of the answer is returned or logged.
func (k *Checker) Ready(ctx context.Context, project string, h stacks.HTTPCheck) bool {
	c := k.client(h.Service != "" && h.Scheme == stacks.SchemeHTTPS)
	// The client is made per call; a kept connection would only wait for its idle timeout.
	defer c.CloseIdleConnections()
	return (h.Service != "" || absoluteHTTP(h.URL)) && k.probeAll(ctx, c, project, h) == nil
}

// probeAll resolves the check and requests every container it names; the first red one is the answer.
func (k *Checker) probeAll(ctx context.Context, client *http.Client, project string, h stacks.HTTPCheck) error {
	urls, err := k.targets(ctx, project, h)
	if err != nil {
		return err
	}
	for _, u := range urls {
		if err := probe(ctx, client, h, u, h.RequestTimeout); err != nil {
			return err
		}
	}
	return nil
}

func absoluteHTTP(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// probe performs one GET. The error text names the status or the cause, never the URL again.
func probe(ctx context.Context, client *http.Client, h stacks.HTTPCheck, target string, timeout time.Duration) error {
	rctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(rctx, http.MethodGet, target, nil)
	if err != nil {
		return errors.New("invalid request")
	}
	resp, err := client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != h.Status {
		return fmt.Errorf("status %d, want %d", resp.StatusCode, h.Status)
	}
	// The body is untrusted: it is only searched, and no error text carries any of it.
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxProbeBody))
	if err != nil {
		return errors.New("reading the response failed")
	}
	if h.Contains != "" && !bytes.Contains(body, []byte(h.Contains)) {
		return errors.New("the response does not contain the expected text")
	}
	if h.Excludes != "" && bytes.Contains(body, []byte(h.Excludes)) {
		return errors.New("the response contains the excluded text")
	}
	return nil
}
