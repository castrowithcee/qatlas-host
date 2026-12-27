package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

// The backup actions set up, check and remove a target of the backups of the host (internal/host/backuptarget) and show
// its key again. The first argument is the name of the target. None of them can be proposed: they handle the key of
// the backups and the access to the target.
const (
	ActionBackupAddTarget    = "backup.add-target"
	ActionBackupCheckTarget  = "backup.check-target"
	ActionBackupRemoveTarget = "backup.remove-target"
	ActionBackupShowKey      = "backup.show-key"
)

// The list of the targets and the folder of their credentials; tests point them at a temporary tree.
var (
	backupTargetsPath   = backuptarget.FilePath
	backupCredentialDir = backuptarget.CredentialDir
)

const (
	backupKeyLabel    = "<key of the backups>"
	backupAccessLabel = "<access to the target>"
)

// backupPreviewSecret stands in for the input of backup.add-target where its plan is only shown: a key with its
// confirmation and every field of the access, so that the plan of each kind can be built.
var backupPreviewSecret = []byte(`{"key":"preview-only-backup-key","confirm":"key",` +
	`"access":{"password":"preview","private_key":"preview","key_id":"preview","secret_key":"preview"}}`)

// backupTargetState is the journaled state of backup.add-target: the target it set up.
type backupTargetState struct {
	Name string `json:"name"`
}

func registerBackupActions(r *Registry) error {
	byName := func(plan func(string) (Plan, error)) func([]string, []byte) (Plan, error) {
		return func(args []string, _ []byte) (Plan, error) {
			if len(args) != 1 || !backuptarget.ValidName(args[0]) {
				return Plan{}, Argf("the action takes the name of a backup target: 1 to 32 lowercase letters, digits and dashes")
			}
			return plan(args[0])
		}
	}
	for _, d := range []Definition{
		{ID: ActionBackupAddTarget, WantsSecret: true, LooksWithoutSecret: true, PreviewSecret: backupPreviewSecret, Plan: planBackupAdd, Inverse: inverseBackupAdd},
		{ID: ActionBackupAttachTarget, WantsSecret: true, LooksWithoutSecret: true, PreviewSecret: backupPreviewSecret, Plan: planBackupAttach, Inverse: inverseBackupAdd},
		{ID: ActionBackupListSnapshots, Plan: byName(planBackupListSnapshots)},
		{ID: ActionBackupCheckTarget, Plan: byName(planBackupCheck)},
		{ID: ActionBackupShowKey, Plan: byName(planBackupShowKey)},
		{ID: ActionBackupKeepKeys, Plan: planBackupKeepKeys},
	} {
		if err := r.Register(d); err != nil {
			return err
		}
	}
	if err := registerBackupRestoreActions(r); err != nil {
		return err
	}
	return RegisterBackupRunActions(r, DefaultBackupHost())
}

// planBackupAdd sets up a target: <name> <kind> [key=value]..., the input as backuptarget.Input. A key that was not
// confirmed refuses the plan, so nothing is set up without the confirmation.
func planBackupAdd(args []string, secret []byte) (Plan, error) {
	n, err := parseNewTarget(ActionBackupAddTarget, args, secret, backuptarget.ParseInput)
	if err != nil {
		return Plan{}, err
	}
	t := n.target
	return n.plan(fmt.Sprintf("Set up the backup target %s at %s: encrypt %s with systemd-creds into %s, create the %s "+
		"repository at the target with %s init and add the target to %s. Nothing secret is written in plain text.",
		n.name, t.Repository(), n.what(), backuptarget.CredentialDir, t.Program(), t.Program(), backuptarget.FilePath),
		"init", backuptarget.Repo.Init)
}

// newTarget is a target that is not listed yet, with its key and the content of its access credential.
type newTarget struct {
	name   string
	target backuptarget.Target
	in     backuptarget.Input
	access []byte
}

// parseNewTarget reads the arguments <name> <kind> [key=value]... of the action and its secret input.
func parseNewTarget(action string, args []string, secret []byte, input func([]byte) (backuptarget.Input, error)) (newTarget, error) {
	if len(args) < 2 || !backuptarget.ValidName(args[0]) {
		return newTarget{}, Argf("%s takes the name of the target (1 to 32 lowercase letters, digits and dashes), its kind and its settings", action)
	}
	n := newTarget{name: args[0]}
	var err error
	if n.target, err = backuptarget.ParseArgs(args[1], args[2:]); err != nil {
		return newTarget{}, Argf("%v", err)
	}
	if n.in, err = input(secret); err != nil {
		return newTarget{}, Argf("%v", err)
	}
	if n.access, err = backuptarget.AccessContent(n.target, n.in.Access); err != nil {
		return newTarget{}, Argf("%v", err)
	}
	return n, nil
}

// what names the secrets that are encrypted.
func (n newTarget) what() string {
	if n.access != nil {
		return "the key of the backups and the access to the target"
	}
	return "the key of the backups"
}

// plan encrypts the secrets, runs the operation op of the tool in the unit of the job, which has to end well, and adds
// the target to the list.
func (n newTarget) plan(sentence, job string, op func(backuptarget.Repo) []string) (Plan, error) {
	name := n.name
	kept, keep, err := keepNewKey(name)
	if err != nil {
		return Plan{}, err
	}
	return Plan{
		Sentence: sentence + kept,
		Commands: append(targetCommands(name, n.target, n.in.Key, n.access, job, op), keep...),
		Redact:   append(n.in.Secrets(), n.access),
		Capture: func(context.Context) (json.RawMessage, error) {
			if err := refuseTakenTarget(name); err != nil {
				return nil, err
			}
			return json.Marshal(backupTargetState{Name: name})
		},
		Check:  func(context.Context) error { return checkBackupTarget(name, true) },
		Notice: func() string { return notKeptNotice(name) },
	}, nil
}

// targetCommands encrypt the key and, where the target needs it, the access of the target name, run the operation op
// of the tool of the target in the unit of the job and add the target to the list.
func targetCommands(name string, t backuptarget.Target, key string, access []byte, job string, op func(backuptarget.Repo) []string) []Command {
	cmds := []Command{
		{Argv: []string{"mkdir", "-p", "-m", "0700", backuptarget.CredentialDir}},
		{Argv: backuptarget.EncryptArgv(backuptarget.KeyCredential(name)), Secret: []byte(key), SecretLabel: backupKeyLabel},
	}
	if access != nil {
		cmds = append(cmds, Command{Argv: backuptarget.EncryptArgv(backuptarget.AccessCredential(name)), Secret: access, SecretLabel: backupAccessLabel})
	}
	return append(cmds,
		Command{Argv: backuptarget.UnitArgv(name, t, job, op)},
		Command{Argv: append([]string{stepBackupTarget, backupTargetSet, name}, t.Args()...), Builtin: true})
}

// refuseTakenTarget refuses a name that the list holds or whose credential files exist: an existing credential is
// never overwritten, since it may be the only key of a repository.
func refuseTakenTarget(name string) error {
	st, err := readBackupTargets()
	if err != nil {
		return err
	}
	if _, ok := st.Targets[name]; ok {
		return Refusef("the backup target %s is set up already", name)
	}
	for _, cred := range []string{backuptarget.KeyCredential(name), backuptarget.AccessCredential(name)} {
		if _, err := os.Lstat(filepath.Join(backupCredentialDir, cred)); !errors.Is(err, fs.ErrNotExist) {
			return Refusef("%s exists already and is not overwritten; move it away or choose another name", backuptarget.CredentialPath(cred))
		}
	}
	_, err = readKeptKeys() // a file the last step could not change refuses before anything is set up
	return err
}

// checkBackupTarget checks that the list holds the target and its key exists, or, with present false, that both are gone.
func checkBackupTarget(name string, present bool) error {
	st, err := readBackupTargets()
	if err != nil {
		return err
	}
	_, listed := st.Targets[name]
	_, statErr := os.Lstat(filepath.Join(backupCredentialDir, backuptarget.KeyCredential(name)))
	switch {
	case present && (!listed || statErr != nil):
		return fmt.Errorf("the backup target %s is not listed with its key after the change", name)
	case !present && (listed || !errors.Is(statErr, fs.ErrNotExist)):
		return fmt.Errorf("the backup target %s or its key is still there after the change", name)
	}
	return nil
}

func inverseBackupAdd(prev json.RawMessage) (Plan, error) {
	var st backupTargetState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	if !backuptarget.ValidName(st.Name) {
		return Plan{}, errors.New("the recorded state of the backup target is not usable")
	}
	return Plan{
		Sentence: fmt.Sprintf("Remove the backup target %s again: delete its encrypted key, the copies of it for control "+
			"stations and its access and take it off the list. A repository that was created at the target stays there.", st.Name),
		Commands: removeBackupCommands(st.Name),
		Check:    func(context.Context) error { return checkBackupTarget(st.Name, false) },
	}, nil
}

func removeBackupCommands(name string) []Command {
	return []Command{
		{Argv: []string{"rm", "-f", backuptarget.CredentialPath(backuptarget.KeyCredential(name)),
			backuptarget.CredentialPath(backuptarget.AccessCredential(name))}},
		{Argv: []string{stepBackupTarget, backupTargetDelete, name}, Builtin: true},
		{Argv: []string{stepBackupKeys, backupKeysDelete, name}, Builtin: true},
	}
}

func (h BackupHost) planBackupRemove(name string) (Plan, error) {
	return Plan{
		Sentence: fmt.Sprintf("Remove the backup target %s: delete its encrypted key and access from %s and the copies of the key for "+
			"control stations from %s and take it off %s. A station that fetched the key keeps it. "+
			"The repository at the target stays; only the key you saved opens it from now on.",
			name, backuptarget.CredentialDir, backuptarget.KeptKeysPath, backuptarget.FilePath),
		Commands: removeBackupCommands(name),
		NotReversible: "the encrypted key and access are deleted from the host and not kept; the repository at the target stays " +
			"and opens with the key you saved",
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if err := h.requireTargetFree(ctx, name); err != nil {
				return nil, err
			}
			_, err := readKeptKeys()
			return nil, err
		},
		Check: func(context.Context) error { return checkBackupTarget(name, false) },
	}, nil
}

// planBackupShowKey writes the key to the output of the change, never to the journal or the action log.
func planBackupShowKey(name string) (Plan, error) {
	return Plan{
		Sentence: fmt.Sprintf("Show the key of the backups of the target %s: decrypt it with systemd-creds and write it to the output only.", name),
		Commands: []Command{{Argv: backuptarget.DecryptArgv(backuptarget.KeyCredential(name))}},
		Live:     true, NotReversible: "it only shows the key and changes nothing",
		Capture: func(context.Context) (json.RawMessage, error) { return nil, requireListedTarget(name) },
	}, nil
}

// listedTarget reads the target from the list, which the group qhost may read, so the terminal interface builds the
// plans that use it without root.
func listedTarget(name string) (backuptarget.Target, error) {
	st, err := backuptarget.Read(backupTargetsPath)
	if err != nil {
		return backuptarget.Target{}, fmt.Errorf("read the backup targets: %w", err)
	}
	t, ok := st.Targets[name]
	if !ok {
		return backuptarget.Target{}, Argf("there is no backup target %s", name)
	}
	return t, nil
}

func planBackupCheck(name string) (Plan, error) {
	t, err := listedTarget(name)
	if err != nil {
		return Plan{}, err
	}
	var cmds []Command
	what := "whether the repository opens with its key"
	if space := backuptarget.SpaceArgv(name, t); space != nil {
		cmds = append(cmds, Command{Argv: space})
		what = "the free space and " + what
	}
	cmds = append(cmds, Command{Argv: backuptarget.UnitArgv(name, t, "check", backuptarget.Repo.Open)})
	return Plan{
		Sentence: fmt.Sprintf("Check the backup target %s at %s: show %s.", name, t.Repository(), what),
		Commands: cmds, Live: true, NotReversible: "it only reads the target and changes nothing",
	}, nil
}

func requireListedTarget(name string) error {
	st, err := readBackupTargets()
	if err != nil {
		return err
	}
	if _, ok := st.Targets[name]; !ok {
		return Refusef("there is no backup target %s", name)
	}
	return nil
}
