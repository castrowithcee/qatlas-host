package hostchange

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
)

// ActionBackupRestoreQhost brings the state, the vault and the configuration of qhost back from a snapshot: <target>
// <snapshot> <entry>..., each an ID of CheckRestoreQhost. With the entry RestoreQhostVault the secret input is a
// RestoreVaultInput.
const ActionBackupRestoreQhost = "backup.restore-qhost"

const stepRestoreQhost = "backup-restore-qhost"

const (
	qhostStateDir   = "/var/lib/qhost"
	qhostConfigDir  = "/etc/qhost"
	deployConfigDir = "/etc/qhost-deploy"
	qhostUnit       = "qhost.service"
	qhostAccount    = "qhost"
	// metricsCopyPath is the consistent copy of the history that a backup makes (backuprun.MetricsCopy).
	metricsCopyPath = "/var/cache/qhost-backup/host/metrics.db"

	// The entries of the step that are no file of the configuration.
	RestoreQhostState   = qhostStateDir
	RestoreQhostVault   = qhostStateDir + "/vault"
	RestoreQhostMetrics = qhostStateDir + "/metrics.db"
	RestoreQhostJournal = DefaultJournalDir

	// The kinds of its entries.
	RestoreKindState   = "state"
	RestoreKindVault   = "vault"
	RestoreKindMetrics = "history"
	RestoreKindJournal = "journal"
	RestoreKindConfig  = "configuration"

	// oldJournalDir keeps the journal of the old server, a folder for each snapshot. No command reads it.
	oldJournalDir = "/var/lib/qhost-host/old-journal"
	// takenDir marks below the folder of a snapshot in replacedDir what was taken over, so that a later run leaves what
	// changed here since.
	takenDir = ".taken"
)

// qhostStateNames are the parts of the state folder that come back; everything else there belongs to the old server.
var qhostStateNames = []string{"notify-channels.json", "notify-logos", "notify-follow-allow.json", "credentials", "control-key.json",
	"control-pairings.json", "control-escrow-key.json", "control-backup-keys.json", "profile-source.json", "profile-source",
	"resource-alerts.json", "usage-history.json"}

// qhostAnewNames are parts of the state folder that this server makes anew once the state of the old one is here: its
// security baseline is what stands on the server then, and no change since the first setup raises an alarm.
var qhostAnewNames = []string{"security.db", "security.db-wal", "security.db-shm"}

var metricsNames = []string{"metrics.db", "metrics.db-wal", "metrics.db-shm"}

// configFile is a file of the configuration that comes back: shared ones are read by every deploy service, the others by
// root and the group qhost only. off says why it is left out unless chosen.
type configFile struct {
	shared bool
	off    string
}

var configFiles = map[string]configFile{
	qhostConfigDir + "/schedule.json":                 {shared: true},
	qhostConfigDir + "/areas.json":                    {shared: true},
	qhostConfigDir + "/network.json":                  {},
	qhostConfigDir + "/port-reasons.json":             {},
	qhostConfigDir + "/security.json":                 {},
	qhostConfigDir + "/profile/base.yaml":             {},
	qhostConfigDir + "/profile/base.origin.json":      {},
	qhostConfigDir + "/profile/role.yaml":             {},
	qhostConfigDir + "/profile/role.origin.json":      {},
	qhostConfigDir + "/profile/deviation.yaml":        {},
	qhostConfigDir + "/profile/deviation.origin.json": {},
	deployConfigDir + "/window.json":                  {shared: true},
	deployConfigDir + "/backup.json":                  {shared: true},
	deployConfigDir + "/display-name.json":            {shared: true, off: "the display name of this server stays unless you want the old one"},
}

// otherConfigFiles are files of the configuration that come another way.
var otherConfigFiles = map[string]string{
	qhostConfigDir + "/recipes.json":             "restore-recipes",
	qhostConfigDir + "/vpn.json":                 "set up with the VPN",
	qhostConfigDir + "/backup.json":              "the targets connected to this server stay",
	qhostConfigDir + "/backup-keys.json":         "the targets connected to this server stay",
	qhostConfigDir + "/backup-regular.json":      "switch the regular backup on with 'backup enable'",
	qhostConfigDir + "/station-permissions.json": "give the permissions of control stations again",
	qhostConfigDir + "/break-in-reaction.json":   "switch the automatic reaction on with 'host security reaction on'",
	qhostConfigDir + "/firewall-containers.nft":  "firewall comes last",
	deployConfigDir + "/station-couplings.json":  "give the permissions and grants of control stations again",
	deployConfigDir + "/firewall-ports.json":     "firewall comes last",
	deployConfigDir + "/firewall-containers.nft": "firewall comes last",
}

// RestoreVaultInput is the secret input of the action: one of both opens the vault of the snapshot.
type RestoreVaultInput struct {
	Passphrase  string `json:"passphrase,omitempty"`
	RecoveryKey string `json:"recovery_key,omitempty"`
}

// QhostRestore is what the restore of qhost asks of packages this one cannot import.
type QhostRestore interface {
	// OpenVault opens the vault in the state folder dir and answers a new machine key for it, nil when it has none. Its
	// error never holds a secret.
	OpenVault(dir string, in RestoreVaultInput) ([]byte, error)
	// CheckState tells why the host service would refuse the state in dir, CheckConfig why qhost cannot use the file of
	// the configuration that lies at p below root.
	CheckState(dir string) error
	CheckConfig(root, p string) error
	// MachineKey is the machine key of this host, nil without one; SetMachineKey stores it with the drop-in that hands
	// it to the service, or removes both when it is nil.
	MachineKey() ([]byte, error)
	SetMachineKey(ctx context.Context, key []byte) error
	// Answers returns once the host service answers.
	Answers(ctx context.Context) error
	// MoveTimers moves the timers that qhost set up to the schedule.
	MoveTimers(ctx context.Context) error
}

var qhostRestorer QhostRestore

// SetQhostRestore connects the restore of qhost to its vault, its readers and its service; the command line does it at
// start.
func SetQhostRestore(q QhostRestore) { qhostRestorer = q }

// qhostListing is what a snapshot holds of qhost.
type qhostListing struct {
	state, config map[string]bool
	has           map[string]bool
	left, unknown map[string]bool
}

// CheckRestoreQhost lists what a snapshot holds of the state and configuration of qhost and says what a restore does
// with it. All of it is foreign input. It decrypts the key of the target, so only root may call it, and it changes
// nothing.
func CheckRestoreQhost(ctx context.Context, target, snapshot string) ([]RestoreCheck, error) {
	name, t, snapshot, err := restoreSource(ActionBackupRestoreQhost, []string{target, snapshot})
	if err != nil {
		return nil, err
	}
	l := qhostListing{state: map[string]bool{}, config: map[string]bool{}, has: map[string]bool{}, left: map[string]bool{}, unknown: map[string]bool{}}
	paths := []string{qhostStateDir, qhostConfigDir, deployConfigDir, DefaultJournalDir, metricsCopyPath}
	if err := walkSnapshot(ctx, name, t, snapshot, paths, l.add); err != nil {
		return nil, err
	}
	return l.checks(snapshot), nil
}

func (l qhostListing) add(e snapshotEntry) {
	if e.Dir {
		return
	}
	switch {
	case e.Path == metricsCopyPath:
		l.has[RestoreQhostMetrics] = true
	case lexicallyUnder(DefaultJournalDir, e.Path):
		l.has[RestoreQhostJournal] = true
	case lexicallyUnder(RestoreQhostVault, e.Path):
		l.has[RestoreQhostVault] = true
	case lexicallyUnder(qhostStateDir, e.Path):
		if top := stateName(e.Path); slices.Contains(qhostStateNames, top) {
			l.state[top] = true
		} else {
			l.left[top] = true
		}
	case lexicallyUnder(qhostConfigDir, e.Path) || lexicallyUnder(deployConfigDir, e.Path):
		switch _, known := configFiles[e.Path]; {
		case known:
			l.config[e.Path] = true
		case otherConfigFiles[e.Path] != "":
			l.left[e.Path+" ("+otherConfigFiles[e.Path]+")"] = true
		default:
			l.unknown[e.Path] = true
		}
	}
}

// stateName is the first name of p below the state folder.
func stateName(p string) string {
	top, _, _ := strings.Cut(strings.TrimPrefix(p, qhostStateDir+"/"), "/")
	return top
}

// takenPath is the mark of an entry that was taken over from a snapshot.
func takenPath(snapshot, id string) string {
	return path.Join(replacedDir, snapshot, takenDir, strings.ReplaceAll(strings.TrimPrefix(id, "/"), "/", "+"))
}

// exists reports an entry of this host, a link included.
func exists(p string) bool {
	_, err := os.Lstat(path.Join(restoreRoot, p))
	return !errors.Is(err, fs.ErrNotExist)
}

func (l qhostListing) checks(snapshot string) []RestoreCheck {
	var out []RestoreCheck
	add := func(c RestoreCheck) {
		c.Name = c.ID
		if exists(takenPath(snapshot, c.ID)) {
			c.Present, c.Notes = true, []string{"taken over from this snapshot before; what changed here since stays"}
		}
		out = append(out, c)
	}
	if len(l.state) > 0 {
		add(RestoreCheck{ID: RestoreQhostState, Kind: RestoreKindState, Notes: l.stateNotes(snapshot)})
	}
	if l.has[RestoreQhostVault] {
		add(RestoreCheck{ID: RestoreQhostVault, Kind: RestoreKindVault, Notes: []string{"needs its passphrase or its recovery key, asked for without echo; " +
			"it gets a new machine key when the old server opened it at its start, and comes only together with " + RestoreQhostState}})
	}
	for _, p := range slices.Sorted(maps.Keys(l.config)) {
		c := RestoreCheck{ID: p, Kind: RestoreKindConfig}
		if why := configFiles[p].off; why != "" {
			c.Off, c.Notes = true, []string{why}
		}
		if exists(p) {
			c.Notes = append(c.Notes, "is here too: when it differs it is replaced and kept below "+path.Join(replacedDir, snapshot))
		}
		add(c)
	}
	if l.has[RestoreQhostMetrics] {
		add(RestoreCheck{ID: RestoreQhostMetrics, Kind: RestoreKindMetrics, Off: true, Notes: []string{"the load history of the old server replaces the one of this server, which is kept below " +
			path.Join(replacedDir, snapshot)}})
	}
	if l.has[RestoreQhostJournal] {
		add(RestoreCheck{ID: RestoreQhostJournal, Present: exists(path.Join(oldJournalDir, snapshot)), Kind: RestoreKindJournal, Notes: []string{"kept as an archive in " + path.Join(oldJournalDir, snapshot) +
			"; it never shows in 'host journal' and none of it can be undone here"}})
	}
	out = append(out, infoRow("never-taken-over", "never taken over, this server has its own", l.left)...)
	out = append(out, infoRow("not-covered", "not taken over, no step of the restore covers them", l.unknown)...)
	return append(out, infoRow("control-station", "not taken over by this step, restore-stations brings it back", map[string]bool{"the keys of a control station of this host (/var/lib/qhost-control*)": true})...)
}

// stateNotes say what the state brings and what of this server it replaces.
func (l qhostListing) stateNotes(snapshot string) []string {
	var here []string
	names := append(slices.Clone(qhostStateNames), "vault")
	for _, n := range names {
		if exists(path.Join(qhostStateDir, n)) {
			here = append(here, n)
		}
	}
	notes := []string{"brings " + strings.Join(slices.Sorted(maps.Keys(l.state)), ", ") + " while the host service is stopped"}
	if len(here) > 0 {
		notes = append(notes, "REPLACES what this server has: "+strings.Join(here, ", ")+", kept below "+path.Join(replacedDir, snapshot, qhostStateDir)+
			"; a vault among it opens there with its own passphrase only")
	}
	return append(notes, "the security baseline is made anew from what this server has now")
}

func restoreQhostEntries(args []string) ([]string, error) {
	if len(args) == 0 || len(args) > maxRestoreEntries {
		return nil, Argf("name 1 to %d entries", maxRestoreEntries)
	}
	for _, id := range args {
		if _, ok := configFiles[id]; !ok && !slices.Contains([]string{RestoreQhostState, RestoreQhostVault, RestoreQhostMetrics, RestoreQhostJournal}, id) {
			return nil, Argf("%q is no entry of this step", id)
		}
	}
	return unique(args), nil
}

// parseVaultInput reads the secret input of the action. The error never quotes it.
func parseVaultInput(secret []byte) (RestoreVaultInput, error) {
	var in RestoreVaultInput
	dec := json.NewDecoder(bytes.NewReader(secret))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || (in.Passphrase == "") == (in.RecoveryKey == "") {
		return in, Argf(`the vault of the snapshot needs one of both on standard input: {"passphrase":"..."} or {"recovery_key":"..."}`)
	}
	return in, nil
}

func planBackupRestoreQhost(args []string, secret []byte) (Plan, error) {
	name, t, snapshot, err := restoreSource(ActionBackupRestoreQhost, args)
	if err != nil {
		return Plan{}, err
	}
	entries, err := restoreQhostEntries(args[2:])
	if err != nil {
		return Plan{}, err
	}
	step := Command{Argv: append([]string{stepRestoreQhost, name, snapshot}, entries...), Builtin: true}
	plan := Plan{
		NotReversible: "what this server had is kept below " + path.Join(replacedDir, snapshot) + ", but not put back automatically once the host service runs with the new state",
		Live:          true,
		TakesBack:     true,
		Seal:          sealRestoreStage,
		Capture:       func(context.Context) (json.RawMessage, error) { return nil, requireListedTarget(name) },
	}
	vault := ""
	if slices.Contains(entries, RestoreQhostVault) {
		in, err := parseVaultInput(secret)
		if err != nil {
			return Plan{}, err
		}
		step.Secret, step.SecretLabel = secret, "<the passphrase or recovery key of the vault>"
		plan.Redact = [][]byte{[]byte(in.Passphrase), []byte(in.RecoveryKey)}
		vault = "The vault is opened before anything changes, so a wrong passphrase leaves this server as it is. "
	}
	plan.Sentence = fmt.Sprintf("From the snapshot %s of the backup target %s at %s, bring back %s. It is all extracted and checked first. %sThen the host service "+
		"stops, what this server has of it is moved below %s, the parts of the snapshot take its place with the account %s of this server as their owner, and the "+
		"service starts again. If anything fails on the way, all of it is put back and the service runs with the previous state.",
		snapshot, name, t.Repository(), strings.Join(entries, ", "), vault, path.Join(replacedDir, snapshot), qhostAccount)
	plan.Commands = []Command{step}
	return plan, nil
}
