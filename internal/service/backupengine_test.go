package service_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/idmap"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/stacksize"
)

// mappedEngine is an engine with a user namespace of its own.
type mappedEngine struct {
	volumeEngine
	err error
}

func (e mappedEngine) Namespace(context.Context) (idmap.Map, idmap.Map, string, error) {
	return idmap.Map{{Outside: 1000, Count: 1}}, idmap.Map{{Outside: 1001, Count: 1}}, "/home/alice/.local/share/docker/volumes", e.err
}

func (noEngine) Namespace(context.Context) (idmap.Map, idmap.Map, string, error) {
	return idmap.Default(), idmap.Default(), "/var/lib/docker/volumes", nil
}

func TestBackupEngineNamesTheIDsTheVolumesAndTheStacks(t *testing.T) {
	ask := func(engine stacksize.Engine) (control.BackupEngine, string, error) {
		store, err := stacksize.OpenStore(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		sizes := stacksize.New(&stacksize.Measurer{Engine: engine}, store, slog.New(slog.NewTextHandler(io.Discard, nil)))
		h := boundWith(t, nil, map[string]string{"demo-stack/compose.yaml": restoreCompose}, withDocker(&fakeDocker{}), func(c *service.Config) { c.Sizes = sizes })
		var res control.BackupEngine
		err = h.call(control.BackupEngineCommand, nil, &res)
		return res, h.dir, err
	}
	res, dir, err := ask(mappedEngine{})
	if err != nil {
		t.Fatal(err)
	}
	if res.UIDMap.Arg() != "0:1000:1" || res.GIDMap.Arg() != "0:1001:1" || res.Volumes != "/home/alice/.local/share/docker/volumes" ||
		!slices.Contains(res.Stacks, control.StackFolder{Name: "demo-stack", Dir: filepath.Join(dir, "demo-stack")}) {
		t.Errorf("%+v", res)
	}
	if _, _, err := ask(mappedEngine{err: errors.New("no such image")}); codeOf(t, err) != control.CodeBackupFailed || !strings.Contains(err.Error(), "no such image") {
		t.Errorf("an engine that cannot be read: %v", err)
	}
	h := boundWith(t, nil, nil, withDocker(&fakeDocker{}))
	if err := h.call(control.BackupEngineCommand, nil, &res); codeOf(t, err) != control.CodeNoBackups {
		t.Errorf("a service without an engine to ask: %v", err)
	}
}
