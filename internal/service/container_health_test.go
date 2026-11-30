package service_test

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// healthDetails is a container with a health check whose command and output hold secret.
func healthDetails(c docker.Container, secret string) docker.Details {
	c.Health = "healthy"
	at := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	return docker.Details{Container: c, HealthCheck: &docker.HealthCheck{
		Test:     []string{"CMD-SHELL", "probe --key=" + secret + " http://localhost/"},
		Interval: 30 * time.Second, Timeout: 5 * time.Second, Retries: 3,
		Results: []docker.HealthResult{{Start: at, End: at.Add(time.Second), ExitCode: 7, Output: "bad\nlogin " + secret, Truncated: true}},
	}}
}

// healthFixture serves one own, one foreign and one single container whose health check holds secret.
type healthFixture struct {
	h                    *harness
	secret               string
	own, foreign, single string
}

func newHealthFixture(t *testing.T) healthFixture {
	t.Helper()
	secret := fmt.Sprintf("pw-%d-demo", time.Now().UnixNano())
	fd := &fakeDocker{details: map[string]docker.Details{}}
	files := map[string]string{
		"leak-stack/compose.yaml": "services:\n  app:\n    image: registry.example.test/demo/app:1\n",
		"leak-stack/secrets.env":  "DEMO_PASSWORD=" + secret + "\n",
	}
	h := boundWith(t, nil, files, withDocker(fd))
	own := running("c1", "leak-stack-app-1", map[string]string{lblProject: "leak-stack", lblDir: filepath.Join(h.dir, "leak-stack")})
	foreign := running("c2", "other-web-1", map[string]string{lblProject: "other", lblDir: "/srv/other"})
	single := running("c3", "lonely", nil)
	for _, c := range []docker.Container{own, foreign, single} {
		fd.details[c.Name] = healthDetails(c, secret)
	}
	return healthFixture{h: h, secret: secret, own: own.Name, foreign: foreign.Name, single: single.Name}
}

func (f healthFixture) get(t *testing.T, name string, reveal bool) control.ContainerDetail {
	t.Helper()
	var d control.ContainerDetail
	if err := f.h.call(control.ContainerGetCommand, control.ContainerGetArgs{Name: name, Reveal: reveal}, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func healthJSON(d control.ContainerDetail) string {
	b, _ := json.Marshal(d.HealthCheck)
	return string(b)
}

func TestHealthCheckOfOwnStackIsRedacted(t *testing.T) {
	f := newHealthFixture(t)
	d := f.get(t, f.own, false)
	if d.State != control.ContainerOK || d.HealthCheck == nil || len(d.HealthCheck.Test) == 0 || d.HealthCheck.Results[0].Output == "" {
		t.Fatalf("own = %s", healthJSON(d))
	}
	if strings.Contains(healthJSON(d), f.secret) {
		t.Fatalf("own stack leaked a secret: %s", healthJSON(d))
	}
	if r := d.HealthCheck.Results[0]; r.ExitCode != 7 || !r.Truncated || strings.Contains(r.Output, "\n") || d.HealthCheck.IntervalSecs != 30 {
		t.Fatalf("own result = %+v", r)
	}
}

func TestHealthCheckOfForeignAndSingleHasNoCommandOrOutput(t *testing.T) {
	f := newHealthFixture(t)
	for _, name := range []string{f.foreign, f.single} {
		d := f.get(t, name, false)
		hc := d.HealthCheck
		if hc == nil || len(hc.Test) != 0 || len(hc.Results) != 1 || hc.Results[0].Output != "" || hc.Results[0].ExitCode != 7 || hc.Results[0].Start.IsZero() {
			t.Fatalf("%s = %s", name, healthJSON(d))
		}
		if strings.Contains(healthJSON(d), f.secret) {
			t.Fatalf("%s leaked a secret", name)
		}
	}
}

func TestRevealGivesTheHealthCheckUnredactedButControlMasked(t *testing.T) {
	f := newHealthFixture(t)
	for _, name := range []string{f.own, f.foreign, f.single} {
		d := f.get(t, name, true)
		if got := d.HealthCheck.Results[0].Output; got != "bad\uFFFDlogin "+f.secret || !strings.Contains(strings.Join(d.HealthCheck.Test, " "), f.secret) {
			t.Errorf("%s revealed = %s", name, healthJSON(d))
		}
	}
}

func TestContainerWithoutHealthCheckHasNone(t *testing.T) {
	c := running("c1", "lonely", nil)
	fd := &fakeDocker{details: map[string]docker.Details{c.Name: {Container: c}}}
	h := startWith(t, nil, withDocker(fd))
	var d control.ContainerDetail
	if err := h.call(control.ContainerGetCommand, control.ContainerGetArgs{Name: c.Name}, &d); err != nil {
		t.Fatal(err)
	}
	if d.HealthCheck != nil || d.State != control.ContainerRunning {
		t.Fatalf("detail = %+v", d)
	}
}
