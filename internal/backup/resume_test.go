package backup

import (
	"io"
	"slices"
	"strings"
	"testing"
)

func (f *fakeDocker) starts() []string {
	var out []string
	for _, s := range f.summaries() {
		if strings.HasPrefix(s, "compose up") || strings.HasPrefix(s, "docker start") {
			out = append(out, s)
		}
	}
	return out
}

func TestBackupStartsOnlyWhatRanDependenciesFirst(t *testing.T) {
	const services = `"app":{"depends_on":{"db":{"condition":"service_started"}}},"db":{},"worker":{"depends_on":{"app":{}}}`
	ps := func(worker string) string {
		return `{"ID":"c-app","Service":"app","State":"running"}
{"ID":"c-db","Service":"db","State":"restarting"}
{"ID":"c-worker","Service":"worker","State":"` + worker + `"}`
	}
	for _, c := range []struct {
		name, worker string
		want         []string
	}{
		{"one stopped", "exited", []string{"docker start c-db", "docker start c-app"}},
		{"all running", "running", []string{"docker start c-db", "docker start c-app", "docker start c-worker"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t, copyRules)
			e.docker.ps, e.docker.services = ps(c.worker), services
			if _, err := e.copyStopped(func(_ string, write func(io.Writer) error) error { return write(io.Discard) }); err != nil {
				t.Fatal(err)
			}
			if got := e.docker.starts(); !slices.Equal(got, c.want) {
				t.Fatalf("starts %v, want %q", got, c.want)
			}
			e.docker.calls = nil
			if _, err := e.create(); err != nil {
				t.Fatal(err)
			}
			if got := e.docker.starts(); !slices.Equal(got, c.want) {
				t.Fatalf("starts after Create %v, want %q", got, c.want)
			}
		})
	}
}
