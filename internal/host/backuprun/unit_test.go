package backuprun

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

func target(t *testing.T, kind string, settings ...string) backuptarget.Target {
	t.Helper()
	tg, err := backuptarget.ParseArgs(kind, settings)
	if err != nil {
		t.Fatal(err)
	}
	return tg
}

func service(t *testing.T, s Settings, tg backuptarget.Target) string {
	t.Helper()
	out, err := Service(s, tg, PackageList("apt"))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func lines(unit string) map[string]bool {
	out := map[string]bool{}
	for _, l := range strings.Split(unit, "\n") {
		out[l] = true
	}
	return out
}

func TestServiceReadsEverythingWritesOnlyCacheAndResultAndWaitsForItsTurn(t *testing.T) {
	s := NewSettings()
	s.Target = "disk"
	unit := service(t, s, target(t, "local", "path=/srv/backup"))
	got := lines(unit)
	for _, want := range append([]string{
		"Wants=" + HeavyTurn, "After=" + HeavyTurn, "Type=oneshot",
		"CacheDirectory=qhost-backup", "StateDirectory=qhost-backup", "StateDirectoryMode=0755",
		"LoadCredentialEncrypted=qhost-backup-disk.key:/etc/credstore.encrypted/qhost-backup-disk.key",
		"RestrictAddressFamilies=AF_UNIX", "IPAddressDeny=any",
	}, sandbox...) {
		if !got[want] {
			t.Errorf("the unit lacks %q:\n%s", want, unit)
		}
	}
	if !got["ReadWritePaths=-/srv/backup"] {
		t.Errorf("a local target is not writable for the unit:\n%s", unit)
	}
	for _, never := range []string{"PrivateNetwork", "qhost-backup-disk.access", "network-online"} {
		if strings.Contains(unit, never) {
			t.Errorf("the unit holds %q:\n%s", never, unit)
		}
	}
	if !strings.Contains(unit, "CapabilityBoundingSet=CAP_DAC_READ_SEARCH CAP_CHOWN\n") || !strings.Contains(unit, "ProtectSystem=strict\n") ||
		!strings.Contains(unit, "ProtectHome=read-only\n") {
		t.Errorf("the unit does not read everything and write only its own folders:\n%s", unit)
	}
}

func TestServiceRunsTheStepsWithTheScopeTheExclusionsAndTheRetention(t *testing.T) {
	s := NewSettings()
	s.Target, s.Include, s.Exclude, s.Keep = "disk", []string{"/data/*"}, []string{"/srv/scratch"}, Keep{Daily: 3, Weekly: 2, Monthly: 1}
	unit := service(t, s, target(t, "local", "path=/srv/backup"))
	execs := 0
	for _, l := range strings.Split(unit, "\n") {
		if strings.HasPrefix(l, "ExecStart") || strings.HasPrefix(l, "ExecStopPost=") {
			execs++
			if !strings.HasPrefix(strings.TrimPrefix(l[strings.Index(l, "=")+1:], "-"), "/bin/sh -c '") && l != dumpsStep {
				t.Errorf("a step does not start with the shell: %q", l)
			}
		}
	}
	if execs != 9 {
		t.Errorf("%d steps, want init, dumps, packages, metrics, include, backup, forget, snapshots and the result:\n%s", execs, unit)
	}
	for _, want := range []string{
		" packages /var/cache/qhost-backup/host/packages.txt dpkg --get-selections\n",
		" include /etc /home /root /srv /opt /var/lib/docker/volumes /var/lib/qhost '/var/lib/qhost-deploy*' /var/lib/qhost-host/journal '/data/*' /var/cache/qhost-backup/host\n",
		" backup --json --tag qhost --exclude-caches --files-from-verbatim /var/cache/qhost-backup/run/include ",
		" --exclude=/var/lib/qhost-host/vault/machine-key '--exclude=/var/lib/qhost-deploy*/backups' --exclude=/var/lib/qhost/metrics.db ",
		" '--exclude=/var/lib/qhost-deploy*/runtime.db' '--exclude=/var/lib/qhost-deploy*/runtime.db-wal' '--exclude=/var/lib/qhost-deploy*/runtime.db-shm' ",
		" '--exclude=/home/*/.cache' --exclude=/root/.cache --exclude=/srv/scratch\n",
		" restic --cache-dir /var/cache/qhost-backup/restic --password-file /run/credentials/qhost-backup.service/qhost-backup-disk.key --repo /srv/backup ",
		" forget --prune --tag qhost --group-by host --keep-daily 3 --keep-weekly 2 --keep-monthly 1\n",
		" result disk\n",
		"ExecStart=-/bin/sh -c ",
		" snapshots '" + snapshotFields + "' restic --cache-dir ",
		" snapshots --json --tag qhost\n",
	} {
		if !strings.Contains(unit, want) {
			t.Errorf("the unit lacks %q:\n%s", want, unit)
		}
	}
}

// dumpsStep is the one step that runs qhost, with full rights and without failing the backup.
const dumpsStep = "ExecStartPre=-+/usr/local/bin/qhost backup dumps"

func TestServiceRunsQhostOnlyForTheDumpsBeforeTheBackupAndNeverFailsOnThem(t *testing.T) {
	s := NewSettings()
	s.Target = "disk"
	unit := service(t, s, target(t, "local", "path=/srv/backup"))
	if strings.Count(unit, "/usr/local/bin/qhost") != 1 || !lines(unit)[dumpsStep] {
		t.Fatalf("qhost runs other than in %q:\n%s", dumpsStep, unit)
	}
	init, dumps, packages := strings.Index(unit, "ExecStartPre=/bin/sh -c 'rm -rf "), strings.Index(unit, dumpsStep),
		strings.Index(unit, "ExecStartPre=/bin/sh -c "+"'"+"out=$$1")
	if init < 0 || dumps < init || packages < dumps {
		t.Fatalf("the dumps do not run after the start and before the package list:\n%s", unit)
	}
}

func TestServiceReachesOnlyTheTargetAsFarAsSystemdCanTell(t *testing.T) {
	s := NewSettings()
	s.Target = "far"
	for name, tc := range map[string]struct {
		target    backuptarget.Target
		want, not []string
	}{
		"sftp by address": {target(t, "sftp", "host=192.0.2.10", "user=u100", "auth=key", "path=/srv/b"),
			[]string{"IPAddressAllow=192.0.2.10", "IPAddressDeny=any", "RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6", "Wants=network-online.target"}, []string{"ReadWritePaths"}},
		"s3 by name": {target(t, "s3", "endpoint=https://s3.example.org", "bucket=demo-bucket"),
			[]string{"IPAddressDeny=link-local multicast", "RestrictAddressFamilies=AF_UNIX AF_NETLINK AF_INET AF_INET6",
				"Environment=AWS_SHARED_CREDENTIALS_FILE=/run/credentials/qhost-backup.service/qhost-backup-far.access",
				"LoadCredentialEncrypted=qhost-backup-far.access:/etc/credstore.encrypted/qhost-backup-far.access"}, []string{"IPAddressAllow", "ReadWritePaths"}},
		"rest by address with port": {target(t, "rest", "url=http://198.51.100.7:8000/repo"),
			[]string{"IPAddressAllow=198.51.100.7", "IPAddressDeny=any"}, []string{"ReadWritePaths"}},
	} {
		got := lines(service(t, s, tc.target))
		for _, w := range tc.want {
			if !got[w] {
				t.Errorf("%s: the unit lacks %q", name, w)
			}
		}
		for l := range got {
			for _, n := range tc.not {
				if strings.HasPrefix(l, n) {
					t.Errorf("%s: the unit holds %q", name, l)
				}
			}
		}
	}
}

func TestServiceRefusesWhatCannotBeWrittenIntoAUnit(t *testing.T) {
	tg := target(t, "local", "path=/srv/backup")
	s := NewSettings()
	if _, err := Service(s, tg, PackageList("apt")); err == nil {
		t.Error("a unit without a target was written")
	}
	s.Target = "disk"
	if _, err := Service(s, tg, nil); err == nil {
		t.Error("a unit without a package list was written")
	}
	s.Include = []string{"/srv/with space"}
	if _, err := Service(s, tg, PackageList("dnf")); err == nil {
		t.Error("a path with a space reached the unit")
	}
}

func TestUnitWordKeepsVariablesAndSpecifiersAwayFromSystemd(t *testing.T) {
	for in, want := range map[string]string{
		"/etc":            "/etc",
		"a b":             "'a b'",
		"$HOME":           "'$$HOME'",
		"date +%s":        "'date +%%s'",
		`echo "x"`:        `'echo "x"'`,
		"--exclude=/a/*/": "'--exclude=/a/*/'",
	} {
		if got, err := unitWord(in); err != nil || got != want {
			t.Errorf("unitWord(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "it's", `a\nb`, "a\nb", "a\x7f"} {
		if _, err := unitWord(bad); err == nil {
			t.Errorf("unitWord(%q) was accepted", bad)
		}
	}
}

func TestTimerStartsAtThePlaceAndCatchesUpAMissedRun(t *testing.T) {
	got := lines(Timer("Mon,Fri *-*-* 01:30:00 UTC"))
	for _, want := range []string{"OnCalendar=Mon,Fri *-*-* 01:30:00 UTC", "Persistent=true", "WantedBy=timers.target"} {
		if !got[want] {
			t.Errorf("the timer lacks %q", want)
		}
	}
}

// resticUnitHashes are the SHA-256 of the units for restic as the release before the choice of the tool wrote them,
// for the settings of TestTheUnitsForResticStayByteForByteAsBefore: a target with restic keeps its units unchanged.
// A change of the step that copies the databases changes all four service hashes, not the check hashes. The check hashes
// are of a check that keeps to the snapshots of its own host.
var resticUnitHashes = map[string][2]string{
	"local": {"813eb9a5a65e28b87c181142165c1bda14e3c5ae838225b3c1579e6fb0028a52", "eeaad86ff0df4a921fce0562edc516dba1c059998deba8a1938e7b681f99488d"},
	"sftp":  {"307336fe09e45fd6420e2cfa578e808d81c5e6a991e8618d5f2613976563f5d5", "3af6ce48aeed7a13e986f9ee7e74900e6f64fdfdf0df38f62aaf768a56a0ed5f"},
	"s3":    {"2842520b55652328a5f78ca320ffc42d69c05d1aff2c63e4204c6732d9f3415a", "d552612870c27940dbdfe9ccd480cff71f81bf2cbded6ea39caed6ade419d425"},
	"rest":  {"ea2b7a9d0b034fbf83eeea4076ce9de3917c6046fa9583db9c409b30f39469ec", "10936d0d4c86e20d8d80ea0143eab4d8f529a39a1d6a10d50304ee3ba8043a56"},
}

func TestTheUnitsForResticStayByteForByteAsBefore(t *testing.T) {
	s := NewSettings()
	s.Target, s.Include, s.Exclude, s.Keep = "far", []string{"/data/*"}, []string{"/srv/scratch"}, Keep{Daily: 3, Weekly: 2, Monthly: 1}
	s.CheckPercent, s.CheckFiles = 10, 7
	for name, args := range map[string][]string{
		"local": {"local", "path=/srv/backup"},
		"sftp":  {"sftp", "host=192.0.2.10", "port=23", "user=u100", "auth=password", "path=backups"},
		"s3":    {"s3", "endpoint=https://s3.example.org", "bucket=demo-bucket", "path=host1"},
		"rest":  {"rest", "url=http://198.51.100.7:8000/repo", "user=demo"},
	} {
		tg := target(t, args[0], args[1:]...)
		check, err := CheckService(s, tg)
		if err != nil {
			t.Fatal(err)
		}
		for i, unit := range []string{service(t, s, tg), check} {
			if got := fmt.Sprintf("%x", sha256.Sum256([]byte(unit))); got != resticUnitHashes[name][i] {
				t.Errorf("%s: unit %d changed for restic:\n%s", name, i, unit)
			}
		}
	}
}
