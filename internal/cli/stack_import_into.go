package cli

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/selinux"
)

// importSource is the folder of the source of the system engine that ref names by its id or its folder.
func importSource(ctx context.Context, ref string) (string, error) {
	var list control.SourceListResult
	if err := stackCall(ctx, client.CallTimeout, control.SourceListCommand, nil, &list); err != nil {
		return "", err
	}
	i := slices.IndexFunc(list.Sources, func(s control.SourceStatus) bool { return s.ID == ref || s.Path == filepath.Clean(ref) })
	if i < 0 {
		return "", usageFailure(fmt.Sprintf("%q is neither the id nor the folder of a source of the system engine, and only those take an import", ref),
			"List the sources with 'qhost source list', or import the stack as a source of its own without --into.")
	}
	return list.Sources[i].Path, nil
}

// resolveInto replaces the source of --into by its folder.
func (f *stackImportFlags) resolveInto(ctx context.Context) (err error) {
	if f.into == "" {
		return nil
	}
	if f.folder != "" || f.enable {
		return usageFailure("--into names a source that exists, so neither --folder nor --enable-deploy goes with it",
			"Leave out --into for a source of its own, or the other option.")
	}
	f.into, err = importSource(ctx, f.into)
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
