package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/oldaccounts"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// stillConfirmOnly are the commands that do not ask at a terminal yet; the list only shrinks and then goes.
var stillConfirmOnly = strings.Fields(`backup-restore-host-discard control-device-import control-device-propose control-propose-check-stack
	control-propose-profile control-propose-recipe control-propose-restart-container control-propose-restart-service
	control-propose-restart-stack control-propose-update-stack control-propose-updates control-rekey control-stacks-access
	deploy-service-setup doctor grant-add grant-remove hook-service-setup profile-apply profile-source-remove profile-source-set
	proposal-approve proposal-run stack-handover-resolve stack-promote uninstall update`)

// useAnswers puts a person at the terminal who gives the answers in turn and no once they are used up. An answer runs
// first what before holds under its index. The questions are returned.
func useAnswers(t *testing.T, before map[int]func(), answers ...bool) *[]string {
	t.Helper()
	old := clitext.Terminal
	t.Cleanup(func() { clitext.Terminal = old })
	asked := &[]string{}
	clitext.Terminal = clitext.AskTerminal{Attached: func() bool { return true }, Ask: func(_ *cobracli.Gate, question string) error {
		i := len(*asked)
		*asked = append(*asked, question)
		if f := before[i]; f != nil {
			f()
		}
		if i < len(answers) && answers[i] {
			return nil
		}
		return &cli.Failure{Code: output.CodeConfirmationDeclined, Usage: true, Message: "confirmation was declined",
			NextStep: "No change was made."}
	}}
	return asked
}

// ranActions keeps the actions of the demo registry that ran.
type ranActions []string

func (r *ranActions) Run(_ context.Context, c hostchange.Command) ([]byte, error) {
	*r = append(*r, c.Argv[len(c.Argv)-1])
	return []byte("[]\n"), nil // an empty list of snapshots
}

// demoActions has every action of this version with a demo of its plan, so that a command reaches its action without the
// host the real one needs.
func demoActions(t *testing.T) *hostchange.Registry {
	t.Helper()
	real, demo := hostchange.DefaultWithFirewall(hostchange.FirewallHost{}), hostchange.NewRegistry()
	for _, id := range real.IDs() {
		def, _ := real.Lookup(id)
		if err := demo.Register(hostchange.Definition{ID: id, WantsSecret: def.WantsSecret, Plan: func([]string, []byte) (hostchange.Plan, error) {
			return hostchange.Plan{Sentence: "Demo.", NotReversible: "demo", Live: id == hostchange.ActionBackupListSnapshots,
				Commands: []hostchange.Command{{Argv: []string{"demo", id}}}}, nil
		}}); err != nil {
			t.Fatal(err)
		}
	}
	return demo
}

// confirmCall is a command line that reaches the action want, with what it reads from standard input.
type confirmCall struct {
	args        []string
	want, stdin string
}

func call1(want string, args ...string) func(*testing.T) confirmCall {
	return func(*testing.T) confirmCall { return confirmCall{args: args, want: want} }
}

// onHub is call1 on a host that is the hub of a VPN.
func onHub(want string, args ...string) func(*testing.T) confirmCall {
	return func(t *testing.T) confirmCall {
		useVPNFixture(t, true, hubState())
		return confirmCall{args: args, want: want}
	}
}

// restoreCall is a step of the restore of a host, whose snapshot has what every step takes over by default.
func restoreCall(use, want string) func(*testing.T) confirmCall {
	return func(t *testing.T) confirmCall {
		useRestoreSnapshot(t)
		return confirmCall{args: []string{"backup", use, "disk", "0123abcd"}, want: want}
	}
}

func useRestoreSnapshot(t *testing.T) {
	t.Helper()
	open := false
	useRestoreFirewall(t, &open)
	rec, err := compareRecord(context.Background(), "disk", "0123abcd")
	if err != nil {
		t.Fatal(err)
	}
	var old hostdescription.Description
	if err := json.Unmarshal(rec.Description, &old); err != nil {
		t.Fatal(err)
	}
	old.Software = hostdescription.Software{PackageManager: "apt", Packages: []string{"htop"}, Recipes: []hostdescription.Recipe{{Name: "docker", Status: "installed"}}}
	data, _ := json.Marshal(old)
	useCompare(t, hostchange.SnapshotRecord{Description: data}, nil)
	oldHere, oldRecipes, oldAccounts, oldData, oldServices, oldQhost, oldDeploy, oldSSH, oldStations := restoreHere, restoreRecipes, restoreAccounts, restoreData, restoreServices, restoreQhost, restoreDeploy, restoreSSH, restoreStations
	t.Cleanup(func() {
		restoreHere, restoreRecipes, restoreAccounts, restoreData, restoreServices, restoreQhost, restoreDeploy, restoreSSH, restoreStations = oldHere, oldRecipes, oldAccounts, oldData, oldServices, oldQhost, oldDeploy, oldSSH, oldStations
	})
	restoreHere = func() pkgmgr.Env {
		return pkgmgr.Env{FS: fstest.MapFS{"etc/os-release": {Data: []byte("ID=debian\n")}},
			Run: func(_ context.Context, name string, _ ...string) ([]byte, error) {
				if name == "apt-cache" {
					return []byte("htop\n"), nil
				}
				return nil, nil
			}}
	}
	restoreRecipes = func(context.Context, string, string) (hostchange.RecipeChecks, error) {
		return hostchange.RecipeChecks{Recipes: []hostchange.RecipeCheck{{Name: "docker"}}}, nil
	}
	restoreAccounts = func(context.Context, string, string) (hostchange.AccountChecks, error) {
		return hostchange.AccountChecks{Plan: oldaccounts.Plan{Accounts: []oldaccounts.AccountPlan{{Account: oldaccounts.Account{Name: "anna"}, Number: 1002}}}}, nil
	}
	restoreData = func(context.Context, string, string) ([]hostchange.DataCheck, error) {
		return []hostchange.DataCheck{{Path: "/srv/app", Files: 2}}, nil
	}
	restoreServices = func(context.Context, string, string) ([]hostchange.ServiceCheck, error) {
		return []hostchange.ServiceCheck{{Path: "/etc/cron.d/demo", Group: hostchange.ServiceGroupCron}}, nil
	}
	checks := func(context.Context, string, string) ([]hostchange.RestoreCheck, error) {
		return []hostchange.RestoreCheck{{ID: "demo", Name: "demo"}}, nil
	}
	restoreQhost, restoreDeploy, restoreSSH, restoreStations = checks, checks, checks, checks
}

func useParts(t *testing.T) {
	t.Helper()
	useRestoreParts(t, control.RestoreParts{Way: "folders", Folders: []string{"/srv/shop/data"}}, nil)
}

// confirmCalls has a command line for every command with --confirm that asks at a terminal, by its path.
var confirmCalls = map[string]func(*testing.T) confirmCall{
	"host apply": call1(hostchange.ActionUserLock, "host", "apply", hostchange.ActionUserLock, "demo-user"),
	"host undo": func(t *testing.T) confirmCall {
		id := appliedChange(t)
		return confirmCall{args: []string{"host", "undo", id}, want: "old"}
	},
	"control invite": func(t *testing.T) confirmCall {
		useInviteHost(t, true)
		return confirmCall{args: []string{"control", "invite", "--id", "office"}, want: hostchange.ActionControlInvite}
	},
	"control remove":            call1(hostchange.ActionControlRemove, "control", "remove", "office"),
	"control permission add":    call1(hostchange.ActionPermissionAdd, "control", "permission", "add", "desk", "services", "--key", demoStationKey),
	"control permission remove": call1(hostchange.ActionPermissionRemove, "control", "permission", "remove", "desk", "services"),
	"network domain add":        call1(hostchange.ActionNetworkDomainAdd, "network", "domain", "add", "blog.example.org"),
	"network domain remove":     call1(hostchange.ActionNetworkDomainRemove, "network", "domain", "remove", "blog.example.org"),
	"network public":            call1(hostchange.ActionNetworkPublic, "network", "public", "on"),
	"route add":                 call1(hostchange.ActionRouteAdd, "route", "add", "app.example.org", "host", "9000"),
	"route remove":              call1(hostchange.ActionRouteRemove, "route", "remove", "app.example.org"),
	"software install":          call1(hostchange.ActionRecipeInstall, "software", "install", "test-tool", "mode=loud"),
	"software configure":        call1(hostchange.ActionRecipeConfigure, "software", "configure", "test-tool", "mode=loud"),
	"software correct":          call1(hostchange.ActionRecipeCorrect, "software", "correct", "test-tool"),
	"software remove":           call1(hostchange.ActionRecipeRemove, "software", "remove", "test-tool"),
	"software take-over":        call1(hostchange.ActionRecipeTakeOver, "software", "take-over", "test-tool"),
	"software switch":           call1(hostchange.ActionProxySwitch, "software", "switch", "caddy"),
	"software unban":            call1(hostchange.ActionFail2banUnban, "software", "unban", "fail2ban", "sshd", "192.0.2.7"),
	"profile assign": func(*testing.T) confirmCall {
		return confirmCall{args: []string{"profile", "assign", "role"}, want: hostchange.ActionProfileAssign, stdin: takenProfile}
	},
	"profile unassign": call1(hostchange.ActionProfileUnassign, "profile", "unassign", "role"),
	"profile source take": func(t *testing.T) confirmCall {
		startFakeHostService(t, fakeHandlers{control.ProfileSourceFileCommand: demoSource})
		useProfileDir(t)
		return confirmCall{args: []string{"profile", "source", "take", "role", "web.yaml"}, want: hostchange.ActionProfileTake}
	},
	"vpn hub setup": func(t *testing.T) confirmCall {
		useVPNFixture(t, true, "")
		return confirmCall{args: []string{"vpn", "hub", "setup", "vpn.example.org"}, want: hostchange.ActionVPNHubSetup}
	},
	"vpn hub remove": onHub(hostchange.ActionVPNHubRemove, "vpn", "hub", "remove"),
	"vpn hub export": func(t *testing.T) confirmCall {
		useMoveFixture(t, cliMovePassword)
		return confirmCall{args: []string{"vpn", "hub", "export", filepath.Join(t.TempDir(), "move.pkg")}, want: hostchange.ActionVPNHubExport}
	},
	"vpn hub import": func(t *testing.T) confirmCall {
		useMoveFixture(t, cliMovePassword)
		path, _ := movePackage(t, cliMovePassword)
		return confirmCall{args: []string{"vpn", "hub", "import", path}, want: hostchange.ActionVPNHubImport}
	},
	"vpn members invite": onHub(hostchange.ActionVPNMemberInvite, "vpn", "members", "invite", "web-1"),
	"vpn members accept": onHub(hostchange.ActionVPNMemberAdd, "vpn", "members", "accept", "answer"),
	"vpn members remove": onHub(hostchange.ActionVPNMemberRemove, "vpn", "members", "remove", "web-1"),
	"vpn devices add":    onHub(hostchange.ActionVPNDeviceAdd, "vpn", "devices", "add", "phone"),
	"vpn devices remove": onHub(hostchange.ActionVPNMemberRemove, "vpn", "devices", "remove", "phone"),
	"vpn ssh close":      onHub(hostchange.ActionSSHCloseExternal, "vpn", "ssh", "close"),
	"vpn ssh open":       onHub(hostchange.ActionSSHOpenExternal, "vpn", "ssh", "open"),
	"vpn join": func(t *testing.T) confirmCall {
		useVPNFixture(t, false, "")
		inv := "qhost-vpn-invitation-v1:0123456789abcdef:vpn.example.org:51820:" + vpnDemoKey("h") + ":10.99.0.3/24:20990101000000Z"
		return confirmCall{args: []string{"vpn", "join", inv}, want: hostchange.ActionRecipeInstall + " " + hostchange.ActionVPNJoin}
	},
	"vpn take-over": func(t *testing.T) confirmCall {
		useVPNFixture(t, true, "")
		useVPNDetect(t)
		return confirmCall{args: []string{"vpn", "take-over", "wg0", "--dns-name", "vpn.example.org"}, want: hostchange.ActionVPNTakeOver}
	},
	"backup enable":           call1(hostchange.ActionBackupEnable, "backup", "enable", "disk"),
	"backup disable":          call1(hostchange.ActionBackupDisable, "backup", "disable"),
	"backup run":              call1(hostchange.ActionBackupRun, "backup", "run"),
	"backup settings":         call1(hostchange.ActionBackupSettings, "backup", "settings", "--keep-daily", "3"),
	"backup target check":     call1(hostchange.ActionBackupCheckTarget, "backup", "target", "check", "disk"),
	"backup target show-key":  call1(hostchange.ActionBackupShowKey, "backup", "target", "show-key", "disk"),
	"backup target remove":    call1(hostchange.ActionBackupRemoveTarget, "backup", "target", "remove", "disk"),
	"backup target keep-keys": call1(hostchange.ActionBackupKeepKeys, "backup", "target", "keep-keys"),
	"backup target snapshots": func(t *testing.T) confirmCall {
		return confirmCall{args: []string{"backup", "target", "snapshots", "disk"}, want: hostchange.ActionBackupListSnapshots}
	},
	"backup target add": func(t *testing.T) confirmCall {
		newBackupCLIFixture(t, backuptarget.ConfirmPart, "")
		return confirmCall{args: []string{"backup", "target", "add", "box", "local", "path=/srv/backup"}, want: hostchange.ActionBackupAddTarget}
	},
	"backup adopt": func(t *testing.T) confirmCall {
		id := useForeignBackup(t, "restic", inventedSecret(t))
		return confirmCall{args: []string{"backup", "adopt", id, "old", "local", "path=/srv/restic-repo"}, want: hostchange.ActionBackupAdopt}
	},
	"backup browse":  call1(hostchange.ActionBackupBrowse, "backup", "browse", "disk", "0123abcd"),
	"backup restore": call1(hostchange.ActionBackupRestoreFiles, "backup", "restore", "disk", "0123abcd", "/etc/hosts"),
	"backup export":  call1(hostchange.ActionBackupExport, "backup", "export", "disk", "0123abcd", "/srv/out.zip"),
	"backup import":  call1(hostchange.ActionBackupImportFiles, "backup", "import", "/srv/in.tar", "/etc/hosts"),
	"backup import-stack": func(t *testing.T) confirmCall {
		useParts(t)
		return confirmCall{args: []string{"backup", "import-stack", "/srv/in.tar", "shop"}, want: hostchange.ActionBackupImportStack}
	},
	"backup restore-stack": func(t *testing.T) confirmCall {
		useParts(t)
		return confirmCall{args: []string{"backup", "restore-stack", "disk", "0123abcd", "shop"}, want: hostchange.ActionBackupRestoreStack}
	},
	"backup restore-packages": restoreCall("restore-packages", hostchange.ActionBackupRestorePackages),
	"backup restore-recipes":  restoreCall("restore-recipes", hostchange.ActionBackupRestoreRecipes),
	"backup restore-accounts": restoreCall("restore-accounts", hostchange.ActionBackupRestoreAccounts),
	"backup restore-data":     restoreCall("restore-data", hostchange.ActionBackupRestoreData),
	"backup restore-services": restoreCall("restore-services", hostchange.ActionBackupRestoreServices),
	"backup restore-qhost":    restoreCall("restore-qhost", hostchange.ActionBackupRestoreQhost),
	"backup restore-deploy":   restoreCall("restore-deploy", hostchange.ActionBackupRestoreDeploy),
	"backup restore-stacks": func(t *testing.T) confirmCall {
		engineHost(t, useFolderHost(t))
		startFakeService(t, fakeHandlers{control.StatusCommand: func(json.RawMessage) any {
			return control.StatusResult{Engine: control.EngineStatus{Stacks: []control.StackStatus{{Name: "shop"}}}}
		}})
		return restoreCall("restore-stacks", hostchange.ActionBackupRestoreStacks)(t)
	},
	"backup restore-firewall": restoreCall("restore-firewall", hostchange.ActionBackupRestoreFirewall),
	"backup restore-ssh":      restoreCall("restore-ssh", hostchange.ActionBackupRestoreSSH),
	"backup restore-stations": restoreCall("restore-stations", hostchange.ActionBackupRestoreStations),
	"stack export": func(t *testing.T) confirmCall {
		newStackExportFixture(t, backuptarget.ConfirmPart)
		startFakeService(t, fakeHandlers{})
		return confirmCall{args: []string{"stack", "export", "shop", "/srv/shop.tar.age"}, want: hostchange.ActionStackExport}
	},
	"stack import": func(t *testing.T) confirmCall {
		f := newImportFixture(t)
		startFakeService(t, f.handlers)
		return confirmCall{args: []string{"stack", "import", f.file, "--folder", f.folder, "--passphrase-stdin"}, want: hostchange.ActionStackImport, stdin: f.pass + "\n"}
	},
}

// appliedChange leaves a change in the journal of the demo host, whose undo runs "demo-set alpha old", and returns its id.
func appliedChange(t *testing.T) string {
	t.Helper()
	code, out, errOut := run(t, "host", "apply", "demo.set", "alpha", "new", "--confirm", "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	return decode(t, out)["journal_id"].(string)
}

// TestEveryCommandWithConfirmAsksAtATerminal runs every command line that takes --confirm three times without it: where
// nobody can answer it ends as unconfirmed, at a terminal the answer no changes nothing, and one yes runs its action.
func TestEveryCommandWithConfirmAsksAtATerminal(t *testing.T) {
	root, _, _, err := newRoot()
	if err != nil {
		t.Fatal(err)
	}
	rest := slices.Clone(stillConfirmOnly)
	var paths []string
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		if c.Flags().Lookup("confirm") != nil {
			path := strings.TrimPrefix(c.CommandPath(), root.Name()+" ")
			if i := slices.Index(rest, strings.ReplaceAll(path, " ", "-")); i >= 0 {
				rest = slices.Delete(rest, i, i+1)
			} else {
				paths = append(paths, path)
			}
		}
		for _, s := range c.Commands() {
			walk(s)
		}
	}
	walk(root)
	if len(rest) > 0 {
		t.Errorf("no longer commands with --confirm: %v", rest)
	}
	slices.Sort(paths)
	if known := slices.Sorted(maps.Keys(confirmCalls)); !slices.Equal(paths, known) {
		t.Fatalf("give every command with --confirm that asks at a terminal a command line in confirmCalls\ncommands %q\nknown    %q", paths, known)
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) { checkAsks(t, confirmCalls[path]) })
	}
}

func checkAsks(t *testing.T, prepare func(*testing.T) confirmCall) {
	newChangeFixture(t, 0)
	useHostWindow(t)
	useSoftwareEnv(t, nil, recipe.NewState())
	call := prepare(t)
	ran := &ranActions{}
	changeEnv.exec = ran
	if call.args[0] != "host" || call.args[1] != "undo" {
		demo := demoActions(t)
		changeEnv.registry = func() *hostchange.Registry { return demo }
	}
	// outcome is the exit code, the number of questions and what ran.
	outcome := func(asked *[]string, code int, errText string) string {
		if call.stdin != "" {
			useStdin(t, strings.NewReader(call.stdin))
		}
		got, _, errOut := run(t, call.args...)
		if got != code || !strings.Contains(errOut, errText) {
			t.Fatalf("code %d, want %d with %q, stderr %q", got, code, errText, errOut)
		}
		return fmt.Sprintf("%d asked, ran %s", len(*asked), strings.Join(*ran, " "))
	}
	if got := outcome(&[]string{}, cli.ExitUsage, string(output.CodeConfirmationRequired)); got != "0 asked, ran " {
		t.Fatalf("without a terminal: %s", got)
	}
	asked := useAnswers(t, nil)
	if got := outcome(asked, cli.ExitUsage, string(output.CodeConfirmationDeclined)); got != "1 asked, ran " {
		t.Fatalf("no: %s, %q", got, *asked)
	}
	if q := (*asked)[0]; len(strings.Fields(q)) < 4 || !strings.HasSuffix(q, "?") {
		t.Errorf("the question names no effect: %q", q)
	}
	asked = useAnswers(t, nil, true)
	if got := outcome(asked, 0, ""); got != "1 asked, ran "+call.want {
		t.Fatalf("yes: %s, %q", got, *asked)
	}
}
