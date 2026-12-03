package compose

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

const (
	idWeb = "aaaaaaaaaaaa"
	idDB  = "bbbbbbbbbbbb"
	idOK  = "cccccccccccc"
)

// diagRunner answers ps with a fixed listing and docker logs and container inspect from the maps.
type diagRunner struct {
	ps      string
	logs    map[string]string
	inspect map[string]string
	fail    map[string]error // by container id
	calls   []Command
}

func (r *diagRunner) Run(_ context.Context, c Command) (Result, error) {
	r.calls = append(r.calls, c)
	if c.Name == "docker" && len(c.Args) > 0 && c.Args[0] != "compose" {
		id := c.Args[len(c.Args)-1]
		if err := r.fail[id]; err != nil {
			return Result{}, err
		}
		if c.Args[0] == "logs" {
			return Result{Output: []byte(r.logs[id])}, nil
		}
		return Result{Output: []byte(r.inspect[id])}, nil
	}
	if commandVerb(c.Args) == "ps" {
		if err := r.fail["ps"]; err != nil {
			return Result{}, err
		}
		_, _ = fmt.Fprint(c.Stdout, r.ps)
	}
	return Result{}, nil
}

const diagPS = `{"ID":"` + idWeb + `","Service":"web","State":"running","Health":"unhealthy"}
{"ID":"` + idDB + `","Service":"db","State":"exited","ExitCode":1}
{"ID":"` + idOK + `","Service":"cache","State":"running","Health":"healthy"}`

func diagnoseWith(t *testing.T, r *diagRunner) string {
	t.Helper()
	d, _ := newDeployer(&fakeRunner{})
	d.Exec.Runner = r
	log := &fakeLog{}
	d.Exec.diagnose(context.Background(), newStack(t, false), log)
	return log.text()
}

func (r *diagRunner) docker(verb string) (n int) {
	for _, c := range r.calls {
		if len(c.Args) > 0 && c.Args[0] == verb {
			n++
		}
	}
	return n
}

func TestDiagnoseWritesOnlyNotReadyContainersWithLogAndHealthcheck(t *testing.T) {
	r := &diagRunner{ps: diagPS,
		logs:    map[string]string{idWeb: "web line 1\nweb line 2", idDB: "db crashed", idOK: "must not appear"},
		inspect: map[string]string{idWeb: `[{"Output":"old"},{"Output":"curl: (7) refused\n"}]`}}
	text := diagnoseWith(t, r)
	for _, want := range []string{"container web=running/unhealthy", "  web line 2", "container db=exited", "  db crashed",
		"last healthcheck output", "  curl: (7) refused"} {
		if !strings.Contains(text, want) {
			t.Fatalf("log lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "must not appear") || strings.Contains(text, "cache=") || strings.Contains(text, "old") {
		t.Fatalf("log has too much:\n%s", text)
	}
	if r.docker("logs") != 2 || r.docker("container") != 1 {
		t.Fatalf("calls: %d logs, %d inspect", r.docker("logs"), r.docker("container"))
	}
}

func TestDiagnoseBoundsLinesAndBytesWithANote(t *testing.T) {
	var lines []string
	for i := 0; i < 50; i++ {
		lines = append(lines, fmt.Sprintf("line %d", i))
	}
	r := &diagRunner{ps: diagPS, logs: map[string]string{idDB: strings.Join(lines, "\n"), idWeb: strings.Repeat("x", 20<<10)},
		inspect: map[string]string{idWeb: `[]`}}
	text := diagnoseWith(t, r)
	if !strings.Contains(text, "older lines omitted, limit 30 lines") || !strings.Contains(text, "line 49") ||
		strings.Contains(text, "line 19\n") {
		t.Fatalf("lines not bounded:\n%s", text)
	}
	if !strings.Contains(text, "older output omitted, limit 8192 bytes") || strings.Contains(text, strings.Repeat("x", 8<<10+1)) {
		t.Fatalf("bytes not bounded:\n%s", text)
	}
	if want := "--tail 31"; !strings.Contains(strings.Join(r.calls[1].Args, " "), want) {
		t.Fatalf("args %v lack %q", r.calls[1].Args, want)
	}
}

func TestDiagnoseBoundsTheNumberOfContainers(t *testing.T) {
	var ps []string
	for i := 0; i < 12; i++ {
		ps = append(ps, fmt.Sprintf(`{"ID":"%012x","Service":"s%02d","State":"exited"}`, i+1, i))
	}
	r := &diagRunner{ps: strings.Join(ps, "\n")}
	text := diagnoseWith(t, r)
	if r.docker("logs") != 8 || !strings.Contains(text, "12 containers are not ready, showing the first 8") {
		t.Fatalf("%d logs calls:\n%s", r.docker("logs"), text)
	}
}

func TestDiagnoseReadFailureIsALineAndTheNextContainerIsRead(t *testing.T) {
	r := &diagRunner{ps: diagPS, fail: map[string]error{idWeb: errors.New("no such container")},
		logs: map[string]string{idDB: "db crashed"}}
	text := diagnoseWith(t, r)
	if !strings.Contains(text, "the log cannot be read") || !strings.Contains(text, "  db crashed") {
		t.Fatalf("log:\n%s", text)
	}
}

func TestDiagnoseWithoutContainerListWritesOneLine(t *testing.T) {
	text := diagnoseWith(t, &diagRunner{fail: map[string]error{"ps": errors.New("daemon down")}})
	if !strings.Contains(text, "the containers cannot be listed") {
		t.Fatalf("log:\n%s", text)
	}
}

func TestDiagnoseSkipsAContainerWithoutUsableID(t *testing.T) {
	r := &diagRunner{ps: `{"ID":"--all","Service":"web","State":"exited"}`}
	text := diagnoseWith(t, r)
	if r.docker("logs") != 0 || !strings.Contains(text, "no usable id") {
		t.Fatalf("log:\n%s", text)
	}
}

func TestDiagnoseKeepsContainerTextOutOfFormatsAndInOneIndentedBlock(t *testing.T) {
	r := &diagRunner{ps: `{"ID":"` + idDB + `","Service":"db","State":"exited"}`,
		logs: map[string]string{idDB: "100%s %d\nbackup 20260101T000000Z-abcdef12"}}
	text := diagnoseWith(t, r)
	if !strings.Contains(text, "  100%s %d") || !strings.Contains(text, "\n  backup 2026") {
		t.Fatalf("log:\n%s", text)
	}
}
