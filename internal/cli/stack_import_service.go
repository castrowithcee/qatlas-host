package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/selinux"
	"github.com/castrowithcee/qatlas-host/internal/stackimport"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// stackImporter lets the import of a stack read the archive and reach the deploy service of its engine.
type stackImporter struct{}

func init() { hostchange.SetStackImport(stackImporter{}) }

// deployReady tells why the deploy service does not answer.
func deployReady(ctx context.Context) error {
	return stackCall(ctx, client.CallTimeout, control.StatusCommand, nil, &control.StatusResult{})
}

// previewImport is the whole preview of an import: the archive, the other engines of the host and the deploy service.
// It changes nothing and needs no root, only the right to read the file and to ask the services.
func previewImport(ctx context.Context, o stackimport.Options) (stackimport.Preview, error) {
	p, err := stackimport.Read(ctx, o)
	if err != nil {
		return p, err
	}
	if ctx, _, err = atEngine(ctx, p.Engine); err != nil {
		return p, err
	}
	if p, err = importOnHost(ctx, p, deployReady(ctx) == nil); err != nil {
		return p, err
	}
	return p.AddDNS(importDNS(ctx, p)), nil
}

// importOnHost adds to a preview what this host says. Without the deploy service its conflicts are named as not checked. An
// archive that fits no engine of the host is refused as it is.
func importOnHost(ctx context.Context, p stackimport.Preview, service bool) (stackimport.Preview, error) {
	if p.Engine == "" {
		return p, nil
	}
	ctx, engine, err := atEngine(ctx, p.Engine)
	if err != nil {
		return p, err
	}
	peers, err := folders.askPeers(ctx, engine)
	if err != nil {
		p = p.Unchecked("engines", "the other container engines of this host cannot be listed: "+err.Error())
	}
	for _, u := range uncheckedPeers(peers) {
		p = p.Unchecked("engines", u)
	}
	if err := checkPath(peers, p.Folder); err != nil {
		overlap := control.StackMoveIssue{Code: control.StackImportFolder, Reason: err.Error(), Fix: "Choose a folder that does not overlap one that is in use."}
		if p.Into.Path != "" {
			overlap.Code, overlap.Fix = control.MoveTargetOverlaps, "Choose a source whose folders do not overlap a stack folder of another engine."
		}
		p = p.Block(overlap)
	}
	if err := checkStacks(peers, []control.SourceStack{{Name: p.Stack}}); err != nil {
		p = p.Block(control.StackMoveIssue{Code: control.StackImportNameTaken, Reason: err.Error(), Fix: "Remove or rename the other stack first."})
	}
	facts, notes := importFacts(ctx, p, service)
	p = p.AddHost(facts)
	for _, n := range notes {
		p = p.Unchecked("routes-ports", n)
	}
	if !service {
		return p.Unchecked("deploy-service", "the deploy service does not answer, so conflicts with stacks, volumes and images of this host are checked only once it is set up, before anything of the stack is made"), nil
	}
	var res control.StackImportCheckResult
	if err := stackCall(ctx, control.StackImportCheckTimeout, control.StackImportCheckCommand, p.CheckArgs(), &res); err != nil {
		return p, err
	}
	return p.AddCheck(res), nil
}

// refusedImport names everything that stands against the import, nil when nothing does.
func refusedImport(p stackimport.Preview, service bool) error {
	if !p.Blocked() && (p.HostChecked || !service) {
		return nil
	}
	var why []string
	for _, b := range p.Blocks {
		why = append(why, importIssueText(b))
	}
	for _, n := range p.NotChecked {
		if n.Blocker {
			why = append(why, "not checked: "+n.What+", "+n.Reason)
		}
	}
	return errors.New("the stack " + p.Stack + " cannot be imported, and nothing of it was made. " + strings.Join(why, " "))
}

func importIssueText(i control.StackMoveIssue) string {
	text := strings.TrimSuffix(i.Reason, ".")
	if len(i.Items) > 0 {
		text += " (" + strings.Join(i.Items, ", ") + ")"
	}
	return text + ". " + i.Fix
}

// sameArchive refuses another file than the one the person saw the preview of.
func sameArchive(p stackimport.Preview, r hostchange.StackImportRequest) error {
	if p.SHA256 != r.SHA256 {
		return fmt.Errorf("the archive %s is not the file of the preview any more: its checksum is another one; look at the preview again", r.File)
	}
	if p.Folder != r.Folder {
		return fmt.Errorf("the stack %s goes into the folder %s, not into %s", p.Stack, p.Folder, r.Folder)
	}
	return nil
}

func importOptions(ctx context.Context, r hostchange.StackImportRequest, passphrase string) stackimport.Options {
	o := stackimport.Options{File: r.File, Passphrase: passphrase, Folder: r.Folder, Into: r.Into, Engine: importEngine(ctx, cmp.Or(r.Engine, control.EngineSystem))}
	if r.Handover {
		o.Passphrase, o.Identity = "", passphrase
	}
	return o
}

func (stackImporter) Ready(ctx context.Context) error { return deployReady(ctx) }

func (stackImporter) Check(ctx context.Context, r hostchange.StackImportRequest, passphrase string, service bool) error {
	p, err := stackimport.Read(ctx, importOptions(ctx, r, passphrase))
	if err == nil {
		err = sameArchive(p, r)
	}
	if err == nil && r.Into != "" {
		// The check of the service knows the remote only as of the last poll.
		err = fetchSource(ctx, r.Into)
	}
	if err == nil {
		p, err = importOnHost(ctx, p, service)
	}
	if err != nil {
		return err
	}
	return refusedImport(p, service)
}

func (stackImporter) Unpack(ctx context.Context, r hostchange.StackImportRequest, passphrase, dir string) (hostchange.StackImportParts, error) {
	none := hostchange.StackImportParts{}
	archive, err := stackimport.Unpack(ctx, importOptions(ctx, r, passphrase), backuptarget.Unpack{Dest: dir, ACLs: r.Engine != ""})
	if err == nil {
		err = sameArchive(archive, r)
	}
	p := archive
	if err == nil {
		p, err = importOnHost(ctx, archive, true)
	}
	if err == nil {
		err = refusedImport(p, true)
	}
	if err != nil {
		return none, err
	}
	parts := importParts(p)
	parts.Setup = importSetup(archive)
	return parts, nil
}

func importParts(p stackimport.Preview) hostchange.StackImportParts {
	out := hostchange.StackImportParts{Stack: p.Stack, Versioned: p.Versioned}
	for _, v := range p.Volumes {
		if !v.Missing {
			out.Volumes = append(out.Volumes, hostchange.StackImportVolume{Key: v.Key, Name: v.Name})
		}
	}
	for _, d := range p.Dumps {
		if d.Load {
			out.Dumps = append(out.Dumps, hostchange.StackDump{Service: d.Service, Kind: d.Kind, File: d.File})
		}
	}
	for _, i := range p.Images {
		out.Images = append(out.Images, i.Image)
	}
	return out
}

// Access gives the deploy service the folder as 'qhost source add' does.
func (stackImporter) Access(ctx context.Context, folder string) (hostchange.StackImportAccess, error) {
	before, err := folders.accessOf(ctx, folder)
	if err != nil {
		return hostchange.StackImportAccess{}, err
	}
	labelErr, err := folders.grantFolder(ctx, folder, false, io.Discard)
	after, aerr := folders.accessOf(ctx, folder)
	if aerr != nil {
		// What cannot be read is taken for changed, so that it is taken back.
		after = folderAccess{dropIn: true, label: activeSELinuxMode() != ""}
	}
	changed := hostchange.StackImportAccess{DropIn: after.dropIn && !before.dropIn, Label: after.label && !before.label}
	if err == nil && labelErr != nil && activeSELinuxMode() == string(selinux.Enforcing) {
		err = fmt.Errorf("set the SELinux label of the folder, without which its containers cannot use it: %w", labelErr)
	}
	return changed, err
}

func (stackImporter) Revoke(ctx context.Context, folder string, a hostchange.StackImportAccess) error {
	return folders.revoke(ctx, folder, folderAccess{dropIn: a.DropIn, label: a.Label})
}

// Bind makes the folder a source whose first commit holds the files the stack refers to and, as far as 'source add'
// lets them be chosen, those Git tracked on the old host.
func (stackImporter) Bind(ctx context.Context, folder string, p hostchange.StackImportParts) error {
	inspect := func(include []string) (res control.SourceInspectResult, err error) {
		err = stackCall(ctx, remoteCallLimit, control.SourceInspectCommand, control.SourceInspectArgs{Path: folder, Include: include}, &res)
		if err == nil && res.Case != control.SourceCaseFiles {
			err = fmt.Errorf("the deploy service does not take the folder: case %s %s %s", res.Case, res.Reason, res.Fix)
		}
		return res, err
	}
	res, err := inspect(nil)
	if err != nil {
		return err
	}
	var include []string
	for _, e := range res.Excluded {
		if control.SourceChoosable(e) && slices.Contains(p.Versioned, e.Path) {
			include = append(include, e.Path)
		}
	}
	if len(include) > 0 {
		if res, err = inspect(include); err != nil {
			return err
		}
	}
	if slices.Contains(res.PlannedFiles, stacks.SecretsFile) {
		return errors.New("the first commit would hold " + stacks.SecretsFile)
	}
	return stackCall(ctx, remoteCallLimit, control.SourceAddCommand,
		control.SourceAddArgs{Path: folder, Files: res.PlannedFiles, Include: include, Stopped: true}, &control.SourceAddResult{})
}

func (stackImporter) Load(ctx context.Context, p hostchange.StackImportParts) error {
	a := control.StackImportLoadArgs{Stack: p.Stack}
	for _, d := range p.Dumps {
		a.Services = append(a.Services, d.Service)
	}
	// The first poll of the new source may hold it for a moment.
	return whenReady(ctx, func() error {
		return stackCall(ctx, control.StackImportLoadTimeout, control.StackImportLoadCommand, a, &control.StackImportLoadResult{})
	})
}

// Start waits for the run as a move of a source does. A run whose HTTP check did not answer counts as started, as
// everywhere: its address may need a route that this host does not have yet.
func (stackImporter) Start(ctx context.Context, stack string) (string, error) {
	var started control.DeployResult
	if err := whenReady(ctx, func() error {
		return stackCall(ctx, remoteCallLimit, control.StackImportStartCommand, control.StackActionArgs{Stack: stack}, &started)
	}); err != nil {
		return "", err
	}
	for deadline := time.Now().Add(moveRunWait); ; {
		var runs control.RunsResult
		if err := stackCall(ctx, client.CallTimeout, control.RunsCommand, control.RunsArgs{Stack: stack}, &runs); err != nil {
			return "", err
		}
		i := slices.IndexFunc(runs.Runs, func(r control.RunInfo) bool { return r.ID == started.ID })
		switch {
		case i >= 0 && !startedResult(runs.Runs[i].Result):
			return "", fmt.Errorf("the first run %s ended %s: %s", started.ID, runs.Runs[i].Result, runs.Runs[i].Error)
		case i >= 0 && runs.Runs[i].Result == engine.ResultNotReady:
			return "the stack runs, but its HTTP check did not answer yet: " + runs.Runs[i].Error, nil
		case i >= 0:
			return "", nil
		case time.Now().After(deadline):
			return "", fmt.Errorf("the first run did not end within %s", moveRunWait)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(movePoll):
		}
	}
}

// Remove ends a run that works, removes the stack as 'qhost stack remove' does and unbinds the source. What the service
// cannot delete of the folder, clear deletes, and the removal goes on once. A source that was there before stays bound.
func (stackImporter) Remove(ctx context.Context, r hostchange.StackImportRequest, stack string, clear func() error) (string, error) {
	var list control.SourceListResult
	if err := stackCall(ctx, client.CallTimeout, control.SourceListCommand, nil, &list); err != nil {
		return "", err
	}
	if !slices.ContainsFunc(list.Sources, func(s control.SourceStatus) bool { return s.Path == r.Source() }) {
		if r.Into != "" {
			return "", errors.New("the source " + r.Into + " is not bound any more")
		}
		return "", nil
	}
	// The service goes on with a load whose caller is gone.
	_ = stackCall(ctx, client.CallTimeout, control.StackImportLoadCommand, control.StackImportLoadArgs{Stack: stack, Cancel: true}, &control.StackImportLoadResult{})
	// A stack without a run in progress refuses, and a run that rolls back ends on its own.
	_ = stackCall(ctx, client.CallTimeout, control.CancelCommand, control.CancelArgs{Stack: stack}, &control.CancelResult{})
	res, err := removeImported(ctx, stack)
	if err != nil {
		return "", err
	}
	revert := res.Commit
	if !res.Complete {
		if err := clear(); err != nil {
			return revert, errors.Join(errors.New("the stack was not removed completely: "+openParts(res)), err)
		}
		if res, err = removeImported(ctx, stack); err != nil {
			return revert, err
		}
		revert = cmp.Or(revert, res.Commit)
		if !res.Complete {
			return revert, errors.New("the stack was not removed completely: " + openParts(res))
		}
	}
	if r.Into != "" {
		return revert, nil
	}
	return revert, whenReady(ctx, func() error {
		return stackCall(ctx, client.CallTimeout, control.SourceRemoveCommand, control.SourceRemoveArgs{Path: r.Folder}, &control.SourceRemoveResult{})
	})
}

// removeImported plans and removes the stack once, as soon as nothing works on it. A stack the service does not know is
// removed.
func removeImported(ctx context.Context, stack string) (res control.StackRemoveResult, err error) {
	// The service refuses a plan that is out of date, as after the end of a run; it is made again then.
	for range 3 {
		err = whenRunEnds(ctx, func() error {
			var plan control.StackRemovePlan
			if err := stackCall(ctx, control.StackSettingsTimeout, control.StackRemovePlanCommand, control.StackRemovePlanArgs{Stack: stack, Imported: true}, &plan); err != nil {
				return err
			}
			if plan.Nothing {
				res = control.StackRemoveResult{Stack: stack, Complete: true}
				return nil
			}
			return stackCall(ctx, control.StackRemoveTimeout, control.StackRemoveCommand,
				control.StackRemoveArgs{Stack: stack, Confirm: stack, Fingerprint: plan.Fingerprint, Finish: true, Imported: true}, &res)
		})
		if !answered(err, control.CodePlanChanged) {
			break
		}
	}
	if answered(err, control.CodeNoSuchStack) {
		return control.StackRemoveResult{Stack: stack, Complete: true}, nil
	}
	return res, err
}

// importRunEnds bounds the wait for a cancelled run, which rolls back first.
var importRunEnds = 30 * time.Minute

// whenRunEnds repeats call while a run or other work holds the stack.
func whenRunEnds(ctx context.Context, call func() error) error {
	for deadline := time.Now().Add(importRunEnds); ; {
		err := call()
		if !answered(err, control.CodeRunActive, control.CodeBusy) || time.Now().After(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(stackRetryEvery):
		}
	}
}

func answered(err error, codes ...string) bool {
	var remote *control.Error
	return errors.As(err, &remote) && slices.Contains(codes, remote.Code)
}

func openParts(res control.StackRemoveResult) string {
	var open []string
	for _, p := range res.Parts {
		if unfinished(p) {
			open = append(open, p.Part+" ("+p.Detail+")")
		}
	}
	return strings.Join(open, "; ")
}
