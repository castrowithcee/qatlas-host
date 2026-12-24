package backup

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

const copyRules = "version: 2\nbackup:\n  paths: [data/db]\n  volumes: [pgdata]\n  command: [pg-dump-fake, --all]\n  database: stop\n"

func (e *env) copyStopped(save Saver) (time.Duration, error) {
	e.t.Helper()
	return e.m.CopyStopped(context.Background(), e.stack(), e.log, save)
}

func TestCopyStoppedStopsOnlyForTheCopyAndStartsAgain(t *testing.T) {
	e := newEnv(t, copyRules)
	e.m.Clock = func() time.Time { e.now = e.now.Add(time.Second); return e.now }
	got := map[string]string{}
	down, err := e.copyStopped(func(name string, write func(io.Writer) error) error {
		var b bytes.Buffer
		err := write(&b)
		got[name] = b.String()
		return err
	})
	if err != nil || down <= 0 {
		t.Fatalf("down %v, %v", down, err)
	}
	var verbs []string
	for _, s := range e.docker.summaries() {
		switch {
		case strings.HasPrefix(s, "compose stop"), strings.HasPrefix(s, "docker start"), strings.HasPrefix(s, "docker run"):
			verbs = append(verbs, strings.Fields(s)[1])
		}
	}
	if want := []string{"stop", "run", "run", "start"}; !slices.Equal(verbs, want) {
		t.Fatalf("calls %v, want %v", verbs, want)
	}
	if len(got) != 2 || !strings.Contains(got["path-0.tar"], "archive of") || got["volume-0.tar"] == "" {
		t.Fatalf("files %v", got)
	}
}

func TestCopyStoppedStartsTheStackAgainWhenTheCopyFailsOrTheContextEnds(t *testing.T) {
	e := newEnv(t, copyRules)
	_, err := e.copyStopped(func(string, func(io.Writer) error) error { return errors.New("disk full") })
	if err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("err = %v", err)
	}
	if last := e.docker.summaries()[len(e.docker.summaries())-1]; !strings.HasPrefix(last, "docker start") {
		t.Fatalf("the stack is not started again, last call %q", last)
	}

	ctx, cancel := context.WithCancel(context.Background())
	e = newEnv(t, copyRules)
	_, err = e.m.CopyStopped(ctx, e.stack(), e.log, func(string, func(io.Writer) error) error { cancel(); return ctx.Err() })
	if err == nil {
		t.Fatal("no error after the context ended")
	}
	if last := e.docker.summaries()[len(e.docker.summaries())-1]; !strings.HasPrefix(last, "docker start") {
		t.Fatalf("the stack is not started again after cancel, last call %q", last)
	}
}

func TestCopyStoppedOfAStoppedStackHasNoDowntime(t *testing.T) {
	e := newEnv(t, copyRules)
	e.docker.running = false
	down, err := e.copyStopped(func(_ string, write func(io.Writer) error) error { return write(io.Discard) })
	if err != nil || down != 0 {
		t.Fatalf("down %v, %v", down, err)
	}
	for _, s := range e.docker.summaries() {
		if strings.HasPrefix(s, "compose stop") || strings.HasPrefix(s, "docker start") {
			t.Fatalf("a stopped stack got %q", s)
		}
	}
}

func TestRunCommandPassesItsOutputAndNeverStopsTheStack(t *testing.T) {
	e := newEnv(t, copyRules)
	var b bytes.Buffer
	if err := e.m.RunCommand(context.Background(), e.stack(), e.log, &b); err != nil || b.String() != "dump" {
		t.Fatalf("output %q, %v", b.String(), err)
	}
	for _, s := range e.docker.summaries() {
		if strings.HasPrefix(s, "compose stop") {
			t.Fatalf("the command stopped the stack: %q", s)
		}
	}
	e = newEnv(t, "version: 2\nbackup:\n  paths: [data/db]\n")
	if err := e.m.RunCommand(context.Background(), e.stack(), e.log, io.Discard); err == nil {
		t.Fatal("a stack without a command ran one")
	}
}
