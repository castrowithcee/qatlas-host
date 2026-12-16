package hostchange

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
)

// ActionBackupKeepKeys encrypts the key of every backup target for every control station that keeps the backup keys of
// this host, for targets or stations that were there before the other. It takes no arguments and cannot be proposed.
const ActionBackupKeepKeys = "backup.keep-keys"

// stepBackupKeys writes backuptarget.KeptKeysPath. Argv is the step and backupKeysKeep with the name of a target,
// backupKeysDelete with one, or backupKeysKeepAll. It decrypts the keys itself, so no output, journal or error holds
// one, and takes the stations from their key files when it runs. A key in a form that cannot be kept is left out.
const stepBackupKeys = "backup-keys"

const (
	backupKeysKeep    = "keep"
	backupKeysKeepAll = "keep-all"
	backupKeysDelete  = "delete"
)

// keptKeysPath lies beside the list of the targets.
func keptKeysPath() string {
	return filepath.Join(filepath.Dir(backupTargetsPath), filepath.Base(backuptarget.KeptKeysPath))
}

// keyDecrypter returns the key of the backups of a target.
type keyDecrypter func(ctx context.Context, target string) (string, error)

// decryptBackupKey keeps standard output apart from standard error, so that only the latter can reach an error.
func decryptBackupKey(ctx context.Context, target string) (string, error) {
	cmd := systemCommand(ctx, Command{Argv: backuptarget.DecryptArgv(backuptarget.KeyCredential(target))})
	var out, problem bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &problem
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("decrypt the key of the backup target %s: %w: %s", target, err, strings.TrimSpace(problem.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

func runBackupKeysStep(ctx context.Context, c Command, decrypt keyDecrypter, ops fileOps) error {
	one := len(c.Argv) == 3 && (c.Argv[1] == backupKeysKeep || c.Argv[1] == backupKeysDelete) && backuptarget.ValidName(c.Argv[2])
	if !one && (len(c.Argv) != 2 || c.Argv[1] != backupKeysKeepAll) {
		return fmt.Errorf("built-in step %s has the wrong arguments", stepBackupKeys)
	}
	old, err := readKeptKeys()
	if err != nil {
		return err
	}
	if c.Argv[1] == backupKeysDelete {
		return writeKeptKeys(old, old.With(c.Argv[2], nil), ops)
	}
	stations, err := keepingStations()
	if err != nil {
		return err
	}
	next, names := old, c.Argv[2:]
	if !one {
		if names, err = backupTargetNames(); err != nil {
			return err
		}
		next = backuptarget.KeptKeys{Targets: map[string]map[string]string{}}
	}
	for _, n := range names {
		sealed, err := sealForStations(ctx, n, stations, decrypt)
		if err != nil {
			return err
		}
		next = next.With(n, sealed)
	}
	return writeKeptKeys(old, next, ops)
}

// sealForStations encrypts the key of target for each station, by recipient. The recipients are checked already, so
// what Seal refuses is the form of the key, and that key is left out.
func sealForStations(ctx context.Context, target string, stations []keepingStation, decrypt keyDecrypter) (map[string]string, error) {
	if len(stations) == 0 {
		return nil, nil
	}
	key, err := decrypt(ctx, target)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, s := range stations {
		if sealed, err := keyescrow.Seal(s.recipient, target, key); err == nil {
			out[s.recipient] = sealed
		}
	}
	return out, nil
}

func backupTargetNames() ([]string, error) {
	st, err := readBackupTargets()
	if err != nil {
		return nil, err
	}
	return slices.Sorted(maps.Keys(st.Targets)), nil
}

// readKeptKeys reads the file without following a link; a missing one holds no key.
func readKeptKeys() (backuptarget.KeptKeys, error) {
	cur, err := captureFile(keptKeysPath())
	if err != nil {
		return backuptarget.KeptKeys{}, err
	}
	return backuptarget.ParseKeptKeys(cur.Content)
}

// writeKeptKeys replaces the file as a whole, since the host service may read it at any time; nothing to change writes
// nothing. A new file gets root:qhost and its mode from its folder, like the list of the targets.
func writeKeptKeys(old, next backuptarget.KeptKeys, ops fileOps) error {
	if reflect.DeepEqual(old.Targets, next.Targets) {
		return nil
	}
	data, err := next.Marshal()
	if err != nil {
		return err
	}
	path := keptKeysPath()
	if len(data) > MaxFileContent {
		return fmt.Errorf("%s would be larger than %d bytes", path, MaxFileContent)
	}
	cur, err := captureFile(path)
	if err != nil {
		return err
	}
	if !cur.Existed {
		return writeFile(path, data, ops)
	}
	dir, name, err := openParentDir(path)
	if err != nil {
		return err
	}
	defer unix.Close(dir)
	return replaceAt(dir, name, data, cur.Meta.UID, cur.Meta.GID, cur.Meta.Mode)
}

// keepNewKey is what setting up the target name adds to its plan when a control station keeps the backup keys of this
// host: the end of the sentence and the step. Without one both are empty.
func keepNewKey(name string) (sentence string, cmds []Command, err error) {
	stations, err := keepingStations()
	if err != nil || len(stations) == 0 {
		return "", nil, err
	}
	return fmt.Sprintf(" The key is also encrypted for each control station that keeps the backup keys of this host (%s) and written to %s, "+
			"where that station fetches it.", stationIDs(stations), backuptarget.KeptKeysPath),
		[]Command{{Argv: []string{stepBackupKeys, backupKeysKeep, name}, Builtin: true}}, nil
}

// notKeptNotice names the keys of the targets names that a control station should keep and cannot.
func notKeptNotice(names ...string) string {
	stations, err := keepingStations()
	if err != nil {
		return ""
	}
	kept, err := readKeptKeys()
	if err != nil {
		return ""
	}
	var open []string
	for _, n := range names {
		if slices.ContainsFunc(stations, func(s keepingStation) bool { return kept.Targets[n][s.recipient] == "" }) {
			open = append(open, n)
		}
	}
	if len(open) == 0 {
		return ""
	}
	return fmt.Sprintf("the key of the backup target %s is not kept by the control stations (%s), because it holds characters or a length that "+
		"cannot be kept; save it yourself off this host", strings.Join(open, ", "), stationIDs(stations))
}

func planBackupKeepKeys(args []string, _ []byte) (Plan, error) {
	if len(args) != 0 {
		return Plan{}, Argf("%s takes no arguments", ActionBackupKeepKeys)
	}
	stations, err := keepingStations()
	if err != nil {
		return Plan{}, err
	}
	names, err := backupTargetNames()
	if errors.As(err, new(missingFolderError)) {
		err = nil
	}
	if err != nil {
		return Plan{}, fmt.Errorf("read the backup targets: %w", err)
	}
	orNone := func(s string) string {
		if s == "" {
			return "none"
		}
		return s
	}
	return Plan{
		Sentence: fmt.Sprintf("Encrypt the key of each backup target of this host (%s) for each control station that keeps the backup keys "+
			"of this host (%s) and write the results to %s, where that station fetches its own. What is there for a station that no longer "+
			"keeps them is removed. No key is written in plain text.",
			orNone(strings.Join(names, ", ")), orNone(stationIDs(stations)), backuptarget.KeptKeysPath),
		Commands:      []Command{{Argv: []string{stepBackupKeys, backupKeysKeepAll}, Builtin: true}},
		NotReversible: "it only writes encrypted copies of the keys, which the same action makes anew",
		Capture: func(context.Context) (json.RawMessage, error) {
			kept, err := readKeptKeys()
			switch {
			case err != nil || len(kept.Targets) > 0:
				return nil, err
			case len(stations) == 0:
				return nil, Refusef("no control station keeps the backup keys of this host: a station does so only when its invitation " +
					"allowed it, so remove the station and invite it again")
			case len(names) == 0:
				return nil, Refusef("there is no backup target yet; setting one up encrypts its key for the control stations as well")
			}
			return nil, nil
		},
		Notice: func() string { return notKeptNotice(names...) },
	}, nil
}
