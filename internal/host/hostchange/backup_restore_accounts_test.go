package hostchange

import (
	"context"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
)

const oldShadowDays = ":19000:0:99999:7:::"

func TestRestoreAccountsKeepsNumbersOrFindsFreeOnes(t *testing.T) {
	w := newAccountWorld(t)
	anna, locked := demoHash(t), demoHash(t)
	w.old("root:x:0:0:root:/root:/bin/bash\nwww-data:x:48:48::/var/www:/usr/sbin/nologin\nredis:x:110:110::/var/lib/redis:/usr/sbin/nologin\n"+
		"postgres:x:26:26::/var/lib/pgsql:/bin/bash\nanna:x:1001:1001:Anna,,,:/home/anna:/bin/bash\nbert:x:1002:1002::/home/bert:/usr/bin/zsh\n"+
		"shared:x:1003:1003::/home/shared:/bin/sh\nclosed:x:1004:1004::/home/closed:/usr/bin/git-shell\n",
		"root:x:0:\nwww-data:x:48:\nredis:x:110:\npostgres:x:26:\nsudo:x:27:anna\ndocker:x:990:bert\nlxd:x:130:bert\nanna:x:1001:\nbert:x:1002:\nshared:x:1003:\nclosed:x:1004:\n"+
			"devs:x:1500:anna,shared\n",
		"root:"+demoHash(t)+oldShadowDays+"\nanna:"+anna+oldShadowDays+"\nbert::19000:0:99999:7:::\nshared:"+demoHash(t)+oldShadowDays+"\nclosed:!"+locked+":19000:0:99999:7::1:\n",
		"")
	entries := []string{"group:devs", "user:anna", "user:bert", "user:shared", "user:closed", "user:redis", RestoreNumbers}
	got := w.step(entries...)
	w.want(got, RestoreNumbers, RestoreApplied, "")
	w.want(got, "group:devs", RestoreApplied, "instead of 1500, which shared has here")
	w.want(got, "user:anna", RestoreApplied, "ADMINISTRATOR RIGHTS here through the group sudo")
	w.want(got, "user:anna", RestoreApplied, "instead of 1001, which setup has here")
	w.want(got, "user:bert", RestoreApplied, "its password was empty")
	w.want(got, "user:bert", RestoreApplied, "/usr/bin/zsh is no login shell here, it gets /bin/bash")
	w.want(got, "user:bert", RestoreApplied, "it does not join lxd, which is not here")
	w.want(got, "user:bert", RestoreApplied, "through the group docker")
	w.want(got, "user:shared", RestorePresent, "number 1500 here instead of 1003")
	w.want(got, "user:closed", RestoreApplied, "it cannot log in until you give it one")
	w.want(got, "user:redis", RestoreSkipped, "the package that uses it creates it")

	for _, line := range []string{"anna:x:1000:1000:Anna,,,:/home/anna:/bin/bash\n", "bert:x:1002:1002::/home/bert:/bin/bash\n", "closed:x:1004:1004::/home/closed:/usr/sbin/nologin\n"} {
		if !strings.Contains(w.read("/etc/passwd"), line) {
			t.Errorf("passwd lacks %q:\n%s", line, w.read("/etc/passwd"))
		}
	}
	for _, line := range []string{"sudo:x:27:setup,anna\n", "docker:x:999:bert\n", "devs:x:1005:anna\n"} {
		if !strings.Contains(w.read("/etc/group"), line) {
			t.Errorf("group lacks %q:\n%s", line, w.read("/etc/group"))
		}
	}
	shadow := w.read("/etc/shadow")
	for _, line := range []string{"anna:" + anna + oldShadowDays, "bert:!:19000:0:99999:7:::", "closed:!" + locked + ":19000:0:99999:7::1:"} {
		if !strings.Contains(shadow, line+"\n") {
			t.Errorf("shadow lacks the line of %.5s", line)
		}
	}

	if _, err := os.Lstat(path.Join(w.root, "/home/anna")); err != nil {
		t.Error(err)
	}

	ran := len(w.ran)
	before := w.read("/etc/passwd") + w.read("/etc/group") + w.read("/etc/shadow")
	again := w.step(entries...)
	for _, id := range []string{"group:devs", "user:anna", "user:bert", "user:closed", RestoreNumbers} {
		w.want(again, id, RestorePresent, "")
	}
	if len(w.ran) != ran || before != w.read("/etc/passwd")+w.read("/etc/group")+w.read("/etc/shadow") {
		t.Errorf("a second run changed something: %q", w.ran[ran:])
	}
	w.checkNumbers()
}

func (w *accountWorld) checkNumbers() {
	w.t.Helper()
	n, err := RestoredNumbers("disk", "0123abcd")
	if err != nil {
		w.t.Fatal(err)
	}
	for old, want := range map[int]int{0: 0, 48: 33, 26: 105, 1001: 1000, 1002: 1002, 1003: 1500, 1004: 1004, 110: -1, 7777: 7777} {
		if id, ok := n.UID(old); id != want || ok != (want >= 0) {
			w.t.Errorf("the account %d is %d %v here, want %d", old, id, ok, want)
		}
	}
	for old, want := range map[int]int{990: 999, 26: 112, 1500: 1005, 130: -1} {
		if id, _ := n.GID(old); id != want {
			w.t.Errorf("the group %d is %d here, want %d", old, id, want)
		}
	}
	files, err := os.ReadDir(path.Join(w.root, restoreNumbersDir))
	if err != nil || len(files) != 1 {
		w.t.Fatalf("%v %v", files, err)
	}
	if fi, _ := files[0].Info(); fi.Mode().Perm() != 0o600 {
		w.t.Errorf("the numbers have the mode %v", fi.Mode())
	}
	if _, err := RestoredNumbers("disk", "0123abce"); err == nil {
		w.t.Error("another snapshot got the numbers")
	}
	// An account that is deleted later must not leave its number to the files of the old one.
	w.edit("/etc/passwd", "anna", nil)
	if n, err := RestoredNumbers("disk", "0123abcd"); err != nil {
		w.t.Error(err)
	} else if id, ok := n.UID(1001); ok {
		w.t.Errorf("a deleted account still has the number %d", id)
	}
}

func TestRestoreAccountsFailureLeavesNothingBehind(t *testing.T) {
	for _, c := range []struct {
		fail  string
		after bool
	}{{"useradd", false}, {"useradd", true}, {"chpasswd", false}, {"usermod -L", false}, {"chage", false}, {"groupadd", true}} {
		w := newAccountWorld(t)
		hash := demoHash(t)
		w.old("anna:x:1002:1002::/home/anna:/bin/bash\nbert:x:1003:1003::/home/bert:/bin/bash\n", "sudo:x:27:anna\nanna:x:1002:\nbert:x:1003:\n",
			"anna:!"+hash+oldShadowDays+"\nbert:*"+oldShadowDays+"\n", "")
		w.fail, w.after = c.fail, c.after
		before := w.read("/etc/passwd") + w.read("/etc/group") + w.read("/etc/shadow")
		got := w.step("user:anna")
		w.want(got, "user:anna", RestoreSkipped, "not created: ")
		if strings.Contains(got["user:anna"].Reason, hash) {
			t.Errorf("%s: the hash is in the reason", c.fail)
		}
		if before != w.read("/etc/passwd")+w.read("/etc/group")+w.read("/etc/shadow") {
			t.Errorf("%s: something stayed:\n%s", c.fail, w.read("/etc/passwd")+w.read("/etc/group"))
		}
		if _, err := os.Lstat(path.Join(w.root, "/home/anna")); err == nil {
			t.Errorf("%s: the home stayed", c.fail)
		}
	}
	w := newAccountWorld(t)
	w.old("anna:x:1002:1002::/home/anna:/bin/bash\nbert:x:1003:1003::/home/bert:/bin/bash\n", "anna:x:1002:\nbert:x:1003:\n", "", "")
	w.fail = "useradd -u 1002"
	got := w.step("user:anna", "user:bert")
	w.want(got, "user:anna", RestoreSkipped, "not created")
	w.want(got, "user:bert", RestoreApplied, "")
}

func TestRestoreAccountsKeepsAGroupThatWasHere(t *testing.T) {
	w := newAccountWorld(t)
	w.old("anna:x:1002:1002::/home/anna:/bin/bash\n", "anna:x:1002:\n", "", "")
	w.write(t, "/etc/group", w.read("/etc/group")+"anna:x:1700:\n")
	w.fail = "chage"
	w.want(w.step("user:anna"), "user:anna", RestoreSkipped, "not created")
	if !strings.Contains(w.read("/etc/group"), "anna:x:1700:\n") {
		t.Error("the group that was here is gone")
	}
}

func TestRestoreAccountsSubordinateNumbers(t *testing.T) {
	w := newAccountWorld(t)
	w.autoRange = "165536:65536"
	w.old("anna:x:1002:1002::/home/anna:/bin/bash\nbert:x:1003:1003::/home/bert:/bin/bash\nsetup:x:1004:1004::/home/setup:/bin/bash\n",
		"anna:x:1002:\nbert:x:1003:\nsetup:x:1004:\n", "", "anna:231072:65536\n1003:100000:65536\nsetup:300000:65536\n")
	got := w.step("user:anna", "user:bert", "user:setup")
	w.want(got, "user:anna", RestoreApplied, "")
	w.want(got, "user:bert", RestoreApplied, `overlap the numbers of "setup"`)
	w.want(got, "user:setup", RestorePresent, "are 100000-165535 here instead of 300000-365535")
	for _, f := range []string{"/etc/subuid", "/etc/subgid"} {
		if w.read(f) != "setup:100000:65536\nanna:231072:65536\n" {
			t.Errorf("%s holds %q", f, w.read(f))
		}
	}
	n, err := RestoredNumbers("disk", "0123abcd")
	if err != nil {
		t.Fatal(err)
	}
	if id, ok := n.UID(231073); !ok || id != 231073 {
		t.Errorf("a number of the same range is %d %v", id, ok)
	}
	if id, ok := n.UID(100001); ok {
		t.Errorf("a number of a range that is not here became %d", id)
	}
}

func TestRestoreAccountsKeys(t *testing.T) {
	w := newAccountWorld(t)
	first, second, mine := newDemoKey(t, "first"), newDemoKey(t, "second"), newDemoKey(t, "mine")
	w.old("setup:x:1000:1000::/home/setup:/bin/bash\nshared:x:1500:1500::/home/shared:/bin/bash\nanna:x:1002:1002::/home/anna:/bin/bash\n",
		"setup:x:1000:\nshared:x:1500:\nanna:x:1002:\nsudo:x:27:anna\n", "anna:"+demoHash(t)+oldShadowDays+"\n", "")
	for _, n := range []string{"setup", "shared", "anna"} {
		w.snapshot["/home/"+n+"/.ssh/authorized_keys"] = "# old\n" + first.line + "\n" + `command="/bin/true",no-pty ` + second.line + "\nnonsense\n"
	}
	w.write(t, "/home/shared/.ssh/authorized_keys", mine.line+"\n"+first.line+"\n")
	checks, err := CheckRestoreAccounts(context.Background(), "disk", "0123abcd")
	if err != nil {
		t.Fatal(err)
	}
	status := map[string]KeyCheck{}
	for _, k := range checks.Keys {
		status[k.Name] = k
	}
	if checks.SetupAdmin != "setup" || status["setup"].Status != RestoreSkipped || len(status["shared"].Keys) != 1 || len(status["anna"].Keys) != 2 ||
		!strings.Contains(status["shared"].Keys[0], second.fp+" second (with options)") {
		t.Errorf("%q %+v", checks.SetupAdmin, status)
	}
	labels := useFakeLabels(t)
	got := w.step("user:anna", "keys:setup", "keys:shared", "keys:anna")
	w.want(got, "keys:setup", RestoreSkipped, "the administrator of the first setup stays as it is")
	w.want(got, "keys:shared", RestoreApplied, "some lines of the file are no keys")
	w.want(got, "keys:anna", RestoreApplied, "")
	// The file that was here is settled alone, a new folder as a whole.
	for _, p := range []string{"/home/shared/.ssh/authorized_keys", "/home/anna/.ssh"} {
		full := path.Join(w.root, p)
		if !slices.Contains(labels.set, "settle "+full+" label of "+path.Base(p)) {
			t.Errorf("%s was not settled: %q", p, labels.set)
		}
	}
	if have := w.read("/home/shared/.ssh/authorized_keys"); have != mine.line+"\n"+first.line+"\n"+`command="/bin/true",no-pty `+second.line+"\n" {
		t.Errorf("the keys here are %q", have)
	}
	if _, err := os.Lstat(path.Join(w.root, "/home/setup/.ssh")); err == nil {
		t.Error("the home of the administrator of the first setup was changed")
	}
	w.want(w.step("keys:shared"), "keys:shared", RestorePresent, "")

	// With a second complete administrator nobody can tell which one the first setup made.
	w.keys["anna"] = true
	w.want(w.step("keys:anna"), "keys:anna", RestoreSkipped, "all of them stay as they are")
	w.want(w.step("keys:setup"), "keys:setup", RestoreSkipped, "all of them stay as they are")
}

func TestRestoreAccountsKeysFollowNoLink(t *testing.T) {
	w := newAccountWorld(t)
	w.old("shared:x:1500:1500::/home/shared:/bin/bash\n", "shared:x:1500:\n", "", "")
	w.snapshot["/home/shared/.ssh/authorized_keys"] = newDemoKey(t, "old").line + "\n"
	elsewhere := path.Join(w.root, "elsewhere")
	if err := os.Mkdir(elsewhere, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, path.Join(w.root, "/home/shared/.ssh")); err != nil {
		t.Fatal(err)
	}
	w.want(w.step("keys:shared"), "keys:shared", RestoreSkipped, "cannot be read safely")
	if left, _ := os.ReadDir(elsewhere); len(left) != 0 {
		t.Errorf("a link was followed: %v", left)
	}
}

func TestPlanRestoreAccountsRefusesWhatIsNoEntry(t *testing.T) {
	restoreTargets(t)
	for _, bad := range []string{"user:root", "keys:root", "group:root", "user:Anna", "user:-u", "user:a:b", "group:", "anna", "package:curl"} {
		if _, err := planBackupRestoreAccounts([]string{"disk", "0123abcd", bad}, nil); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
	plan, err := planBackupRestoreAccounts([]string{"disk", "0123abcd", "user:anna"}, nil)
	if err != nil || !strings.Contains(plan.Sentence, "THE GROUPS OF ADMINISTRATORS INCLUDED") || plan.NotReversible == "" {
		t.Errorf("%v %+v", err, plan)
	}
}
