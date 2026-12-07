package doctor

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/service"
)

const (
	systemFolder = "/srv/stacks"
	aliceFolder  = "/home/alice/stacks"
	// unknownID is a number that has no account in the fixture.
	unknownID = 4242
)

// owned is a stat result with other owner numbers, as the faked lstat gives it for a path.
type owned struct {
	fs.FileInfo
	uid, gid uint32
}

func (o owned) Sys() any { return &syscall.Stat_t{Uid: o.uid, Gid: o.gid} }

type chown struct {
	path     string
	uid, gid int
}

// foldersFixture is a host with the deploy service of the system engine and one bound folder with a stack. Paths
// that are in numbers have the faked owner; the test user owns everything else and is the only account. chowns
// records the changes; nothing is ever changed for real.
type foldersFixture struct {
	*fixture
	numbers map[string][2]uint32
	chowns  []chown
}

func newFoldersFixture(t *testing.T) *foldersFixture {
	t.Helper()
	f := &foldersFixture{fixture: newFixture(t), numbers: map[string][2]uint32{}}
	f.setUpDeploy()
	f.bind(DeployStateDir, systemFolder)
	f.write(systemFolder+"/compose.yaml", []byte("services:\n  web:\n    image: example/web:1\n    volumes:\n      - ./files:/files\n"), 0o644)
	f.write(systemFolder+"/.qatlas/settings.yaml", []byte("x: 1\n"), 0o644)
	f.write(systemFolder+"/secrets.env", []byte("KEY=value\n"), 0o640)
	f.write(systemFolder+"/files/upload.bin", nil, 0o644)
	f.write(systemFolder+"/data/db.bin", nil, 0o644)
	f.env.Deploy = deploysetup.Host{
		Lstat: func(p string) (os.FileInfo, error) {
			info, err := os.Lstat(p)
			if n, ok := f.numbers[strings.TrimPrefix(p, f.root)]; ok && err == nil {
				return owned{info, n[0], n[1]}, nil
			}
			return info, err
		},
		Chown: func(p string, uid, gid int) error {
			f.chowns = append(f.chowns, chown{strings.TrimPrefix(p, f.root), uid, gid})
			return nil
		},
	}
	f.env.Folders = Folders{Granted: func(user, dir string) (bool, error) { return true, nil }}
	return f
}

// bind writes the sources file of the state directory with one bound folder.
func (f *foldersFixture) bind(stateDir, folder string) {
	f.t.Helper()
	id := strings.ReplaceAll(strings.TrimPrefix(folder, "/"), "/", "-")
	f.write(stateDir+"/sources.json", []byte(`{"version":2,"sources":[{"id":"`+id+`","path":"`+folder+`","kind":"local"}]}`), 0o600)
	if got := service.BoundDirs(filepath.Join(f.root, stateDir)); len(got) != 1 || got[0] != folder {
		f.t.Fatalf("the fixture binds %v, want %s; the sources file format changed", got, folder)
	}
}

func (f *foldersFixture) own(path string, uid, gid uint32) { f.numbers[path] = [2]uint32{uid, gid} }

func TestNoDeployServiceHasNoStackFoldersInfo(t *testing.T) {
	f := newFixture(t)
	got := f.want("folders-setup", kit.SeverityInfo)
	if !strings.Contains(got.Cause, "no stack folder is bound") {
		t.Errorf("cause %q", got.Cause)
	}
}

func TestNoBoundFolderIsInfoNotError(t *testing.T) {
	f := newFoldersFixture(t)
	_ = os.Remove(filepath.Join(f.root, DeployStateDir, "sources.json"))
	got := f.want("folders-system-grant", kit.SeverityInfo)
	if !strings.Contains(got.Cause, "no stack folder is bound") {
		t.Errorf("cause %q", got.Cause)
	}
	f.want("folders-system-owners", kit.SeverityOK)
}

func TestHealthyStackFolders(t *testing.T) {
	f := newFoldersFixture(t)
	f.env.Folders.PlanSecure = func(context.Context, string) ([]string, func(context.Context) error, error) { return nil, nil, nil }
	f.env.Folders.MissingData = func(context.Context, string) ([]StackData, error) { return nil, nil }
	f.env.Folders.StackCheck = func(context.Context, string) (control.StacksCheckResult, error) {
		return control.StacksCheckResult{}, nil
	}
	n := 0
	for _, x := range f.run().Findings {
		if x.Area == areaFolders {
			n++
			if x.Severity != kit.SeverityOK {
				t.Errorf("%s is %s: %s %s", x.ID, x.Severity, x.Cause, x.Reason)
			}
		}
	}
	if n != 5 {
		t.Errorf("%d findings", n)
	}
}

func TestGrantMissingOffersTheRepairOfTheSystemEngineOnly(t *testing.T) {
	f := newFoldersFixture(t)
	f.env.Folders.Granted = func(string, string) (bool, error) { return false, nil }
	granted := 0
	f.env.Folders.Grant = func(context.Context) error { granted++; return nil }
	_, rep := f.repair("folders-system-grant.srv-stacks")
	if err := rep.Run(context.Background()); err != nil || granted != 1 {
		t.Errorf("granted %d, error %v", granted, err)
	}
	if !strings.Contains(strings.Join(rep.Display, "\n"), "ReadWritePaths=-"+systemFolder) {
		t.Errorf("display %v", rep.Display)
	}
	f.root0 = false
	f.want("folders-system-grant", kit.SeverityUnchecked)
}

func TestGitThatIsNotRootOnlyIsAnErrorWithTheSecureRepair(t *testing.T) {
	f := newFoldersFixture(t)
	secured := 0
	f.env.Folders.PlanSecure = func(_ context.Context, dir string) ([]string, func(context.Context) error, error) {
		if dir != systemFolder {
			t.Errorf("planned for %s", dir)
		}
		return []string{"3 entries of .git change"}, func(context.Context) error { secured++; return nil }, nil
	}
	_, rep := f.repair("folders-system-git.srv-stacks")
	if rep.Display[0] != "qhost source secure "+systemFolder {
		t.Errorf("display %v", rep.Display)
	}
	if err := rep.Run(context.Background()); err != nil || secured != 1 {
		t.Errorf("secured %d, error %v", secured, err)
	}
	f.env.Folders.PlanSecure = func(context.Context, string) ([]string, func(context.Context) error, error) {
		return nil, nil, errors.New("a link in .git")
	}
	got := f.want("folders-system-git.srv-stacks", kit.SeverityError)
	if got.Repair != nil || !strings.Contains(got.Cause, "a link in .git") {
		t.Errorf("%+v", got)
	}
}

func TestMissingDataDirectoriesAreRepairedOnlyWithOneProposedOwner(t *testing.T) {
	f := newFoldersFixture(t)
	f.env.Folders.MissingData = func(context.Context, string) ([]StackData, error) {
		return []StackData{
			{Stack: "web", Dirs: []control.DirInfo{{Path: "data", Owner: "1000:1000"}}},
			{Stack: "db", Dirs: []control.DirInfo{{Path: "data", Owner: "1000:1000"}, {Path: "log", Owner: "999:999"}}},
			{Stack: "fine"},
		}, nil
	}
	var made []string
	f.env.Folders.CreateData = func(_ context.Context, user, stack string) error { made = append(made, user+"/"+stack); return nil }
	_, rep := f.repair("folders-system-data.web")
	if rep.Display[0] != "qhost stack datadir web --yes" {
		t.Errorf("display %v", rep.Display)
	}
	if err := rep.Run(context.Background()); err != nil || len(made) != 1 || made[0] != "/web" {
		t.Errorf("made %v, error %v", made, err)
	}
	if got := f.want("folders-system-data.db", kit.SeverityError); got.Repair != nil {
		t.Error("two owners are proposed, so nothing is guessed")
	}
	if _, ok := f.run().Find("folders-system-data.fine"); ok {
		t.Error("a stack without a finding is reported")
	}
}

func TestStackCheckFindingsAreTakenOverWithoutRepair(t *testing.T) {
	f := newFoldersFixture(t)
	f.env.Folders.StackCheck = func(context.Context, string) (control.StacksCheckResult, error) {
		return control.StacksCheckResult{Stacks: []control.StackReport{{Stack: "web", Findings: []control.CheckFinding{
			{Rule: "tracked-secrets-env", Severity: "error", Cause: "secrets.env is tracked", Fix: "untrack it"},
			{Rule: "no-backup", Severity: "warning", Cause: "no backup", Fix: "add one"},
		}}}}, nil
	}
	got := f.want("folders-system-check.web-tracked-secrets-env", kit.SeverityError)
	if got.Cause != "secrets.env is tracked" || got.NextStep != "untrack it" || got.Repair != nil {
		t.Errorf("%+v", got)
	}
	f.want("folders-system-check.web-no-backup", kit.SeverityWarning)

	f.env.Folders.StackCheck = func(context.Context, string) (control.StacksCheckResult, error) {
		return control.StacksCheckResult{}, errors.New("the service is not running")
	}
	if got := f.want("folders-system-check", kit.SeverityUnchecked); !strings.Contains(got.Reason, "not running") {
		t.Errorf("reason %q", got.Reason)
	}
}

func TestProxyNetworkWarningOfStackCheckReachesTheDoctor(t *testing.T) {
	f := newFoldersFixture(t)
	f.env.Folders.StackCheck = func(context.Context, string) (control.StacksCheckResult, error) {
		return control.StacksCheckResult{Stacks: []control.StackReport{{Stack: "web", Findings: []control.CheckFinding{
			{Rule: "proxy-network-not-connected", Severity: "warning", Cause: "container web-app-1 is not in the network", Fix: "Run 'qhost stack deploy web'."},
		}}}}, nil
	}
	got := f.want("folders-system-check.web-proxy-network-not-connected", kit.SeverityWarning)
	if !strings.Contains(got.Cause, "web-app-1") || !strings.Contains(got.NextStep, "qhost stack deploy web") {
		t.Errorf("%+v", got)
	}
}

func TestOwnersWithoutAccountInTheFolderAreFoundOutsideDataAndTransferredToRoot(t *testing.T) {
	f := newFoldersFixture(t)
	f.want("folders-system-owners", kit.SeverityOK)
	uid := uint32(os.Getuid())
	f.own(systemFolder+"/.qatlas", unknownID, uid)
	f.own(systemFolder+"/secrets.env", uid, unknownID)
	f.own(systemFolder+"/.qatlas/settings.yaml", unknownID, unknownID)
	// The data folder and the source of a bind mount hold numbers of containers; they stay.
	f.own(systemFolder+"/data", unknownID, unknownID)
	f.own(systemFolder+"/data/db.bin", unknownID, unknownID)
	f.own(systemFolder+"/files/upload.bin", unknownID, unknownID)

	got, rep := f.repair("folders-system-owners.srv-stacks")
	if got.Severity != kit.SeverityError || got.Subject != systemFolder {
		t.Fatalf("%+v", got)
	}
	for _, want := range []string{".qatlas (owner 4242)", "secrets.env (group 4242)", ".qatlas/settings.yaml (owner 4242, group 4242)"} {
		if !strings.Contains(got.Cause, want) {
			t.Errorf("cause %q lacks %q", got.Cause, want)
		}
	}
	if strings.Contains(got.Cause, "data") || strings.Contains(got.Cause, "files") {
		t.Errorf("a data folder is named: %q", got.Cause)
	}
	if len(f.chowns) != 0 {
		t.Fatalf("the check changed %v", f.chowns)
	}
	shown := strings.Join(rep.Display, "\n")
	if !strings.Contains(shown, "chown -h 0: "+systemFolder+"/.qatlas\n") || !strings.Contains(shown, "chown -h :0 "+systemFolder+"/secrets.env") ||
		!strings.Contains(shown, "chown -h 0:0 "+systemFolder+"/.qatlas/settings.yaml") {
		t.Errorf("display %q", shown)
	}
	if err := rep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := map[chown]bool{
		{systemFolder + "/.qatlas", 0, -1}: true, {systemFolder + "/secrets.env", -1, 0}: true,
		{systemFolder + "/.qatlas/settings.yaml", 0, 0}: true,
	}
	if len(f.chowns) != len(want) {
		t.Fatalf("changes %v", f.chowns)
	}
	for _, c := range f.chowns {
		if !want[c] {
			t.Errorf("unexpected change %v", c)
		}
	}
}

func TestOwnersCheckFollowsNoLinkAndKeepsTheFolderItselfIn(t *testing.T) {
	f := newFoldersFixture(t)
	f.dir("/elsewhere", 0o755)
	if err := os.Symlink(filepath.Join(f.root, "elsewhere"), filepath.Join(f.root, systemFolder, "link")); err != nil {
		t.Fatal(err)
	}
	f.own("/elsewhere", unknownID, unknownID)
	f.want("folders-system-owners", kit.SeverityOK)
	f.own(systemFolder+"/link", unknownID, unknownID) // the link itself
	f.own(systemFolder, unknownID, unknownID)
	got, rep := f.repair("folders-system-owners.srv-stacks")
	if !strings.Contains(got.Cause, "link (owner 4242") || !strings.Contains(got.Cause, ". (owner 4242") {
		t.Errorf("cause %q", got.Cause)
	}
	if err := rep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.chowns {
		if strings.HasPrefix(c.path, "/elsewhere") {
			t.Errorf("followed the link: %v", c)
		}
	}
	if len(f.chowns) != 2 {
		t.Errorf("changes %v", f.chowns)
	}
}

func TestOwnersOfAFolderWhoseDataFoldersCannotBeToldAreUnchecked(t *testing.T) {
	f := newFoldersFixture(t)
	f.write("/srv/not-a-folder", nil, 0o644)
	f.bind(DeployStateDir, "/srv/not-a-folder")
	got := f.want("folders-system-owners.srv-not-a-folder", kit.SeverityUnchecked)
	if !strings.Contains(got.Reason, "data folders cannot be told") {
		t.Errorf("reason %q", got.Reason)
	}
}

func TestFolderChecksNeedRoot(t *testing.T) {
	f := newFoldersFixture(t)
	f.own(systemFolder+"/secrets.env", unknownID, unknownID)
	f.root0 = false
	for _, id := range []string{"folders-system-grant", "folders-system-owners"} {
		if got := f.want(id, kit.SeverityUnchecked); !strings.Contains(got.Reason, "sudo qhost doctor") {
			t.Errorf("%s: reason %q", id, got.Reason)
		}
	}
}

// setUpFolderInstance adds the rootless instance of alice with one bound folder to the folders fixture.
func (f *foldersFixture) setUpFolderInstance() {
	f.t.Helper()
	f.write("/etc/tmpfiles.d/qhost-deploy-alice.conf", []byte("d "+aliceChannel+" 2750 alice qhost -\n"), 0o644)
	f.write("/etc/passwd", []byte(instancePasswd), 0o644)
	f.write("/etc/group", []byte(instanceGroups), 0o644)
	f.write("/home/alice/.config/systemd/user/docker.service", []byte("[Service]\n"), 0o644)
	f.dir(aliceState, 0o700)
	f.bind(aliceState, aliceFolder)
	f.write(aliceFolder+"/compose.yaml", []byte("services:\n  web:\n    image: example/web:1\n"), 0o644)
	f.write(aliceFolder+"/secrets.env", []byte("KEY=value\n"), 0o640)
}

func TestRootlessFolderOwnersGoToTheUserAndItsGroup(t *testing.T) {
	f := newFoldersFixture(t)
	f.setUpFolderInstance()
	f.want("folders-alice-owners", kit.SeverityOK)
	f.own(aliceFolder+"/secrets.env", unknownID, unknownID)
	_, rep := f.repair("folders-alice-owners.home-alice-stacks")
	if err := rep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(f.chowns) != 1 || f.chowns[0] != (chown{aliceFolder + "/secrets.env", 1001, 1001}) {
		t.Errorf("changes %v", f.chowns)
	}
	// The grant of a rootless engine is reported but not repaired, and the system engine only has .git.
	f.env.Folders.Granted = func(user, _ string) (bool, error) { return user == "", nil }
	f.env.Folders.Grant = func(context.Context) error { return nil }
	r := f.run()
	if got, ok := r.Find("folders-alice-grant.home-alice-stacks"); !ok || got.Severity != kit.SeverityError || got.Repair != nil {
		t.Errorf("%+v (found %v)", got, ok)
	}
	f.env.Folders.PlanSecure = func(context.Context, string) ([]string, func(context.Context) error, error) { return nil, nil, nil }
	if _, ok := f.run().Find("folders-alice-git"); ok {
		t.Error(".git of a rootless folder is checked")
	}
}
