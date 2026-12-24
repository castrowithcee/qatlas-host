package hostchange

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
)

// ActionBackupRestoreDeploy sets up the deploy services the old server had and binds their sources, every stack
// stopped: <target> <snapshot> <entry>..., each an ID of CheckRestoreDeploy.
const ActionBackupRestoreDeploy = "backup.restore-deploy"

const stepRestoreDeploy = "backup-restore-deploy"

const (
	restoreEnginePrefix = "engine:"
	restoreSourcePrefix = "source:"
	// systemEngine names the system engine in the entries.
	systemEngine = "system"

	RestoreKindEngine = "deploy service"
	RestoreKindSource = "source"

	deploySourcesFile = "sources.json"
	// deploySourcesFormat is the format of the list of sources (sourcesVersion of the service, which this package cannot
	// import).
	deploySourcesFormat = 2
	// defaultDeployKey is the key that one source uses; every other one has a key of its own.
	defaultDeployKey = "deploy-key"
	maxSourceURL     = 2048
)

// deployStateNames are the parts of the state of a deploy service that come back, besides its keys. The history of the
// runs, the dumps and the backups stay out, as do the grants to agents and control stations, which a person gives anew.
var deployStateNames = []string{"notify.json", "notify-follow.json", "notify-updates.json", "notify-logos", "credentials", "known_hosts", "window.json", "stack-limits.json",
	"container-metrics.json", "networks"}

// deployRightNames are the files that give rights over a deploy service.
var deployRightNames = []string{"grants.json", "station-access.json"}

func deployStateName(top string) bool {
	return slices.Contains(deployStateNames, top) || top == defaultDeployKey || strings.HasPrefix(top, defaultDeployKey+"-")
}

// DeploySource is a source of a deploy service on the old server; URL is empty for a local one.
type DeploySource struct{ Path, URL string }

// DeployRestore is what the restore of the deploy services asks of the host. engine is "system" or rootless:<user>.
type DeployRestore interface {
	// Ready tells why the deploy service of the engine cannot be set up here, nil when it can or is.
	Ready(ctx context.Context, engine string) error
	// Owner is the account that owns the state of the service.
	Owner(engine string) (uid, gid int, err error)
	// CheckState tells why the service would refuse the state in dir.
	CheckState(dir string) error
	// Stop stops the service once no run is active; one that does not run is as good. Start sets it up where it is
	// missing, starts it, returns once it answers and reports whether it had to; it changes nothing on one that runs.
	Stop(ctx context.Context, engine string) error
	Start(ctx context.Context, engine string) (changed bool, err error)
	// Bound reports a source that the service has already.
	Bound(ctx context.Context, engine, path string) (bool, error)
	// Bind binds the source with every stack of it stopped, so nothing starts before its data is back.
	Bind(ctx context.Context, engine string, s DeploySource) error
}

var deployRestorer DeployRestore

// SetDeployRestore connects the restore to the setup and the channels of the deploy services; the command line does it
// at start.
func SetDeployRestore(d DeployRestore) { deployRestorer = d }

// engineState is the state folder of the deploy service of an engine; engine is checked by the caller.
func engineState(engine string) string {
	if engine == systemEngine {
		return deployStateDir
	}
	return rootlessState(strings.TrimPrefix(engine, RootlessPrefix))
}

func validEngine(engine string) bool {
	user, rootless := strings.CutPrefix(engine, RootlessPrefix)
	return engine == systemEngine || rootless && backuprun.ValidEngineUser(user)
}

// oldEngines are the engines whose deploy service the old server had: the system engine when the snapshot has its
// state, and the rootless ones its record names.
func (f restoreFrom) oldEngines(ctx context.Context) ([]string, error) {
	files, err := snapshotFiles(ctx, f.name, f.target, f.snapshot, jobRead)
	if err != nil {
		return nil, err
	}
	out := []string{systemEngine}
	if files.engines != nil {
		rec, err := backuprun.ParseEngines(files.engines)
		if err != nil {
			return nil, err
		}
		for _, e := range rec.Engines {
			out = append(out, RootlessPrefix+e.User)
		}
	}
	return unique(out), nil
}

// oldSource is a source of the list with its own problem, empty when it can be bound.
type oldSource struct {
	DeploySource
	key, problem string
}

// oldSources reads the sources of an engine out of the snapshot. Each is foreign and checked on its own.
func (f restoreFrom) oldSources(ctx context.Context, engine string) ([]oldSource, error) {
	file := path.Join(engineState(engine), deploySourcesFile)
	data, ok, err := snapshotFile(ctx, f.name, f.target, f.snapshot, file)
	if err != nil || !ok {
		return nil, err
	}
	if err := formatnum.CheckJSON(file, "version", data, deploySourcesFormat); err != nil {
		return nil, err
	}
	var doc struct {
		Sources []struct{ Path, Kind, URL, Key string } `json:"sources"`
	}
	if json.Unmarshal(data, &doc) != nil || len(doc.Sources) > maxRestoreEntries {
		return nil, &formatnum.DamagedError{File: file}
	}
	var out []oldSource
	for _, s := range doc.Sources {
		o := oldSource{DeploySource: DeploySource{Path: s.Path, URL: s.URL}, key: s.Key}
		switch {
		case checkRestorePath(s.Path) != nil:
			o.problem = "its folder has a name that a restore does not take"
		case s.Kind == "local" && s.URL == "":
		case s.Kind != "remote" || !plainURL(s.URL):
			o.problem = "its kind or address is not usable"
		}
		out = append(out, o)
	}
	return out, nil
}

// plainURL is the first look at an address of the old server; the deploy service checks its form.
func plainURL(s string) bool {
	return s != "" && len(s) <= maxSourceURL && s[0] != '-' && !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) || unicode.IsSpace(r) })
}

// shownURL is the address without a password.
func shownURL(s string) string {
	if u, err := url.Parse(s); err == nil && u.User != nil {
		return u.Redacted()
	}
	return s
}

// CheckRestoreDeploy lists the deploy services of the old server and their sources and says what a restore does with
// each. All of it is foreign input. It decrypts the key of the target, so only root may call it, and it changes nothing.
func CheckRestoreDeploy(ctx context.Context, target, snapshot string) ([]RestoreCheck, error) {
	f, err := deployFrom(target, snapshot)
	if err != nil {
		return nil, err
	}
	engines, err := f.oldEngines(ctx)
	if err != nil {
		return nil, err
	}
	names, rights, err := f.deployNames(ctx, engines)
	if err != nil {
		return nil, err
	}
	var out []RestoreCheck
	for _, e := range engines {
		if have, ok := names[e]; ok {
			list, err := f.checkEngine(ctx, e, slices.Sorted(maps.Keys(have)))
			if err != nil {
				return nil, err
			}
			out = append(out, list...)
		}
	}
	return append(out, infoRow("rights", "not taken over, give them again on this server", rights)...), nil
}

// deployNames lists for each engine whose state the snapshot holds the parts of it that come back, and the files that
// give rights.
func (f restoreFrom) deployNames(ctx context.Context, engines []string) (names map[string]map[string]bool, rights map[string]bool, err error) {
	names, rights = map[string]map[string]bool{}, map[string]bool{}
	paths := make([]string, len(engines))
	for i, e := range engines {
		paths[i] = engineState(e)
	}
	err = walkSnapshot(ctx, f.name, f.target, f.snapshot, paths, func(e snapshotEntry) {
		i := slices.IndexFunc(paths, func(p string) bool { return lexicallyUnder(p, e.Path) })
		if i < 0 || e.Dir {
			return
		}
		top, _, _ := strings.Cut(strings.TrimPrefix(e.Path, paths[i]+"/"), "/")
		if names[engines[i]] == nil {
			names[engines[i]] = map[string]bool{}
		}
		if deployStateName(top) {
			names[engines[i]][top] = true
		}
		if slices.Contains(deployRightNames, top) {
			rights[e.Path] = true
		}
	})
	return names, rights, err
}

func deployFrom(target, snapshot string) (restoreFrom, error) {
	name, t, snapshot, err := restoreSource(ActionBackupRestoreDeploy, []string{target, snapshot})
	if err == nil && deployRestorer == nil {
		err = fmt.Errorf("this program cannot reach the deploy services")
	}
	return restoreFrom{name: name, snapshot: snapshot, target: t}, err
}

func (f restoreFrom) checkEngine(ctx context.Context, engine string, names []string) ([]RestoreCheck, error) {
	c := RestoreCheck{ID: restoreEnginePrefix + engine, Name: engine, Kind: RestoreKindEngine,
		Notes: []string{"sets the deploy service up and adds what is missing of its state, never its history of runs"}}
	if len(names) > 0 {
		c.Notes = append(c.Notes, "has there: "+strings.Join(names, ", "))
	}
	if err := deployRestorer.Ready(ctx, engine); err != nil {
		c.Problem = err.Error()
	}
	out := []RestoreCheck{c}
	sources, err := f.oldSources(ctx, engine)
	if err != nil {
		return append(out, RestoreCheck{ID: restoreSourcePrefix + engine, Name: engine, Kind: ServiceGroupInfo, Problem: "its sources cannot be read: " + err.Error()}), nil
	}
	for _, s := range sources {
		n := RestoreCheck{ID: restoreSourcePrefix + engine + ":" + s.Path, Name: s.Path, Kind: RestoreKindSource, Problem: cmp.Or(c.Problem, s.problem)}
		if n.Problem == "" && !exists(s.Path) {
			n.Problem = "its folder is not here: bring it with restore-data, then run this step again"
		}
		if n.Problem == "" {
			n.Present, _ = deployRestorer.Bound(ctx, engine, s.Path)
			n.Notes = []string{"local, without a remote", "every stack of it stays stopped until its data is back"}
			if s.URL != "" {
				n.Notes[0] = "remote " + shownURL(s.URL)
			}
			if n.Present {
				n.Notes = []string{"bound here already"}
			}
		}
		out = append(out, n)
	}
	return out, nil
}

// deployEntry is an entry of the step: an engine, or with path one of its sources.
type deployEntry struct{ id, engine, path string }

func restoreDeployEntries(args []string) ([]deployEntry, error) {
	if len(args) == 0 || len(args) > maxRestoreEntries {
		return nil, Argf("name 1 to %d entries", maxRestoreEntries)
	}
	var out []deployEntry
	for _, a := range unique(args) {
		e := deployEntry{id: a}
		if rest, ok := strings.CutPrefix(a, restoreSourcePrefix); ok {
			engine, p, _ := strings.Cut(rest, ":/")
			e.engine, e.path = engine, "/"+p
			if err := checkRestorePath(e.path); err != nil {
				return nil, err
			}
		} else {
			e.engine, _ = strings.CutPrefix(a, restoreEnginePrefix)
			if e.engine == a {
				e.engine = ""
			}
		}
		if !validEngine(e.engine) {
			return nil, Argf("%q is no entry of this step; name %s<engine> or %s<engine>:<folder>", a, restoreEnginePrefix, restoreSourcePrefix)
		}
		out = append(out, e)
	}
	return out, nil
}

func planBackupRestoreDeploy(args []string, _ []byte) (Plan, error) {
	name, t, snapshot, err := restoreSource(ActionBackupRestoreDeploy, args)
	if err != nil {
		return Plan{}, err
	}
	entries, err := restoreDeployEntries(args[2:])
	if err != nil {
		return Plan{}, err
	}
	var engines, sources []string
	for _, e := range entries {
		if e.path == "" {
			engines = append(engines, e.engine)
		} else {
			sources = append(sources, e.path+" ("+e.engine+")")
		}
	}
	var what []string
	if len(engines) > 0 {
		what = append(what, "set up the deploy service of the engines "+strings.Join(engines, ", ")+" as 'qhost deploy-service setup' does, and add what is missing of its channels, "+
			"credentials, keys and settings; what is here and differs stays and is named")
	}
	if len(sources) > 0 {
		what = append(what, "bind the sources "+strings.Join(sources, ", ")+" with EVERY STACK STOPPED, so nothing is rolled out before its data is back")
	}
	return Plan{
		Sentence: fmt.Sprintf("From the snapshot %s of the backup target %s at %s, %s. The history of the runs and the rights given to agents and control stations "+
			"are not taken over. One that fails does not hold back the others.", snapshot, name, t.Repository(), strings.Join(what, ", then ")),
		Commands:      []Command{{Argv: append([]string{stepRestoreDeploy, name, snapshot}, args[2:]...), Builtin: true}},
		NotReversible: "a source is released with 'qhost source remove'; the deploy service and what was added to its state stay",
		Live:          true,
		Seal:          sealRestoreStage,
		Capture:       func(context.Context) (json.RawMessage, error) { return nil, requireListedTarget(name) },
	}, nil
}

// deployRules let only the named parts of a deploy state through, and no link.
func deployRules(state string) copyRules {
	return copyRules{noRights: func(string) bool { return true }, leaveOut: func(p string, mode fs.FileMode) string {
		top, _, _ := strings.Cut(strings.TrimPrefix(p, state+"/"), "/")
		if p != state && !deployStateName(top) {
			return "it belongs to the old server"
		}
		return plainFiles(p, mode)
	}}
}
