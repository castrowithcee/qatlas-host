package compose

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/idmap"
)

type infoRunner struct{ root string }

func (r infoRunner) Run(_ context.Context, c Command) (Result, error) {
	if !slices.Equal(c.Args, []string{"info", "--format", "{{.DockerRootDir}}"}) {
		return Result{}, errors.New("unexpected call")
	}
	_, err := io.WriteString(c.Stdout, r.root+"\n")
	return Result{}, err
}

func TestNamespaceNamesTheMappingAndTheFolderOfTheVolumes(t *testing.T) {
	want := idmap.Map{{Outside: 1000, Count: 1}}
	engine := func(root string) SizeEngine {
		return SizeEngine{&Executor{Runner: infoRunner{root}, IDMaps: func(context.Context, Logger) (idmap.Map, idmap.Map, error) { return want, want, nil }}}
	}
	uid, gid, volumes, err := engine("/home/alice/.local/share/docker").Namespace(context.Background())
	if err != nil || !uid.Equal(want) || !gid.Equal(want) || volumes != "/home/alice/.local/share/docker/volumes" {
		t.Errorf("%v, %v, %q, %v", uid, gid, volumes, err)
	}
	if _, _, _, err := engine("").Namespace(context.Background()); err == nil {
		t.Error("an engine without a folder was taken")
	}
}
