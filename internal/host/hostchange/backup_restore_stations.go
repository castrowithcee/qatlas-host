package hostchange

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

// ActionBackupRestoreStations adds the coupled control stations of an old server to the key files of the accounts of the
// stations: <target> <snapshot> station:<id>... No line of the snapshot is copied: each one is read, has to be exactly
// what qhost writes and is written anew.
const ActionBackupRestoreStations = "backup.restore-stations"

const (
	// RestoreStationPrefix starts an entry of the step, followed by the id of the station.
	RestoreStationPrefix = "station:"

	// stepRestoreStations is "backup-restore-stations <add|drop> <role> <line>..." on the key file of the role.
	stepRestoreStations = "backup-restore-stations"

	restoreGroupStation = "control station"
	// maxRestoredStations bounds one run, maxStationLines a key file of a snapshot.
	maxRestoredStations = 200
	maxStationLines     = 200
	// maxStationKeysSize is stationkeys.MaxSize, which this package may not import: the host service refuses a larger file.
	maxStationKeysSize = 64 << 10
)

// stationSnapshotFolders are the folders of the key files in a snapshot, by role.
var stationSnapshotFolders = map[string]string{
	StationRoleRead:    "/var/lib/qhost-control/.ssh",
	StationRolePropose: "/var/lib/qhost-control-propose/.ssh",
}

var stationAccounts = map[string]string{StationRoleRead: "qhost-control", StationRolePropose: "qhost-control-propose"}

var stationScopes = map[string]string{StationRoleRead: "may only read", StationRolePropose: "may read and propose"}

// restoredStation is a line of a station as this step writes it.
type restoredStation struct {
	Role string `json:"role"`
	Line string `json:"line"`
}

type stationsState struct {
	Added []restoredStation `json:"added"`
}

// parseStationLine reads a line of exactly the form pairing writes for role and returns its parts.
func parseStationLine(line, role string) (id, blob, recipient string, problem string) {
	if !strings.HasPrefix(line, "restrict,") {
		return "", "", "", "it does not start with restrict, as every line of Qatlas Host does"
	}
	// The prefix of an id ends with the id and the quote of the command.
	rest, ok := strings.CutPrefix(line, strings.TrimSuffix(StationLinePrefix(""), `" `))
	id, rest, found := strings.Cut(rest, `" ssh-ed25519 `)
	if !ok || !found || !stationIDPattern.MatchString(id) {
		return "", "", "", "it has another command, further options or another key type than Qatlas Host writes"
	}
	blob, comment, _ := strings.Cut(rest, " ")
	if !validEd25519(blob) {
		return "", "", "", "its public key is no valid ssh-ed25519 key"
	}
	// The voucher stands for permissions of an invitation, which do not come along.
	voucher := strings.TrimPrefix(comment, cutVoucher(comment))
	if voucher != "" && role != StationRolePropose {
		return "", "", "", "it has a voucher, which only a station that proposes gets"
	}
	line, comment = strings.TrimSuffix(line, voucher), cutVoucher(comment)
	recipient, _ = strings.CutPrefix(comment, StationComment(role, "")+" escrow=")
	if recipient == comment {
		recipient = ""
	}
	if !pairedComment(comment, role) || stationLineOf(id, blob, role, recipient) != line {
		return "", "", "", "its comment is not the one Qatlas Host writes for the role " + role
	}
	return id, blob, recipient, ""
}

// stationLineOf is the line pairing writes, without a newline.
func stationLineOf(id, blob, role, recipient string) string {
	return StationLinePrefix(id) + "ssh-ed25519 " + blob + " " + StationComment(role, recipient)
}

// stationsView is what a snapshot means for the key files here: the checks of the entries and the lines that can be added.
type stationsView struct {
	checks []RestoreCheck
	lines  map[string]restoredStation
}

// CheckRestoreStations says what a restore does with each control station of a snapshot of a backup target. It decrypts
// the key of the target, so only root may call it, and it changes nothing.
func CheckRestoreStations(ctx context.Context, target, snapshot string) ([]RestoreCheck, error) {
	name, t, snapshot, err := restoreSource(ActionBackupRestoreStations, []string{target, snapshot})
	if err != nil {
		return nil, err
	}
	v, err := restoreStationsView(ctx, name, t, snapshot)
	return v.checks, err
}

func restoreStationsView(ctx context.Context, name string, t backuptarget.Target, snapshot string) (stationsView, error) {
	c, err := newStationsCollector()
	if err != nil {
		return c.view, err
	}
	for _, role := range stationRoles {
		files, err := snapshotFolder(ctx, name, t, snapshot, stationSnapshotFolders[role], "authorized_keys")
		data := files["authorized_keys"]
		lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		switch {
		case errors.Is(err, ErrSourceTooLarge) || len(data) > maxStationKeysSize || len(lines) > maxStationLines:
			c.info("old-file-"+role, "key file of "+stationAccounts[role],
				fmt.Sprintf("it is larger than %d bytes or has more than %d lines, so none of it is taken", maxStationKeysSize, maxStationLines))
		case err != nil:
			return c.view, err
		default:
			for i, line := range lines {
				c.line(role, i+1, line)
			}
		}
	}
	return c.done(), nil
}

// stationsCollector judges the lines of the key files of a snapshot against those here.
type stationsCollector struct {
	view            stationsView
	here            map[string]fileState
	all             []byte
	size            map[string]int
	seenID, seenKey map[string]bool
	// left are the rows of what does not come.
	left []RestoreCheck
}

func newStationsCollector() (*stationsCollector, error) {
	c := &stationsCollector{view: stationsView{lines: map[string]restoredStation{}}, here: map[string]fileState{},
		size: map[string]int{}, seenID: map[string]bool{}, seenKey: map[string]bool{}}
	for _, role := range stationRoles {
		st, err := captureFileOrMissingFolder(stationKeysFiles[role])
		if err != nil {
			return c, err
		}
		c.here[role] = st
		c.all = append(append(c.all, st.Content...), '\n')
	}
	return c, nil
}

func (c *stationsCollector) info(id, label, problem string) {
	c.left = append(c.left, RestoreCheck{ID: id, Kind: ServiceGroupInfo, Name: label, Problem: problem})
}

// line takes line n of the key file of role. What it says of a rejected line never quotes it.
func (c *stationsCollector) line(role string, n int, line string) {
	if line == "" || strings.HasPrefix(line, "#") {
		return
	}
	label := fmt.Sprintf("line %d of the key file of %s", n, stationAccounts[role])
	rowID := fmt.Sprintf("old-line-%s-%d", role, n)
	if inv, ok := parseInviteLine(line, role); ok {
		c.info(rowID, "open invitation of "+inv.id, "open invitations are left out: invite the station again if it is still wanted")
		return
	}
	id, blob, recipient, problem := parseStationLine(line, role)
	switch {
	case problem != "":
		c.info(rowID, label, problem)
	case c.seenID[id] || c.seenKey[blob]:
		c.info(rowID, label, "the snapshot names this station or its key on an earlier line already")
	default:
		c.seenID[id], c.seenKey[blob] = true, true
		c.station(role, id, blob, recipient)
	}
}

func (c *stationsCollector) station(role, id, blob, recipient string) {
	check := RestoreCheck{ID: RestoreStationPrefix + id, Kind: restoreGroupStation, Name: id + ", " + stationScopes[role] + ", " + fingerprintOfBlob(blob)}
	if recipient != "" {
		check.Notes = []string{"it keeps the keys of the backup targets of this host, as on the old one"}
	}
	added := restoredStation{role, stationLineOf(id, blob, role, recipient)}
	switch {
	case holdsKey(c.all, blob):
		check.Present = true
	case hasStationID(c.all, id):
		check.Problem = "this host has a station or an invitation of this name with another key, which stays"
	case !c.here[role].Existed:
		check.Problem = "the account " + stationAccounts[role] + " is not set up here: run 'sudo qhost update migrate', then repeat this step"
	case len(c.here[role].Content)+c.size[role]+len(added.Line)+2 > maxStationKeysSize:
		check.Problem = "the key file here has no room for it"
	default:
		c.size[role] += len(added.Line) + 1
		c.view.lines[check.ID] = added
	}
	c.view.checks = append(c.view.checks, check)
}

func (c *stationsCollector) done() stationsView {
	if len(c.view.checks) == 0 {
		c.info("control-stations", "control stations", "the snapshot holds no coupled control station")
	} else {
		c.info("station-permissions", "permissions to run actions without an approval",
			"they do not come along: give them anew with 'sudo qhost control permission add'")
	}
	c.view.checks = append(c.view.checks, c.left...)
	return c.view
}

// fingerprintOfBlob is the fingerprint of a key that validEd25519 accepted.
func fingerprintOfBlob(blob string) string {
	raw, _ := base64.StdEncoding.DecodeString(blob)
	pub, err := ssh.ParsePublicKey(raw)
	if err != nil {
		return ""
	}
	return ssh.FingerprintSHA256(pub)
}

func parseStationEntries(args []string) ([]string, error) {
	if len(args) == 0 || len(args) > maxRestoredStations {
		return nil, Argf("name 1 to %d stations as %s<id>", maxRestoredStations, RestoreStationPrefix)
	}
	var ids []string
	for i, a := range args {
		id, ok := strings.CutPrefix(a, RestoreStationPrefix)
		if !ok || !stationIDPattern.MatchString(id) || slices.Contains(args[:i], a) {
			return nil, Argf("%q is no control station of a snapshot as %s<id>, or it is named twice", a, RestoreStationPrefix)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// stationsCommands writes one command for each role with lines in added.
func stationsCommands(verb string, added []restoredStation) []Command {
	var out []Command
	for _, role := range stationRoles {
		argv := []string{stepRestoreStations, verb, role}
		for _, a := range added {
			if a.Role == role {
				argv = append(argv, a.Line)
			}
		}
		if len(argv) > 3 {
			out = append(out, Command{Argv: argv, Builtin: true})
		}
	}
	return out
}

func planRestoreStations(args []string, _ []byte) (Plan, error) {
	name, t, snapshot, err := restoreSource(ActionBackupRestoreStations, args)
	if err != nil {
		return Plan{}, err
	}
	ids, err := parseStationEntries(args[2:])
	if err != nil {
		return Plan{}, err
	}
	var st stationsState
	preview := []Command{{Argv: append([]string{stepRestoreStations, "add"}, args[2:]...), Builtin: true}}
	for _, id := range ids {
		preview = append(preview, clearPermissions(id))
	}
	return Plan{
		Sentence: fmt.Sprintf("Add the control stations %s of the server of the snapshot %s of the backup target %s at %s to the key files of the "+
			"accounts of the control stations, so their SSH keys are accepted with the role they had there. Stations that are here stay. "+
			"They get no permission to run actions without an approval. Undo removes exactly the lines this run adds.",
			strings.Join(ids, ", "), snapshot, name, t.Repository()),
		Commands: preview,
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if err := requireListedTarget(name); err != nil {
				return nil, err
			}
			view, err := restoreStationsView(ctx, name, t, snapshot)
			if err != nil {
				return nil, err
			}
			st = stationsState{}
			for _, entry := range args[2:] {
				i := slices.IndexFunc(view.checks, func(c RestoreCheck) bool { return c.ID == entry })
				switch {
				case i < 0:
					return nil, Refusef("the snapshot holds no %s", entry)
				case view.checks[i].Present:
				case view.checks[i].Problem != "":
					return nil, Refusef("%s: %s", entry, view.checks[i].Problem)
				default:
					st.Added = append(st.Added, view.lines[entry])
				}
			}
			if len(st.Added) == 0 {
				return nil, Refusef("these control stations are here already; nothing is changed")
			}
			return json.Marshal(st)
		},
		Resolve: func(context.Context) ([]Command, error) {
			cmds := stationsCommands("add", st.Added)
			for _, a := range st.Added {
				id, _, _, _ := parseStationLine(a.Line, a.Role)
				cmds = append(cmds, clearPermissions(id))
			}
			return cmds, nil
		},
		Check:        func(context.Context) error { return checkStationLines(st.Added, true) },
		PartialSteps: true,
		Live:         true,
	}, nil
}

// inverseRestoreStations removes the lines the run added, while they are as it wrote them.
func inverseRestoreStations(prev json.RawMessage) (Plan, error) {
	var st stationsState
	if err := json.Unmarshal(prev, &st); err != nil {
		return Plan{}, err
	}
	var ids []string
	for _, a := range st.Added {
		id, _, _, problem := parseStationLine(a.Line, a.Role)
		if problem != "" {
			return Plan{}, errors.New("the recorded lines of the control stations are not usable")
		}
		ids = append(ids, id)
	}
	return Plan{
		Sentence: fmt.Sprintf("Remove the lines of the control stations %s that the restore added, so their SSH keys are not accepted any more. "+
			"Other lines stay, also one of these stations whose key was swapped since.", strings.Join(ids, ", ")),
		Commands:     stationsCommands("drop", st.Added),
		Capture:      func(context.Context) (json.RawMessage, error) { return prev, nil },
		Check:        func(context.Context) error { return checkStationLines(st.Added, false) },
		PartialSteps: true,
	}, nil
}

// checkStationLines confirms that each line is in the key file of its role, or with want false in none.
func checkStationLines(lines []restoredStation, want bool) error {
	for _, a := range lines {
		st, err := captureFileOrMissingFolder(stationKeysFiles[a.Role])
		if err != nil {
			return err
		}
		if slices.Contains(strings.Split(string(st.Content), "\n"), a.Line) != want {
			return fmt.Errorf("%s does not hold the expected lines after the change", stationKeysFiles[a.Role])
		}
	}
	return nil
}

func runRestoreStationsStep(_ context.Context, c Command) ([]byte, error) {
	if len(c.Argv) < 4 || c.Argv[1] != "add" && c.Argv[1] != "drop" {
		return nil, fmt.Errorf("built-in step %s has the wrong arguments", stepRestoreStations)
	}
	verb, role, lines := c.Argv[1], c.Argv[2], c.Argv[3:]
	for _, line := range lines {
		if _, _, _, problem := parseStationLine(line, role); problem != "" {
			return nil, fmt.Errorf("built-in step %s has a line that qhost does not write", stepRestoreStations)
		}
	}
	other, err := otherStationKeys(role)
	if err != nil {
		return nil, err
	}
	if err := renewCouplings(lines, role, verb == "drop"); err != nil {
		return nil, err
	}
	var out []RestoreOutcome
	err = rewriteStationKeys(systemFileOps, role, func(old []byte) (content []byte, err error) {
		if verb == "drop" {
			return dropStationLines(old, lines)
		}
		content, out, err = addStationLines(old, other, role, lines)
		return content, err
	})
	if err != nil && !errors.Is(err, errUnchanged) && (verb != "drop" || !errors.As(err, new(missingFolderError))) {
		return nil, err
	}
	return formatOutcomes(out), nil
}

// dropStationLines removes the lines that are in old exactly and keeps every other byte.
func dropStationLines(old []byte, lines []string) ([]byte, error) {
	var kept []byte
	for _, line := range strings.SplitAfter(string(old), "\n") {
		if !slices.Contains(lines, strings.TrimSuffix(line, "\n")) {
			kept = append(kept, line...)
		}
	}
	if len(kept) == len(old) {
		return nil, errUnchanged
	}
	return kept, nil
}

// addStationLines appends the checked lines to old, the key file of role; other are the files of the other roles.
func addStationLines(old, other []byte, role string, lines []string) ([]byte, []RestoreOutcome, error) {
	content := old
	var out []RestoreOutcome
	for _, line := range lines {
		id, blob, _, _ := parseStationLine(line, role)
		status := RestoreApplied
		switch {
		case slices.Contains(strings.Split(string(content), "\n"), line):
			status = RestorePresent
		case hasStationID(content, id) || hasStationID(other, id) || holdsKey(content, blob) || holdsKey(other, blob):
			return nil, nil, fmt.Errorf("the station %s or its key appeared in a key file meanwhile; nothing is added to this file", id)
		default:
			content = appendLine(content, line)
		}
		out = append(out, RestoreOutcome{ID: RestoreStationPrefix + id, Status: status})
	}
	switch {
	case len(content) == len(old):
		return nil, out, errUnchanged
	case len(content) > maxStationKeysSize:
		return nil, nil, errors.New("the key file would get too large for the host service")
	}
	return content, out, nil
}
