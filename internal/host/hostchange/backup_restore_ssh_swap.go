package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
)

// The exchange of the SSH keys of this server. The previous ones are kept below previousKeysDir, for root only, until the
// change is confirmed or taken back, and never in the journal.

const (
	// stepRestoreSSHKeys is "backup-restore-ssh-keys <verb> <id>" for the change with the journal id: keysNew keeps the
	// keys here and puts those on standard input in their place, keysBack returns the kept ones by the recorded state on
	// standard input, and keysForget deletes them.
	stepRestoreSSHKeys = "backup-restore-ssh-keys"
	keysNew            = "new"
	keysBack           = "back"
	keysForget         = "forget"

	previousKeysDir = replacedDir + "/ssh-keys"
	keysLabel       = "<SSH keys of the old server>"
)

// keptKey is the recorded state of one exchanged key: what its files were, nil for one that was not there, and the
// fingerprints before and after.
type keptKey struct {
	Type    string    `json:"type"`
	Private *fileMeta `json:"private,omitempty"`
	Public  *fileMeta `json:"public,omitempty"`
	Old     string    `json:"old,omitempty"`
	New     string    `json:"new"`
}

func previousKeysPath(id string) string { return path.Join(restoreRoot, previousKeysDir, id) }

func runRestoreSSHKeysStep(ctx context.Context, c Command) ([]byte, error) {
	if len(c.Argv) != 3 || !ValidID(c.Argv[2]) {
		return nil, wrongStepArgs(c)
	}
	id := c.Argv[2]
	switch c.Argv[1] {
	case keysNew:
		var keys []hostKey
		if err := decodeState(c.Secret, &keys); err != nil {
			return nil, err
		}
		return nil, exchangeKeys(ctx, id, keys)
	case keysBack:
		var keys []keptKey
		if err := decodeState(c.Secret, &keys); err != nil {
			return nil, err
		}
		return nil, returnKeys(ctx, id, keys)
	case keysForget:
		return nil, forgetKeys(id)
	}
	return nil, wrongStepArgs(c)
}

func exchangeKeys(ctx context.Context, id string, keys []hostKey) error {
	if err := sweepKeptKeys(ctx); err != nil {
		return err
	}
	keep := previousKeysPath(id)
	if err := errors.Join(os.MkdirAll(keep, 0o700), os.Chmod(keep, 0o700)); err != nil {
		return because("keep the SSH keys of this server", err)
	}
	for _, k := range keys {
		if !validHostKeyType(k.Type) {
			return errors.New("the SSH keys of the old server are not usable")
		}
		if err := acceptedKey(ctx, keep, k); err != nil {
			return err
		}
		for _, suffix := range []string{"", ".pub"} {
			if err := keepKeyFile(hostKeyPath(k.Type)+suffix, path.Join(keep, hostKeyName(k.Type)+suffix)); err != nil {
				return err
			}
		}
	}
	// sshd ignores a public file that does not fit the private one, so a stop between the two costs nothing.
	for _, k := range keys {
		if err := placeKeyFile(ctx, hostKeyPath(k.Type), k.Private, k.PrivateMeta); err != nil {
			return err
		}
		if err := placeKeyFile(ctx, hostKeyPath(k.Type)+".pub", k.Public, k.PublicMeta); err != nil {
			return err
		}
	}
	return nil
}

// acceptedKey has sshd load the key alone, with the owner and permissions it gets, before anything is replaced.
func acceptedKey(ctx context.Context, keep string, k hostKey) (err error) {
	probe := path.Join(keep, "new-"+hostKeyName(k.Type))
	defer func() { err = errors.Join(err, os.Remove(probe)) }()
	if err := replaceKeyFile(probe, k.Private, k.PrivateMeta); err != nil {
		return err
	}
	if out, err := restoreRun(ctx, []string{"sshd", "-t", "-f", "/dev/null", "-h", probe}); err != nil {
		return fmt.Errorf("sshd does not accept the %s key of the old server: %s", k.Type, oneLine(string(out)+" "+err.Error()))
	}
	return nil
}

func keepKeyFile(from, to string) error {
	data, meta, err := readKeyFile(from)
	if err != nil || meta == nil {
		return err
	}
	return replaceKeyFile(to, data, fileMeta{UID: os.Geteuid(), GID: os.Getegid(), Mode: 0o600})
}

// returnKeys puts the kept keys back and removes one that was not there before. A key without a kept file was never
// replaced.
func returnKeys(ctx context.Context, id string, keys []keptKey) error {
	for _, k := range keys {
		if !validHostKeyType(k.Type) {
			return errors.New("the recorded SSH keys are not usable")
		}
		if err := returnKeyFile(ctx, id, hostKeyName(k.Type), k.New, k.Private); err != nil {
			return err
		}
		if err := returnKeyFile(ctx, id, hostKeyName(k.Type)+".pub", k.New, k.Public); err != nil {
			return err
		}
	}
	return nil
}

func returnKeyFile(ctx context.Context, id, name, changed string, meta *fileMeta) error {
	place := path.Join(restoreRoot, sshDir, name)
	if meta == nil {
		return removeKeyFile(place, changed)
	}
	data, kept, err := readKeyFile(path.Join(previousKeysPath(id), name))
	if errors.As(err, new(missingFolderError)) || err == nil && kept == nil {
		return nil
	}
	if err != nil {
		return err
	}
	return placeKeyFile(ctx, place, data, *meta)
}

// removeKeyFile removes the file while it holds the key with the fingerprint.
func removeKeyFile(p, fingerprint string) error {
	data, meta, err := readKeyFile(p)
	if err != nil || meta == nil || fingerprintIn(data) != fingerprint {
		return err
	}
	return os.Remove(p)
}

func forgetKeys(id string) error {
	return because("delete the kept SSH keys in "+previousKeysPath(id), os.RemoveAll(previousKeysPath(id)))
}

// sweepKeptKeys deletes kept keys that no change can put back any more, as after a stop right after its confirmation.
// Those of a change that did not end stay: they are the only way back.
func sweepKeptKeys(ctx context.Context) error {
	r, _ := ctx.Value(runnerKey{}).(*Runner)
	dirs, err := os.ReadDir(path.Join(restoreRoot, previousKeysDir))
	if r == nil || errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, d := range dirs {
		if !ValidID(d.Name()) {
			continue
		}
		e, err := r.Journal.Get(d.Name())
		over := errors.Is(err, ErrNoEntry) || err == nil && !e.RevertOpen() && e.Result != ResultPending && e.Result != ResultFailed
		if !over {
			continue
		}
		if err := forgetKeys(d.Name()); err != nil {
			return err
		}
	}
	return nil
}

// forgetConfirmedKeys deletes the previous keys of a change that a new login confirmed. Without them it cannot be undone.
func forgetConfirmedKeys(e *Entry) (forget func() error) {
	var st sshRestoreState
	if e.Action != ActionBackupRestoreSSH || json.Unmarshal(e.Previous, &st) != nil || len(st.Keys) == 0 {
		return func() error { return nil }
	}
	e.Reversible = false
	e.NotReversible = "the previous SSH keys of this server were deleted when the change was confirmed. To take settings back that came with " +
		"them, delete " + SSHRestoredDropIn + " and reload SSH"
	return func() error { return forgetKeys(e.ID) }
}
