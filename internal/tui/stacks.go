package tui

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// snapshot is what one refresh read from the service.
type snapshot struct {
	// engines are the deploy services of the host by engine id, as the backend lists them.
	engines []string
	status  control.StatusResult
	stacks  control.StacksResult
	sources map[stackRef]sourceRead // the promote sources of the stacks that name one
	// changes counts the uncommitted changes of each stack folder by engine and path; a folder whose changes
	// could not be read is missing.
	changes map[stackRef]int
	// limits are the limits for new stacks by engine, of the services that hold some back.
	limits map[string]control.StackLimits
	// noRepo is set when no stacks repository is bound; check and updates are not asked then.
	noRepo  bool
	check   control.StacksCheckResult
	updates control.UpdatesResult
	runs    control.RunsResult
	// proposals are the proposals read last; a failed read leaves them empty and sets proposalsErr, which
	// only the Proposals area shows.
	proposals    control.ProposalListResult
	proposalsErr error
	// handovers are the handovers read last; a failed read leaves them empty, as a service that knows none.
	handovers control.HandoverListResult
}

// refreshMsg carries a refresh: err is set when the service could not be asked at all, problem when a part
// of the snapshot is missing.
type refreshMsg struct {
	snap    snapshot
	err     error
	problem error
}

// fetch reads a snapshot. Only the status is required; a failure of a later part keeps the parts read.
func fetch(ctx context.Context, b Backend) refreshMsg {
	var msg refreshMsg
	var err error
	if msg.snap.status, err = b.Status(ctx); err != nil {
		return refreshMsg{err: err}
	}
	keep := func(err error) {
		if err != nil && msg.problem == nil {
			msg.problem = err
		}
	}
	// The list of engines only widens what the interface shows; the lists name their engines themselves.
	msg.snap.engines, _ = b.Engines(ctx)
	msg.snap.changes = readFolderChanges(ctx, b, msg.snap.status.Engine.Sources)
	msg.snap.limits = readHeldLimits(ctx, b, msg.snap)
	var remote *control.Error
	msg.snap.stacks, err = b.Stacks(ctx)
	if errors.As(err, &remote) && remote.Code == control.CodeNoRepo {
		msg.snap.noRepo = true
	} else {
		keep(err)
	}
	if !msg.snap.noRepo {
		msg.snap.sources = readSources(ctx, b, msg.snap.stacks)
		msg.snap.check, err = b.Check(ctx, "")
		keep(err)
		msg.snap.updates, err = b.Updates(ctx, control.UpdatesArgs{})
		keep(err)
	}
	msg.snap.runs, err = b.Runs(ctx, "")
	keep(err)
	msg.snap.proposals, msg.snap.proposalsErr = b.ProposalList(ctx)
	if hb, ok := b.(HandoverBackend); ok {
		msg.snap.handovers, _ = hb.HandoverList(ctx)
	}
	return msg
}

// stackState is the one state a row shows, the most pressing first.
type stackState int

const (
	stateNotDeployed stackState = iota
	stateDeployed
	stateObserving
	statePending
	stateFailed
	stateNotReady
	stateNeedsDirs
	statePinned
	stateContainerFailed
	stateRepairHalted
	statePaused
	stateStopped
	stateStoppedOutside
	stateRemoved
	stateUnreadable
	stateRollbackPause
	stateRunning
)

// availability says what the update detection found for a stack.
type availability int

const (
	availNone availability = iota // no image version variable
	availNotChecked
	availUpToDate
	availUpdate
	availMajor
	availError
	availNotComparable
)

// stackRow is one stack as the Stacks area shows it, before translation.
type stackRow struct {
	name string
	// engine is the engine of the deploy service that has the stack; empty when the backend names none.
	engine string
	// folder is the path of the stack folder the stack comes from; empty when the service named none.
	folder    string
	current   []string
	avail     availability
	available []string
	mode      string
	ceiling   string // the highest release step the settings allow; empty without settings
	major     string // how a jump across majors goes, stepwise or direct; empty without settings
	// majors are the newer major versions the detection found, also beside an update inside the ceiling.
	majors   []string
	trigger  string
	interval int
	// promoteSource is the stack the settings name as the source of a promotion; empty when none.
	promoteSource string
	promote       promoteView // what the row shows of the promote source
	state         stackState
	// observeUntil is the end of the running observation; set with stateObserving only.
	observeUntil time.Time
	// outside is set while containers of the stack are stopped or removed outside qhost.
	outside *control.OutsideStopInfo
	// lastResult is the result of the last finished run, lastAt its start; zero when nothing names it.
	lastResult string
	lastAt     time.Time
	errors     int
	warnings   int
	// limitNear counts the warnings of the check about a container near a limit; they are part of warnings.
	limitNear int
	// notUpdated counts the images an update leaves alone, from the check.
	notUpdated int
	// patches counts the images that have a patch or a newer image under their tag available, from the check.
	patches int
	// window is the result of the last maintenance window the status reports; nil until one gave it a result.
	window *control.WindowResultInfo
	// uncommitted is set when the status names the finding of uncommitted changes in the folder of the stack.
	uncommitted bool
	// blocked are the ports the stack publishes that the firewall, which also decides for containers, blocks.
	blocked []int
}

// stateFindings are the engine findings the state column already shows; they are not counted again.
var stateFindings = []string{"removed", "paused", findingDataDirMissing, findingContainerFailed}

// failedResults are the run results after which a stack counts as failed.
var failedResults = []string{"failed", "rolled-back", "rollback-failed"}

// buildRows joins the parts of a snapshot into one row per stack, sorted by name. A stack is listed when the
// status or the working copy names it.
func buildRows(s snapshot) []stackRow {
	// A stack is told apart by its engine and its name: two engines may each have a stack of the same name, and
	// the ID of a stack folder is only unique within its engine.
	byName := map[stackRef]*stackRow{}
	row := func(engine, name string) *stackRow {
		k := stackRef{engine, name}
		if r, ok := byName[k]; ok {
			return r
		}
		r := &stackRow{name: name, engine: engine, avail: availNotChecked}
		byName[k] = r
		return r
	}
	unreadable := map[stackRef]bool{}
	source := map[stackRef]string{}
	paths := map[stackRef]string{}
	for _, src := range s.status.Engine.Sources {
		paths[stackRef{src.Engine, src.ID}] = src.Path
	}
	for _, si := range s.stacks.Stacks {
		if si.SourceDir != "" {
			paths[stackRef{si.Engine, si.Source}] = si.SourceDir
		}
	}
	stands := primaries(s.status.Engine.Stacks)
	for i, st := range s.status.Engine.Stacks {
		r := row(st.Engine, st.Name)
		k := stackRef{st.Engine, st.Name}
		// Another source's entry of the name, such as one blocked by name-collision, adds only its findings.
		if stands[i] {
			source[k] = st.Source
			r.setState(st)
			r.lastResult, r.lastAt = st.LastRun, st.LastRunAt
		}
		r.addStatusFindings(st.Findings)
	}
	for _, si := range s.stacks.Stacks {
		if si.Collision != "" {
			continue
		}
		r := row(si.Engine, si.Name)
		k := stackRef{si.Engine, si.Name}
		if _, ok := source[k]; !ok {
			source[k] = si.Source
		}
		r.setRules(si, s.sources[k])
		if si.Error != "" {
			unreadable[k] = true
		}
		for _, img := range si.Images {
			r.current = appendDistinct(r.current, img.Version)
		}
		if len(si.Images) == 0 {
			r.avail = availNone
		}
	}
	for _, rep := range s.check.Stacks {
		if len(rep.Findings) == 0 && notUpdatedCount(rep) == 0 {
			continue
		}
		row(rep.Engine, rep.Stack).addCheck(rep)
	}
	for _, su := range s.updates.Stacks {
		r := row(su.Engine, su.Name)
		if r.mode == "" {
			r.mode = su.Update
		}
		if su.Error != "" {
			unreadable[stackRef{su.Engine, su.Name}] = true
		}
		applyUpdates(r, su)
	}
	takeLastRuns(byName, s.runs.Runs)
	rows := make([]stackRow, 0, len(byName))
	for k, r := range byName {
		src := source[k]
		r.folder = cmp.Or(paths[stackRef{k.engine, src}], src)
		if unreadable[k] && r.state < stateUnreadable {
			r.state = stateUnreadable
		}
		rows = append(rows, *r)
	}
	slices.SortFunc(rows, func(a, b stackRow) int {
		return cmp.Or(strings.Compare(a.name, b.name), strings.Compare(a.engine, b.engine))
	})
	return rows
}

// takeLastRuns gives each row the result and the start of its last finished run; runs has the newest first.
func takeLastRuns(rows map[stackRef]*stackRow, runs []control.RunInfo) {
	seen := map[stackRef]bool{}
	for _, run := range runs {
		k := stackRef{run.Engine, run.Stack}
		if run.Result == "" || seen[k] {
			continue
		}
		seen[k] = true
		if r, ok := rows[k]; ok {
			r.lastResult, r.lastAt = run.Result, run.Started
		}
	}
}

func stateOf(st control.StackStatus) stackState {
	switch {
	case st.ActiveRun != "" || st.Busy != "":
		return stateRunning
	case st.Paused != nil:
		return stateRollbackPause
	case st.Removed:
		return stateRemoved
	case st.Stopped != nil:
		return stateStopped
	case st.StoppedOutside.AsAWhole():
		return stateStoppedOutside
	case st.OperatorPause != nil:
		return statePaused
	case st.Pinned != nil:
		return statePinned
	case st.Repair != nil && st.Repair.Halted != nil:
		return stateRepairHalted
	case st.Failure != nil:
		return stateContainerFailed
	case slices.ContainsFunc(st.Findings, func(f control.FindingInfo) bool { return f.Kind == findingDataDirMissing }):
		return stateNeedsDirs
	}
	return runState(st)
}

// applyUpdates takes the versions of the update detection, which are newer than the working copy's when the
// stack was checked.
func applyUpdates(r *stackRow, su control.StackUpdates) {
	switch {
	case su.Error != "":
		return
	case su.Checked.IsZero():
		r.avail = availNotChecked
		return
	case len(su.Items) == 0:
		r.avail = availNone
		return
	}
	r.current = nil
	var updates, majors []string
	var failed, uncomparable bool
	for _, it := range su.Items {
		r.current = appendDistinct(r.current, it.Current)
		switch it.Status {
		case "update":
			updates = appendDistinct(updates, it.Selected)
		case "error":
			failed = true
		case "not-comparable":
			uncomparable = true
		}
		majors = appendDistinct(majors, it.MajorAvailable)
	}
	r.majors = majors
	switch {
	case len(updates) > 0:
		r.avail, r.available = availUpdate, updates
	case len(majors) > 0:
		r.avail, r.available = availMajor, majors
	case failed:
		r.avail = availError
	case uncomparable:
		r.avail = availNotComparable
	default:
		r.avail = availUpToDate
	}
}

// cells translates a row into the cells of stackColumns and records the tone of the cells that carry one.
func cells(r stackRow, t kittui.Translator, loc *time.Location, tones map[string]kittui.TextStyle) []string {
	none := t.Lookup(textNoValue)
	current := r.currentCell(t)
	var available string
	switch r.avail {
	case availNone:
		available = none
	case availNotChecked:
		available = t.Lookup(textAvailNotChecked)
	case availUpToDate:
		available = t.Lookup(textAvailUpToDate)
	case availUpdate:
		available = strings.Join(r.available, ", ")
		if len(r.majors) > 0 {
			available = t.Lookup(textAvailUpdateMajor, available, strings.Join(r.majors, ", "))
		}
	case availMajor:
		available = t.Lookup(textAvailMajor, strings.Join(r.available, ", "))
	case availError:
		available = t.Lookup(textAvailError)
	case availNotComparable:
		available = t.Lookup(textAvailNotComparable)
	}
	mode := modeCell(r, t, tones, none)
	state := r.stateCell(t, loc)
	tones[state] = stateTones[r.state]

	last := lastRunCell(r, t, loc, tones, none)

	findings := findingsCell(r, t, tones)
	return []string{r.name, current, available, mode, state, last, findings}
}

// modeCell is the update mode of a row with its ceiling and trigger. The ceiling major under the mode automatic
// is toned as a warning; the word stays in the text, so the cell reads without colour.
func modeCell(r stackRow, t kittui.Translator, tones map[string]kittui.TextStyle, none string) string {
	mode := r.mode
	if id, ok := modeTexts[mode]; ok {
		mode = t.Lookup(id)
	} else if mode == "" {
		mode = none
	}
	if id, ok := ceilingTexts[r.ceiling]; ok && r.mode != "none" {
		if short, ok := modeShortTexts[r.mode]; ok {
			mode = t.Lookup(short)
		}
		mode += " · " + t.Lookup(id)
	}
	switch r.trigger {
	case "interval":
		mode = t.Lookup(textCellInterval, mode, r.interval)
	case "webhook":
		mode = t.Lookup(textCellWebhook, mode)
	}
	if r.mode == "automatic" && r.ceiling == "major" {
		tones[mode] = kittui.StyleWarn
	}
	return mode
}
