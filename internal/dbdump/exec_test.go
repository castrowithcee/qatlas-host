package dbdump

import (
	"bytes"
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/compose"
)

type fakeRunner struct {
	got compose.Command
	err error
}

func (f *fakeRunner) Run(_ context.Context, c compose.Command) (compose.Result, error) {
	f.got = c
	if f.err != nil {
		return compose.Result{Output: []byte("pg_dumpall: error: connection failed\n")}, f.err
	}
	_, err := io.WriteString(c.Stdout, "-- dump")
	return compose.Result{}, err
}

func TestDockerExecRunsTheConstantCommandInTheContainerOnly(t *testing.T) {
	r := &fakeRunner{}
	var out bytes.Buffer
	id := "0123456789abcdef"
	if err := dockerExec(context.Background(), r, []string{"PATH=/bin"}, id, Command(PostgreSQL), nil, &out); err != nil {
		t.Fatal(err)
	}
	want := append([]string{"exec", id}, Command(PostgreSQL)...)
	if r.got.Name != "docker" || !slices.Equal(r.got.Args, want) || out.String() != "-- dump" {
		t.Fatalf("ran %s %q, out %q", r.got.Name, r.got.Args, out.String())
	}
}

func TestDockerExecRefusesAnyContainerButAnIDAndNamesTheError(t *testing.T) {
	r := &fakeRunner{}
	for _, bad := range []string{"--privileged", "demo-db-1", "0123456789AB", ""} {
		if err := dockerExec(context.Background(), r, nil, bad, Command(Redis), nil, io.Discard); err == nil {
			t.Errorf("container %q was accepted", bad)
		}
	}
	if r.got.Name != "" {
		t.Fatal("docker ran for a refused container")
	}
	r.err = &compose.ExitError{Code: 1}
	err := dockerExec(context.Background(), r, nil, "0123456789abcdef", Command(PostgreSQL), nil, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "connection failed") {
		t.Fatalf("err = %v", err)
	}
}
