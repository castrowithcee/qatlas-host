package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/stackimport"
)

// atEngine is ctx for everything about a stack of the engine: the calls to its deploy service and the steps on the host
// for its folders. An empty id is the system engine, whose deploy service may still be missing.
func atEngine(ctx context.Context, id string) (context.Context, engineTarget, error) {
	if id == "" || id == control.EngineSystem {
		return ctx, engineTarget{}, nil
	}
	t, err := folders.namedEngine(id)
	if err != nil {
		return ctx, t, err
	}
	return withEngine(callStacksOf(ctx, t), t), t, nil
}

// stepEngine is atEngine with what root has to know of a rootless engine, for the steps of an export and an import.
func stepEngine(ctx context.Context, id string) (context.Context, *hostchange.RootlessEngine, error) {
	ctx, t, err := atEngine(ctx, id)
	if err != nil || t.inst == nil {
		return ctx, nil, err
	}
	e, err := engineRecord(ctx, t)
	if err != nil {
		return ctx, nil, err
	}
	return ctx, &hostchange.RootlessEngine{User: e.User, Volumes: e.Volumes, IDs: e.Namespace}, nil
}

func (stackExporter) Engine(ctx context.Context, id string) (context.Context, *hostchange.RootlessEngine, error) {
	return stepEngine(ctx, id)
}

func (stackImporter) Engine(ctx context.Context, id string) (context.Context, *hostchange.RootlessEngine, error) {
	return stepEngine(ctx, id)
}

// importEngine chooses the engine of an import: the named one, else by the archive the system engine or the only rootless
// engine of the host that has a deploy service.
func importEngine(ctx context.Context, named string) stackimport.EngineChoice {
	return func(rootless bool) (stackimport.Engine, *control.StackMoveIssue) {
		id := named
		if id == "" && rootless {
			var issue *control.StackMoveIssue
			if id, issue = onlyRootless(); issue != nil {
				return stackimport.Engine{}, issue
			}
		}
		_, e, err := stepEngine(ctx, id)
		if err != nil {
			return stackimport.Engine{}, &control.StackMoveIssue{Code: stackimport.BlockEngine, Reason: "the engine " + id + " cannot be used: " + err.Error(),
				Fix: "'qhost doctor' names what is missing."}
		}
		if e == nil {
			return stackimport.Engine{}, nil
		}
		return stackimport.Engine{User: e.User, IDs: e.IDs, Volumes: e.Volumes}, nil
	}
}

func onlyRootless() (string, *control.StackMoveIssue) {
	refuse := func(reason, fix string) (string, *control.StackMoveIssue) {
		return "", &control.StackMoveIssue{Code: stackimport.BlockEngine, Reason: reason, Fix: fix}
	}
	list, err := folders.instances()
	switch {
	case err != nil:
		return refuse("the stack ran in a rootless engine, and the rootless engines of this host cannot be listed: "+err.Error(), "Name the engine with --engine "+rootlessPrefix+"<user>.")
	case len(list) == 0:
		return refuse("the stack ran in a rootless engine and goes only into one, and no rootless engine of this host has a deploy service", rootlessEngineHint())
	case len(list) > 1:
		var ids []string
		for _, i := range list {
			ids = append(ids, rootlessPrefix+i.User())
		}
		return refuse("the stack ran in a rootless engine, and this host has several: "+strings.Join(ids, ", "), "Choose one with --engine, for example --engine "+ids[0]+".")
	}
	return rootlessPrefix + list[0].User(), nil
}

// importSource is the folder of the source that ref names by its id or its folder, with the engine that has it: the named
// one, else the system engine or the first rootless one that knows it.
func importSource(ctx context.Context, ref, engine string) (path, id string, err error) {
	ids := []string{engine}
	if engine == "" {
		// Without the list only the system engine is asked, as on a host without rootless engines.
		list, _ := folders.instances()
		for _, i := range list {
			ids = append(ids, rootlessPrefix+i.User())
		}
	}
	var failed error
	for _, id := range ids {
		at, _, err := atEngine(ctx, id)
		var list control.SourceListResult
		if err == nil {
			err = stackCall(at, client.CallTimeout, control.SourceListCommand, nil, &list)
		}
		if err != nil {
			// A host with rootless engines only has no deploy service to ask for the system engine.
			if id != "" || len(ids) == 1 || deployInstalled() {
				failed = errors.Join(failed, err)
			}
			continue
		}
		if i := slices.IndexFunc(list.Sources, func(s control.SourceStatus) bool { return s.ID == ref || s.Path == filepath.Clean(ref) }); i >= 0 {
			return list.Sources[i].Path, cmp.Or(id, control.EngineSystem), nil
		}
	}
	if failed != nil {
		return "", "", failed
	}
	return "", "", usageFailure(fmt.Sprintf("%q is neither the id nor the folder of a source of the engine of the import", ref),
		"List the sources with 'qhost source list', name the engine with --engine, or import the stack as a source of its own without --into.")
}

// unprivilegedPort is the first port a user without rights may listen on.
func unprivilegedPort() int {
	data, err := os.ReadFile("/proc/sys/net/ipv4/ip_unprivileged_port_start")
	if n, nerr := strconv.Atoi(strings.TrimSpace(string(data))); err == nil && nerr == nil {
		return n
	}
	return 1024
}
