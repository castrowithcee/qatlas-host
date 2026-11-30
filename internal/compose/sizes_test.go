package compose

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// sizeRunner answers the docker calls of the size measurement and records their arguments.
type sizeRunner struct {
	config string
	calls  [][]string
}

func (r *sizeRunner) Run(_ context.Context, c Command) (Result, error) {
	r.calls = append(r.calls, c.Args)
	write := func(s string) { _, _ = c.Stdout.Write([]byte(s)) }
	switch {
	case c.Args[0] == "compose":
		write(r.config)
	case c.Args[0] == "volume":
		write("/var/lib/example/volumes/" + c.Args[len(c.Args)-1] + "/_data\n")
	case c.Args[0] == "image" && c.Args[len(c.Args)-1] == "example/missing:1":
		return Result{}, &ExitError{Code: 1}
	case c.Args[0] == "image":
		write("73400320\n")
	}
	return Result{}, nil
}

func TestSizeEngineAsksTheEngineOnlyForTheExpectedFields(t *testing.T) {
	st := newStack(t, false)
	r := &sizeRunner{config: `{"services":{"web":{"image":"example/web:1","environment":{"KEY":"s3cret"}},"job":{"build":"."}},"volumes":{"db":{"name":"demo_db"}}}`}
	e := SizeEngine{Exec: &Executor{Runner: r}}
	ctx := context.Background()
	refs, err := e.ImageRefs(ctx, st)
	if err != nil || !slices.Equal(refs, []string{"example/web:1"}) {
		t.Fatalf("refs = %v, %v", refs, err)
	}
	vols, err := e.VolumeNames(ctx, st)
	if err != nil || vols["db"] != "demo_db" {
		t.Fatalf("vols = %v, %v", vols, err)
	}
	mount, err := e.VolumeMountpoint(ctx, "demo_db")
	if err != nil || mount != "/var/lib/example/volumes/demo_db/_data" {
		t.Fatalf("mount = %q, %v", mount, err)
	}
	if n, err := e.ImageSize(ctx, "example/web:1"); err != nil || n != 73400320 {
		t.Fatalf("size = %d, %v", n, err)
	}
	if _, err := e.ImageSize(ctx, "example/missing:1"); err == nil {
		t.Fatal("a missing image has a size")
	}
	last := r.calls[len(r.calls)-2]
	if got := strings.Join(last, " "); got != "image inspect --format {{.Size}} example/web:1" {
		t.Fatalf("image call = %q", got)
	}
}

func TestSizeEngineRefusesOddNames(t *testing.T) {
	e := SizeEngine{Exec: &Executor{Runner: &sizeRunner{}}}
	for _, v := range []string{"", "-rf", "a b", "../x"} {
		if _, err := e.VolumeMountpoint(context.Background(), v); err == nil {
			t.Errorf("volume %q accepted", v)
		}
	}
	for _, ref := range []string{"", "--all", "a b"} {
		if _, err := e.ImageSize(context.Background(), ref); err == nil {
			t.Errorf("image %q accepted", ref)
		}
	}
}
