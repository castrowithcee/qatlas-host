package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/selinux"
	"github.com/castrowithcee/qatlas-host/internal/service"
)

// deployRestorer lets the restore of the deploy services use their setup and their channels.
type deployRestorer struct{}

func init() { hostchange.SetDeployRestore(deployRestorer{}) }

func setupOf(engine string) setupTarget {
	user, _ := strings.CutPrefix(engine, rootlessPrefix)
	if engine == control.EngineSystem {
		user = ""
	}
	return setupTarget{user: user}
}

func (deployRestorer) Ready(ctx context.Context, engine string) error {
	_, err := setupOf(engine).plan(ctx)
	return err
}

func (deployRestorer) Owner(engine string) (uid, gid int, err error) {
	if user := setupOf(engine).user; user != "" {
		return folders.owner(user)
	}
	return folders.owner("root")
}

func (deployRestorer) CheckState(dir string) error { return service.CheckState(dir) }

// Stop waits for a run that is active. A service that is not set up or does not run is as good as stopped.
func (deployRestorer) Stop(ctx context.Context, engine string) error {
	t, err := folders.namedEngine(engine)
	if err != nil || folders.systemctl(ctx, "is-active", "--quiet", t.unit()) != nil {
		return nil
	}
	if err := folders.waitNoRun(withEngine(ctx, t), io.Discard); err != nil {
		return err
	}
	return folders.systemctl(ctx, "stop", t.unit())
}

func (deployRestorer) Start(ctx context.Context, engine string) (changed bool, err error) {
	target := setupOf(engine)
	plan, err := target.plan(ctx)
	if err != nil || plan.Empty() {
		return false, err
	}
	if target.user != "" {
		adoptHostWindow(io.Discard)
	}
	return true, target.apply(ctx, plan)
}

// at is ctx for the calls and the folders of the engine.
func (deployRestorer) at(ctx context.Context, engine string) (context.Context, engineTarget, error) {
	t, err := folders.namedEngine(engine)
	return withEngine(callStacksOf(ctx, t), t), t, err
}

func (d deployRestorer) Bound(ctx context.Context, engine, path string) (bool, error) {
	ctx, _, err := d.at(ctx, engine)
	if err != nil {
		return false, err
	}
	return stackService{}.Bound(ctx, path)
}

// Bind takes the folder over as 'qhost source add --stopped' does, and asks nobody: what it would ask about is refused.
func (d deployRestorer) Bind(ctx context.Context, engine string, s hostchange.DeploySource) error {
	ctx, t, err := d.at(ctx, engine)
	if err != nil {
		return err
	}
	if missing, err := folders.missing(s.Path); err != nil || missing {
		return errors.Join(err, whenMissing(missing, s.Path))
	}
	if err := bindable(ctx, t, s.Path); err != nil {
		return err
	}
	labelErr, err := folders.grantFolder(ctx, s.Path, false, io.Discard)
	if err == nil && labelErr != nil && activeSELinuxMode() == string(selinux.Enforcing) {
		err = fmt.Errorf("set the SELinux label of the folder, without which its containers cannot use it: %w", labelErr)
	}
	if err != nil {
		return err
	}
	if s.URL == "" {
		return stackCall(ctx, remoteCallLimit, control.SourceAddCommand, control.SourceAddArgs{Path: s.Path, Stopped: true}, &control.SourceAddResult{})
	}
	var probe control.RepoProbeResult
	if err := stackCall(ctx, remoteCallLimit, control.RepoProbeCommand, control.RepoProbeArgs{URL: s.URL}, &probe); err != nil {
		return err
	}
	if !probe.Pinned {
		return fmt.Errorf("the host key of %s (%s) was not confirmed on the old server: bind the folder with 'sudo qhost source add %s --stopped', which shows the key to confirm",
			probe.Host, probe.Fingerprint, s.Path)
	}
	return stackCall(ctx, remoteCallLimit, control.RepoSetCommand,
		control.RepoSetArgs{URL: s.URL, Dir: s.Path, Fingerprint: probe.Fingerprint, Stopped: true}, &control.RepoSetResult{})
}

func whenMissing(missing bool, path string) error {
	if !missing {
		return nil
	}
	return errors.New("the folder " + path + " is not here: bring it with restore-data, then run this step again")
}

// bindable refuses a folder or a stack name that another engine has, and a folder that is no repository.
func bindable(ctx context.Context, t engineTarget, path string) error {
	peers, err := folders.askPeers(ctx, t)
	if err != nil {
		return err
	}
	if open := uncheckedPeers(peers); len(open) > 0 {
		return errors.New(strings.Join(open, "; "))
	}
	if err := checkPath(peers, path); err != nil {
		return err
	}
	var res control.SourceInspectResult
	if err := stackCall(ctx, remoteCallLimit, control.SourceInspectCommand, control.SourceInspectArgs{Path: path}, &res); err != nil {
		return err
	}
	switch res.Case {
	case control.SourceCaseReject:
		return errors.New(strings.TrimSpace(res.Reason + " " + res.Fix))
	case control.SourceCaseFiles, control.SourceCaseClone, control.SourceCaseEmpty:
		return errors.New("the folder holds no git repository: bring it with restore-data, or take it over as it is with 'sudo qhost source add " + path + " --stopped'")
	}
	return checkStacks(peers, res.Stacks)
}
