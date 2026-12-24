// Package hostproposal is the check of proposals of changes of the host: which actions of the host administration
// may be proposed, and whether the arguments and keys of one fit the schema of its action. It builds plans only to
// check and show them and never reads, runs or changes anything on the host, so the host service checks a
// proposal without root, and the command that applies it checks it again with the same rules.
package hostproposal

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// viewPassword stands in for the initial password of user.create where a plan is built to check or show a
// proposal; it never reaches a command that runs.
const viewPassword = "proposal-view-only"

// notProposable are the actions a proposal may not name, with the reason. All are what the person decides alone.
var notProposable = map[string]string{
	hostchange.ActionUserSetPassword:       "a password is never part of a proposal",
	hostchange.ActionUserSetAdmin:          "administrator rights are given by a person, not proposed",
	hostchange.ActionUserEndProcesses:      "ending the processes of a user is decided by a person; it cannot be undone",
	hostchange.ActionFileWrite:             "file contents are never part of a proposal; agents get no access to files",
	hostchange.ActionProfileAssign:         "a profile is free text that a person provides; agents get no access to files",
	hostchange.ActionProfileTake:           "which state of the profile source becomes the wanted state of the host is decided by a person",
	hostchange.ActionProfileReceive:        "a control station proposes a profile with a question of its own, which names the station itself",
	hostchange.ActionFileCreateFolder:      "files and folders are changed by a person; agents get no access to files",
	hostchange.ActionFileRename:            "files and folders are changed by a person; agents get no access to files",
	hostchange.ActionFileCopy:              "files and folders are changed by a person; agents get no access to files",
	hostchange.ActionFileReplace:           "files and folders are changed by a person; agents get no access to files",
	hostchange.ActionFileRemove:            "files and folders are changed by a person; agents get no access to files",
	hostchange.ActionServiceStop:           "stopping a service is decided by a person; it can cut the connection or stop other services",
	hostchange.ActionServiceEnable:         "starting a service at boot is decided by a person, not proposed",
	hostchange.ActionServiceDisable:        "a service that no longer starts at boot is decided by a person, not proposed",
	hostchange.ActionStateAside:            "a stored state file is set aside by a person, through qhost doctor --fix",
	hostchange.ActionHostReboot:            "restarting the host stops every service and stack and is decided by a person; it cannot be undone",
	hostchange.ActionRecipeTakeOver:        "taking over a tool that is already there is decided by a person; it changes who leads that tool",
	hostchange.ActionRecipeCorrect:         "applying the corrections of a release to a tool restarts its service or stack and is decided by a person",
	hostchange.ActionRecipeTmuxConfig:      "a tmux configuration is free content that a person imports; it is never part of a proposal",
	hostchange.ActionControlRemove:         "the access of a control station is ended by a person; a proposal never touches who may reach the host",
	hostchange.ActionControlInvite:         "the access of a control station is given by a person; a proposal never touches who may reach the host",
	hostchange.ActionControlAdmit:          "another device of a control station is proposed by that station alone, with a question of its own; nobody else asks for access to the host",
	hostchange.ActionPermissionAdd:         "what a control station may run without an approval is decided by a person; a proposal never widens it",
	hostchange.ActionPermissionRemove:      "what a control station may run without an approval is decided by a person",
	hostchange.ActionFirewallTakeoverSetup: "taking the firewall over from another tool is decided by a person; it changes which firewall leads the host",
	hostchange.ActionFirewallTakeoverOff:   "turning the other firewall off is decided by a person; a mistake there can cut off every remote login",
	hostchange.ActionBackupAddTarget:       "a backup target is set up by a person, who saves its key and gives its access",
	hostchange.ActionBackupAttachTarget:    "a backup target with an existing repository needs its key, which only a person gives",
	hostchange.ActionBackupListSnapshots:   "listing the snapshots decrypts the key and access of the target, which only a person lets happen",
	hostchange.ActionBackupShowKey:         "the key of the backups is shown to a person only",
	hostchange.ActionBackupKeepKeys:        "encrypting the keys of the backups for control stations decrypts them, which only a person lets happen",
	hostchange.ActionBackupCheckTarget:     "checking a backup target decrypts its key and access, which only a person lets happen",
	hostchange.ActionFirewallOpenFrom:      "the reason of the rule is free text; a route to a port on the host opens it with a fixed reason instead",
	hostchange.ActionBackupBrowse:          "listing a snapshot decrypts the key and access of the target, which only a person lets happen",
	hostchange.ActionBackupRestoreFiles:    "restoring overwrites files and decrypts the key and access of the target, which only a person decides",
	hostchange.ActionBackupRestorePackages: "a restore of packages installs what a snapshot names and decrypts the key of the target, which only a person decides",
	hostchange.ActionBackupRestoreRecipes:  "a restore of recipes installs software and writes the settings of Docker from a snapshot, which only a person decides",
	hostchange.ActionBackupRestoreAccounts: "a restore of accounts creates accounts with the password and the groups of a snapshot, administrators included, which only a person decides",
	hostchange.ActionBackupRestoreServices: "a restore of services writes units, jobs and admin rules from a snapshot onto this server and starts them, which only a person decides",
	hostchange.ActionBackupRestoreData:     "a restore of data writes the files of a snapshot into the folders of this server, which only a person decides",
	hostchange.ActionBackupRestoreQhost:    "a restore of qhost replaces its channels, credentials and vault with those of a snapshot, which only a person decides",
	hostchange.ActionBackupRestoreDeploy:   "a restore of the deploy services brings credentials and sources of a snapshot onto this server, which only a person decides",
	hostchange.ActionBackupRestoreFirewall: "a restore of the firewall opens ports of a snapshot to everyone, which only a person decides and confirms from a new login",
	hostchange.ActionBackupRestoreStations: "a restore of control stations gives keys of another server access to this one, which only a person decides",
	hostchange.ActionBackupRestoreSSH:      "a restore of SSH changes the keys and settings that every login depends on, which only a person decides and confirms from a new login",
	hostchange.ActionBackupRestoreStacks:   "restoring stacks replaces their data and starts them, which only a person decides",
	hostchange.ActionBackupRestoreStack:    "restoring a stack replaces its data and stops it, which only a person decides",
	hostchange.ActionBackupExport:          "an archive holds every secret of the host in one file, which only a person lets be written",
	hostchange.ActionBackupImportFiles:     "restoring from an archive file overwrites files, and its content is not trusted, which only a person decides",
	hostchange.ActionBackupImportStack:     "restoring a stack from an archive file replaces its data and stops it, which only a person decides",
	hostchange.ActionStackExport:           "the archive of a stack holds its secrets and data and stops it, and its passphrase is shown to a person only",
	hostchange.ActionStackImport:           "an archive from elsewhere decides what runs on this host with which rights, which only a person lets happen",
	hostchange.ActionBackupRemoveTarget:    "removing a backup target deletes its key from the host and is decided by a person",
	hostchange.ActionBackupSettings:        "the paths the backup saves and leaves out are free content, which a person chooses",
	hostchange.ActionBackupDisable:         "switching the regular backup off leaves the host without backups and is decided by a person",
	hostchange.ActionBackupAdopt:           "taking over a backup needs the key of its repository, which only a person gives",
	hostchange.ActionNetworkPublic:         "turning the lookup of the public address on lets an outside service learn the address of the host and is decided by a person",
	hostchange.ActionVPNHubRemove:          "removing the hub deletes its private key and cuts every member off; it cannot be undone and is decided by a person",
	hostchange.ActionVPNHubExport:          "the moving package holds the private key of the hub; only a person makes it, with a password of their own",
	hostchange.ActionVPNHubImport:          "importing a moving package makes this host the hub with the key of the old one and is decided by a person",
	hostchange.ActionVPNMemberInvite:       "an invitation lets a new host into the VPN; a person makes it and hands it over",
	hostchange.ActionVPNMemberAdd:          "the answer of a new host is free text that a person pastes; it lets the host into the VPN",
	hostchange.ActionSSHCloseExternal:      "closing SSH to the outside can lock everyone out when the VPN fails and is decided by a person, who is at hand to confirm it from the VPN",
	hostchange.ActionVPNMemberRemove:       "who may reach the hosts through the VPN is decided by a person; a proposal never touches it",
	hostchange.ActionVPNJoin:               "the invitation is free text from the hub that a person pastes; joining makes a private key on this host",
	hostchange.ActionVPNDeviceAdd:          "adding a device makes a private key that only the person at the terminal may see, or takes a key the person pastes",
	hostchange.ActionVPNTakeOver:           "taking over a WireGuard that is there is decided by a person; it renames its interface and changes who leads it",
}

// NotProposable returns the actions a proposal may not name, sorted, for the help that lists them.
func NotProposable() []string { return slices.Sorted(maps.Keys(notProposable)) }

// accessGroups are the groups whose members a proposal may not change: being in both is administrator access to
// the host and to qhost, which is what user.set-admin gives.
func accessGroups() []string { return []string{hostadmin.GroupAdmin, hostadmin.GroupQhost} }

// Checker checks proposals against the actions of one registry.
type Checker struct{ r *hostchange.Registry }

// New returns the checker of the actions of r.
func New(r *hostchange.Registry) Checker { return Checker{r: r} }

// Default is the checker of the production actions. Building it reads nothing from the host.
func Default() Checker { return New(hostchange.Default()) }

// Check refuses a proposal of a change that may not be proposed or whose arguments or keys do not fit the
// schema of the action, and returns the keys in canonical form. The protection rules that depend on the host
// apply when the proposal is approved, not here.
func (c Checker) Check(action string, args, keys []string) ([]string, error) {
	if reason, ok := notProposable[action]; ok {
		return nil, fmt.Errorf("%s cannot be proposed: %s", action, reason)
	}
	if _, ok := c.r.Lookup(action); !ok {
		return nil, fmt.Errorf("unknown action %q; propose one of the actions that 'qhost help host-admin' lists", action)
	}
	if err := refuseByArgs(action, args); err != nil {
		return nil, err
	}
	canonical := make([]string, 0, len(keys))
	for _, text := range keys {
		k, err := hostchange.ParseKey(text)
		if err != nil {
			return nil, err
		}
		canonical = append(canonical, k.Line)
	}
	if len(canonical) == 0 {
		canonical = nil
	}
	if _, _, err := c.Plan(action, args, canonical, viewPassword); err != nil {
		return nil, err
	}
	return canonical, nil
}

// refuseByArgs refuses the arguments of an action that only a person may choose.
func refuseByArgs(action string, args []string) error {
	switch {
	case action == hostchange.ActionUserCreate && len(args) > 1 && slices.Contains(args[1:], hostchange.OptionAdmin):
		return errors.New("user.create cannot be proposed with the admin switch: administrator rights are given by a person")
	case action == hostchange.ActionUpdatesAutoSetup && len(args) > 1 && args[1] == hostchange.WordReboot:
		return errors.New("updates.auto-setup cannot be proposed with the automatic restart: a restart stops every service and stack, so a person switches it on")
	case (action == hostchange.ActionRecipeInstall || action == hostchange.ActionRecipeRemove) && len(args) > 0 && makesSecret(args[0]):
		return fmt.Errorf("%s of %s cannot be proposed: it makes or deletes a key in the vault of the host service, which a person does", action, args[0])
	case action == hostchange.ActionGroupSetMembers && len(args) > 0 && slices.Contains(accessGroups(), args[0]):
		return fmt.Errorf("the members of %s cannot be proposed: membership in %s and %s is administrator access, given by a person",
			args[0], hostadmin.GroupAdmin, hostadmin.GroupQhost)
	}
	return refuseOptions(action, args)
}

// refuseOptions refuses the options of a change that skip a protection.
func refuseOptions(action string, args []string) error {
	switch {
	case slices.Contains(args, hostchange.OptionPermanent):
		return fmt.Errorf("%s cannot be proposed with the option %s: only a person as root skips the checks of an exact undo",
			action, hostchange.OptionPermanent)
	case slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, hostchange.OptionReplaceChanged) }):
		return fmt.Errorf("%s cannot be proposed with the option %s: only a person who has seen the difference gives up a change made by hand",
			action, strings.TrimSuffix(hostchange.OptionReplaceChanged, "="))
	}
	return nil
}

// makesSecret says the recipe has a step that makes a secret on the host; configure never touches it.
func makesSecret(name string) bool {
	rec, ok := recipes.Default().Get(name)
	return ok && len(rec.MadeSecrets()) > 0
}

// View is the plan of a proposal as the person sees it before approving: the sentence and the commands, the
// initial password of user.create as its placeholder.
func (c Checker) View(action string, args, keys []string) (hostchange.Plan, error) {
	plan, _, err := c.Plan(action, args, keys, viewPassword)
	return plan, err
}

// Plan builds the plan of a proposal and the secret input of its action: for user.create the initial password
// the person entered and the proposed keys, for user.add-key the one proposed key. It reads nothing from the host.
func (c Checker) Plan(action string, args, keys []string, password string) (hostchange.Plan, []byte, error) {
	secret, err := c.secret(action, keys, password)
	if err != nil {
		return hostchange.Plan{}, nil, err
	}
	plan, err := c.r.Describe(action, args, secret)
	if err != nil {
		return hostchange.Plan{}, nil, fmt.Errorf("the arguments do not fit %s: %w", action, err)
	}
	return plan, secret, nil
}

func (c Checker) secret(action string, keys []string, password string) ([]byte, error) {
	switch action {
	case hostchange.ActionUserCreate:
		return json.Marshal(hostchange.CreateInput{Password: password, Keys: keys})
	case hostchange.ActionUserAddKey:
		if len(keys) != 1 {
			return nil, errors.New("user.add-key takes exactly one SSH key")
		}
		return []byte(keys[0]), nil
	}
	if len(keys) > 0 {
		return nil, fmt.Errorf("%s takes no SSH key", action)
	}
	if d, ok := c.r.Lookup(action); !ok || d.WantsSecret {
		return nil, fmt.Errorf("%s reads a secret input, which a proposal cannot carry", action)
	}
	return nil, nil
}

// NeedsPassword reports whether approving a proposal of action asks the person for the initial password.
func NeedsPassword(action string) bool { return action == hostchange.ActionUserCreate }
