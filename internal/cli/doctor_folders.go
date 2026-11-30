package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/datadir"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/doctor"
	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// doctorFolders gives the checks of the stack folders of 'qhost doctor' the steps the commands take: the grant of
// a bound folder, 'source secure', 'stack check' and 'stack datadir'. root is the root of the host paths.
func doctorFolders(root string) doctor.Folders {
	return doctor.Folders{
		Granted: func(user, dir string) (bool, error) {
			t, err := doctorTarget(user)
			if err != nil {
				return false, err
			}
			data, err := os.ReadFile(t.dropIn(root))
			if errors.Is(err, fs.ErrNotExist) {
				return false, nil
			}
			return hasEntry(string(data), dir), err
		},
		Grant: func(ctx context.Context) error { return folders.repairBound(ctx, io.Discard) },
		PlanSecure: func(ctx context.Context, dir string) ([]string, func(context.Context) error, error) {
			s, err := planGitSecure(ctx, dir)
			if err != nil || s.count() == 0 {
				return nil, nil, err
			}
			return s.summary(), func(ctx context.Context) error { return folders.secureGit(ctx, s) }, nil
		},
		StackCheck: func(ctx context.Context, user string) (res control.StacksCheckResult, err error) {
			t, err := doctorTarget(user)
			if err != nil {
				return res, err
			}
			return res, callFor(ctx, client.CallTimeout, t.endpoint(), control.StacksCheckCommand, control.StacksCheckArgs{}, &res)
		},
		MissingData: doctorMissingData,
		CreateData: func(ctx context.Context, user, stack string) error {
			t, err := doctorTarget(user)
			if err != nil {
				return err
			}
			return createDataDirs(ctx, serviceDatadir{call: func(command string, args, result any) error {
				return call(ctx, t.endpoint(), command, args, result)
			}}, stack)
		},
	}
}

// doctorTarget is the engine of a user, the system engine for none.
func doctorTarget(user string) (engineTarget, error) {
	if user == "" {
		return engineTarget{}, nil
	}
	inst, err := deploysetup.NewInstance(user)
	return engineTarget{inst: &inst}, err
}

// doctorMissingData reads the finding data-dir-missing of every stack from the status of the deploy service.
func doctorMissingData(ctx context.Context, user string) ([]doctor.StackData, error) {
	t, err := doctorTarget(user)
	if err != nil {
		return nil, err
	}
	var st control.StatusResult
	if err := call(ctx, t.endpoint(), control.StatusCommand, nil, &st); err != nil {
		return nil, err
	}
	var out []doctor.StackData
	for _, sk := range st.Engine.Stacks {
		for _, f := range sk.Findings {
			if f.Kind == engine.FindingDataDirMissing {
				out = append(out, doctor.StackData{Stack: sk.Name, Dirs: f.Dirs})
			}
		}
	}
	return out, nil
}

// createDataDirs is 'stack datadir <stack> --yes': it creates the missing directories with the owner the finding
// proposes and the default mode, then deploys the stack. Without a finding it changes nothing.
func createDataDirs(ctx context.Context, api datadirAPI, stack string) error {
	dirs, found, err := api.Missing(ctx, stack)
	if err != nil || !found || len(dirs) == 0 {
		return err
	}
	paths := make([]string, len(dirs))
	shown := make([]string, len(dirs))
	for i, d := range dirs {
		paths[i], shown[i] = d.Path, dirLine(d)
	}
	owner, err := proposedOwner(dirs, shown)
	if err != nil {
		return err
	}
	mode, err := datadir.ParseMode("0750")
	if err != nil {
		return err
	}
	dir, err := api.StackDir(ctx, stack)
	if err != nil {
		return err
	}
	if _, err := datadir.Create(datadir.Request{StackDir: dir, Paths: paths, Owner: owner, Mode: mode}); err != nil {
		return fmt.Errorf("cannot create the data directories: %w", err)
	}
	_, err = api.Deploy(ctx, stack)
	return err
}
