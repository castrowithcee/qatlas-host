package service

import (
	"context"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnginePidReadsTheMainProcessFromTheEngineSocket(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "e.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("ab", 32)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/containers/"+id+"/json" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"Id":"` + id + `","State":{"Running":true,"Pid":4242},"Args":["traefik","--api"],"Config":{"Env":["A=1"]}}`))
	})}
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() { _ = srv.Close() })
	c := engineClient{socket: sock}
	if pid, err := c.Pid(context.Background(), id); err != nil || pid != 4242 {
		t.Fatalf("pid = %d, %v", pid, err)
	}
	if args, err := c.Command(context.Background(), id); err != nil || len(args) != 2 || args[1] != "--api" {
		t.Fatalf("args = %q, %v", args, err)
	}
	if _, err := c.Pid(context.Background(), strings.Repeat("cd", 32)); err == nil {
		t.Fatal("an unknown container has a process")
	}
	for _, bad := range []string{"", "../x", "ABC", id + "/x"} {
		if _, err := c.Pid(context.Background(), bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}
