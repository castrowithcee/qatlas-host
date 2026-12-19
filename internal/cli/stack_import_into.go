package cli

import (
	"context"
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/selinux"
)

// resolveInto checks the options that name where the stack goes and replaces the source of --into by its folder.
func (f *stackImportFlags) resolveInto(ctx context.Context) (err error) {
	rootless := f.engine != "" && f.engine != control.EngineSystem
	if rootless && f.enable {
		return usageFailure("--enable-deploy sets up the deploy service of the system engine only, so it does not go with --engine "+f.engine,
			"Set up the deploy service of the rootless engine with 'sudo qhost deploy-service setup --rootless <user>', then leave the option out.")
	}
	if rootless {
		if _, err := folders.namedEngine(f.engine); err != nil {
			return err
		}
	}
	if f.into == "" {
		return nil
	}
	if f.folder != "" || f.enable {
		return usageFailure("--into names a source that exists, so neither --folder nor --enable-deploy goes with it",
			"Leave out --into for a source of its own, or the other option.")
	}
	f.into, f.engine, err = importSource(ctx, f.into, f.engine)
	return err
}

// fetchSource asks the remote of the source for its state, so that one that cannot be reached stops an import before it
// made anything. A source without a remote only has to be readable.
func fetchSource(ctx context.Context, source string) error {
	if err := stackCall(ctx, remoteCallLimit, control.RepoFetchCommand, control.RepoFetchArgs{Dir: source}, &control.RepoFetchResult{}); err != nil {
		return fmt.Errorf("the source %s cannot be brought up to date, so it takes no commit; repair the way to its remote, check it with 'sudo qhost repo fetch --dir %s', then import again: %w", source, source, err)
	}
	return nil
}

// Label uses the rule of the source, which is added when it is missing as 'qhost source add' does, and relabels only dir.
func (stackImporter) Label(ctx context.Context, source, dir string) error {
	rule := selinux.StackFolderRule(source)
	rule.Path = dir
	_, problems, err := selinuxSetup.Check([]selinux.Rule{rule})
	if err == nil {
		err = selinuxSetup.Plan(problems).Apply(ctx)
	}
	if err != nil && activeSELinuxMode() == string(selinux.Enforcing) {
		return fmt.Errorf("set the SELinux label of the folder, without which its containers cannot use it: %w", err)
	}
	return nil
}

// Commit waits for the answer also after an interrupt: only then is it certain what there is to take back.
func (stackImporter) Commit(ctx context.Context, r hostchange.StackImportRequest, p hostchange.StackImportParts) (string, error) {
	var res control.StackImportCommitResult
	args := control.StackImportCommitArgs{Stack: p.Stack, Source: r.Into, Versioned: p.Versioned, SudoUID: uint32(changeEnv.sudoUID())}
	err := whenRunEnds(ctx, func() error {
		return stackCall(context.WithoutCancel(ctx), remoteCallLimit, control.StackImportCommitCommand, args, &res)
	})
	return res.Commit, err
}
