package hostchange

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

const (
	idHere  = "0123456789abcdef0123456789abcdef"
	idOther = "fedcba9876543210fedcba9876543210"
)

// originHost makes the host machine-id (idHere, or none) and an empty private folder; it returns the folder.
func originHost(t *testing.T, hostID string) string {
	t.Helper()
	dir := t.TempDir()
	stage := filepath.Join(dir, "stage")
	if err := os.Mkdir(stage, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "root"), 0o755); err != nil {
		t.Fatal(err)
	}
	oldStage, oldID, oldRoot := unpackStage, hostMachineID, hostRoot
	unpackStage, hostMachineID, hostRoot = stage, filepath.Join(dir, "machine-id"), filepath.Join(dir, "root")
	t.Cleanup(func() { unpackStage, hostMachineID, hostRoot = oldStage, oldID, oldRoot })
	if hostID != "" {
		writeOrigin(t, hostMachineID, hostID+"\n")
	}
	return stage
}

func writeOrigin(t *testing.T, name, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// lockedSamples holds one path of each locked part, and one inside a locked folder.
var lockedSamples = []string{
	"/etc/fstab", "/etc/crypttab", "/etc/mdadm/mdadm.conf", "/etc/mdadm.conf", "/etc/lvm/lvm.conf",
	"/etc/network/interfaces", "/etc/netplan/50-cloud-init.yaml", "/etc/systemd/network/10-a.network",
	"/etc/NetworkManager/system-connections/a.nmconnection", "/etc/sysconfig/network-scripts/ifcfg-a",
	"/etc/resolv.conf", "/etc/machine-id", "/etc/cloud/cloud.cfg",
	"/etc/default/grub", "/etc/kernel/postinst.d/x", "/etc/initramfs-tools/conf.d/x", "/etc/modprobe.d/x.conf", "/etc/dracut.conf.d/x.conf",
	"/etc/passwd", "/etc/group", "/etc/shadow", "/etc/gshadow", "/etc/subuid", "/etc/subgid", "/etc/credstore.encrypted/x.cred",
	"/etc/apt/apt.conf.d/x", "/etc/apt/sources.list", "/etc/apt/sources.list.d/ubuntu.sources", "/etc/dpkg/dpkg.cfg", "/etc/dnf/dnf.conf",
	"/etc/alternatives/editor", "/etc/selinux/config",
}

func TestForeignReasonNamesEveryLockedPartAndSparesTheRest(t *testing.T) {
	for _, p := range lockedSamples {
		if foreignReason(p) == "" || !touchesForeignLock(p) {
			t.Errorf("%s is not locked", p)
		}
	}
	for _, p := range []string{"/etc/hosts", "/etc/ssh/sshd_config", "/etc/default/locale", "/etc/systemd/system/a.service", "/etc/apt/keyrings/a.gpg",
		"/etc/apt/trusted.gpg.d/a.gpg", "/etc/apt/sources.list.d/vendor.sources", "/etc/passwd-x", "/srv/app"} {
		if foreignReason(p) != "" {
			t.Errorf("%s is locked: %s", p, foreignReason(p))
		}
	}
	for _, p := range []string{"/etc", "/etc/apt", "/etc/systemd", "/etc/default", "/"} {
		if foreignReason(p) != "" || (p != "/" && !touchesForeignLock(p)) {
			t.Errorf("%s: the folder above locked parts is wrong (%q)", p, foreignReason(p))
		}
	}
}

func TestRestorePlanOfAFolderAboveNamesTheLockedPartsAndTakesTheMachineID(t *testing.T) {
	restoreTargets(t)
	plan, lines := restoreLines(t, "/", "/etc")
	if !slices.Contains(lines, builtinPrefix+stepBackupOrigin+" /etc") {
		t.Errorf("no origin step:\n%s", strings.Join(lines, "\n"))
	}
	if !strings.Contains(strings.Join(lines, "\n"), "--include /etc/machine-id") {
		t.Errorf("the machine-id is not extracted:\n%s", strings.Join(lines, "\n"))
	}
	for _, p := range lockedSamples[:1] {
		if !strings.Contains(plan.Sentence, p) {
			t.Errorf("the sentence lacks %s: %s", p, plan.Sentence)
		}
	}
	if !strings.Contains(plan.Sentence, reasonDisks) || !strings.Contains(plan.Sentence, "another folder") {
		t.Errorf("sentence: %s", plan.Sentence)
	}
	if !plan.Live {
		t.Error("the plan does not show the parts it leaves out while it runs")
	}
	idx := func(prefix string) int {
		return slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, prefix) })
	}
	if !(idx("find ") < idx(builtinPrefix+stepBackupOrigin) && idx(builtinPrefix+stepBackupOrigin) < idx("cp ")) {
		t.Errorf("the step does not run between the check and the copy:\n%s", strings.Join(lines, "\n"))
	}
}

func TestRestorePlanWithoutLockedPartsOrIntoAFolderHasNoOriginStep(t *testing.T) {
	restoreTargets(t)
	for _, args := range [][]string{{"/", "/etc/hosts", "/srv/app"}, {"/srv/restored", "/etc"}, {"/srv/restored", "/etc/fstab"}} {
		plan, lines := restoreLines(t, args...)
		if strings.Contains(strings.Join(lines, "\n"), stepBackupOrigin) || strings.Contains(strings.Join(lines, "\n"), "machine-id") ||
			strings.Contains(plan.Sentence, "another server") || plan.Live {
			t.Errorf("%v:\n%s\n%s", args, strings.Join(lines, "\n"), plan.Sentence)
		}
	}
}

func TestImportPlanOfAFolderAboveHasTheOriginStep(t *testing.T) {
	file := archiveFile(t, testTar(t, [2]string{"etc/hosts", "h"}))
	plan, err := planBackupImportFiles([]string{file, "/", "/etc"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(displays(plan.Commands), builtinPrefix+stepBackupOrigin+" /etc") || !strings.Contains(plan.Sentence, reasonDisks) || !plan.Live {
		t.Errorf("%v\n%s", displays(plan.Commands), plan.Sentence)
	}
}

// fillStage writes the files below the private folder.
func fillStage(t *testing.T, stage string, files ...string) {
	t.Helper()
	for _, f := range files {
		writeOrigin(t, stage+f, "x")
	}
}

func TestOriginStepOfAnotherServerLeavesOutEveryLockedPartBelowTheFolder(t *testing.T) {
	for name, stageID := range map[string]string{"other machine-id": idOther, "no machine-id": "", "same hostname, new server": idOther} {
		stage := originHost(t, idHere)
		kept := []string{"/etc/hosts", "/etc/ssh/sshd_config", "/etc/apt/keyrings/a.gpg", "/etc/apt/sources.list.d/vendor.sources"}
		fillStage(t, stage, append(slices.Clone(lockedSamples), kept...)...)
		if stageID != "" {
			writeOrigin(t, stage+machineIDPath, stageID+"\n")
		}
		out, err := runBackupOriginStep(Command{Argv: []string{stepBackupOrigin, "/etc"}, Builtin: true})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, p := range lockedSamples {
			if _, err := os.Lstat(stage + p); err == nil && (stageID != "" || p != "/etc/machine-id") {
				t.Errorf("%s: %s was kept", name, p)
			}
		}
		for _, p := range kept {
			if _, err := os.Lstat(stage + p); err != nil {
				t.Errorf("%s: %s was removed", name, p)
			}
		}
		for _, want := range []string{"left out /etc/fstab: " + reasonDisks, "left out /etc/netplan: " + reasonNetwork, "left out /etc/apt/apt.conf.d: " + reasonPackages} {
			if !strings.Contains(string(out), want) {
				t.Errorf("%s: output lacks %q:\n%s", name, want, out)
			}
		}
	}
}

func TestOriginStepOfTheSameServerChangesNothing(t *testing.T) {
	stage := originHost(t, idHere)
	fillStage(t, stage, lockedSamples...)
	writeOrigin(t, stage+machineIDPath, idHere+"\n")
	if _, err := runBackupOriginStep(Command{Argv: []string{stepBackupOrigin, "/etc", "/etc/fstab"}, Builtin: true}); err != nil {
		t.Fatal(err)
	}
	for _, p := range lockedSamples {
		if _, err := os.Lstat(stage + p); err != nil {
			t.Errorf("%s is gone on the same server", p)
		}
	}
}

func TestOriginStepTreatsAnUnclearOriginAsAnotherServer(t *testing.T) {
	for name, host := range map[string]string{"host without id": "", "host id uninitialized": "uninitialized"} {
		stage := originHost(t, "")
		if host != "" {
			writeOrigin(t, hostMachineID, host+"\n")
		}
		fillStage(t, stage, "/etc/fstab", "/etc/hosts")
		writeOrigin(t, stage+machineIDPath, idHere+"\n")
		if _, err := runBackupOriginStep(Command{Argv: []string{stepBackupOrigin, "/etc"}, Builtin: true}); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(stage + "/etc/fstab"); err == nil {
			t.Errorf("%s: fstab kept", name)
		}
	}
	// A machine-id that is a link in the snapshot is not trusted either.
	stage := originHost(t, idHere)
	fillStage(t, stage, "/etc/fstab", "/other")
	if err := os.Symlink("../other", stage+machineIDPath); err != nil {
		t.Fatal(err)
	}
	if _, err := runBackupOriginStep(Command{Argv: []string{stepBackupOrigin, "/etc"}, Builtin: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(stage + "/etc/fstab"); err == nil {
		t.Error("a linked machine-id counted as the origin")
	}
}

func TestOriginStepRefusesALockedPartNamedByItselfWithTheWayOut(t *testing.T) {
	for _, p := range []string{"/etc/fstab", "/etc/netplan", "/etc/netplan/50.yaml", "/etc/apt/apt.conf.d/x", "/etc/apt/sources.list.d/ubuntu.sources"} {
		stage := originHost(t, idHere)
		fillStage(t, stage, p)
		writeOrigin(t, stage+machineIDPath, idOther+"\n")
		_, err := runBackupOriginStep(Command{Argv: []string{stepBackupOrigin, "/etc/hosts", p}, Builtin: true})
		if err == nil || !strings.Contains(err.Error(), p+" is not restored") || !strings.Contains(err.Error(), "another folder") || !strings.Contains(err.Error(), foreignReason(p)) {
			t.Errorf("%s: %v", p, err)
		}
	}
}

func TestOriginStepRefusesAFolderThatLeadsThroughALinkIntoALockedPart(t *testing.T) {
	stage := originHost(t, idHere)
	if err := os.MkdirAll(hostRoot+"/etc/netplan", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("netplan", hostRoot+"/etc/plans"); err != nil {
		t.Fatal(err)
	}
	fillStage(t, stage, "/etc/plans/50.yaml")
	writeOrigin(t, stage+machineIDPath, idOther+"\n")
	_, err := runBackupOriginStep(Command{Argv: []string{stepBackupOrigin, "/etc"}, Builtin: true})
	if err == nil || !strings.Contains(err.Error(), "/etc/plans") || !strings.Contains(err.Error(), "/etc/netplan") {
		t.Errorf("%v", err)
	}
	// On the same server the link is the person's own.
	writeOrigin(t, stage+machineIDPath, idHere+"\n")
	if _, err := runBackupOriginStep(Command{Argv: []string{stepBackupOrigin, "/etc"}, Builtin: true}); err != nil {
		t.Error(err)
	}
}

func TestOriginStepRefusesBadArguments(t *testing.T) {
	originHost(t, idHere)
	for name, argv := range map[string][]string{"no path": {stepBackupOrigin}, "relative": {stepBackupOrigin, "etc"}, "dotdot": {stepBackupOrigin, "/etc/../x"}} {
		if _, err := runBackupOriginStep(Command{Argv: argv, Builtin: true}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestUnpackTakesTheMachineIDOnlyWhenTheArchiveHoldsIt(t *testing.T) {
	stage, _ := useUnpackStage(t)
	with := archiveFile(t, testTar(t, [2]string{"etc/hosts", "h"}, [2]string{"etc/machine-id", idHere + "\n"}))
	if err := runBackupUnpackStep(unpackCommand(with, []string{"/etc/hosts"})); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stage + machineIDPath); err != nil {
		t.Error("the machine-id of the archive was not unpacked")
	}
	if err := os.RemoveAll(stage + "/etc"); err != nil {
		t.Fatal(err)
	}
	without := archiveFile(t, testTar(t, [2]string{"etc/hosts", "h"}))
	if err := runBackupUnpackStep(unpackCommand(without, []string{"/etc/hosts"})); err != nil {
		t.Error(err)
	}
	if err := runBackupUnpackStep(unpackCommand(without, []string{"/etc/none"})); err == nil {
		t.Error("a path the archive lacks was accepted")
	}
}

func TestOriginStepTakesAFileOverADanglingLinkOfThisHost(t *testing.T) {
	stage := originHost(t, idHere)
	if err := os.MkdirAll(hostRoot+"/etc/systemd/system/multi-user.target.wants", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/nowhere/gone.service", hostRoot+"/etc/systemd/system/multi-user.target.wants/gone.service"); err != nil {
		t.Fatal(err)
	}
	fillStage(t, stage, "/etc/systemd/system/multi-user.target.wants/gone.service")
	writeOrigin(t, stage+machineIDPath, idOther+"\n")
	if _, err := runBackupOriginStep(Command{Argv: []string{stepBackupOrigin, "/etc"}, Builtin: true}); err != nil {
		t.Error(err)
	}
}

func TestBorgFetchesTheMachineIDInACommandOfItsOwn(t *testing.T) {
	restoreTargets(t)
	plan, err := planBackupRestoreFiles([]string{"vault", "qhost-2030-01-02T03:04:05", "/", "/etc"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	lines := displays(plan.Commands)
	var main, own = -1, -1
	for i, l := range lines {
		switch {
		case strings.Contains(l, "extract ::qhost-2030-01-02T03:04:05 pp:etc") && !strings.Contains(l, "machine-id"):
			main = i
		case strings.Contains(l, "pp:etc/machine-id"):
			own = i
		}
	}
	if main < 0 || own != main+1 {
		t.Errorf("the extract of the paths is at %d, that of the machine-id at %d:\n%s", main, own, strings.Join(lines, "\n"))
	}
}

func TestBorgTakesOnlyTheWarningOfAMissingMachineID(t *testing.T) {
	target, err := backuptarget.ParseArgs("local", []string{"path=/mnt/backups/b", "tool=borg"})
	if err != nil {
		t.Fatal(err)
	}
	items := []restoreItem{{Path: "/etc", Dest: "/etc"}}
	_, cmds := originExtract("vault", target, "qhost-x", []string{"/etc"}, items)
	if len(cmds) != 1 || cmds[0].Argv[0] != "sh" {
		t.Fatalf("commands: %v", cmds)
	}
	for _, c := range []struct {
		name, fake string
		ok         bool
	}{
		{"extracted", "exit 0", true},
		{"pattern never matched", "echo \"Include pattern 'pp:etc/machine-id' never matched.\" >&2; exit 1", true},
		{"other warning", "echo 'file changed while reading' >&2; exit 1", false},
		{"unreachable repository", "echo 'Failed to create/acquire the lock' >&2; exit 2", false},
		{"never matched with an error code", "echo 'never matched' >&2; exit 2", false},
	} {
		argv := append(append([]string{}, cmds[0].Argv[:4]...), "sh", "-c", c.fake)
		err := exec.Command(argv[0], argv[1:]...).Run()
		if (err == nil) != c.ok {
			t.Errorf("%s: err %v, want ok %v", c.name, err, c.ok)
		}
	}
}
