package backuprun

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
)

// The units of the regular backup. qhost writes them when the backup is switched on and removes them when it is
// switched off; the system starts them, never qhost.
const (
	ServiceUnit = "qhost-backup.service"
	TimerUnit   = "qhost-backup.timer"
	ServicePath = "/etc/systemd/system/" + ServiceUnit
	TimerPath   = "/etc/systemd/system/" + TimerUnit
	// CacheDir is the cache folder of the service (CacheDirectory=): the cache of the tool and the files of a run.
	CacheDir = "/var/cache/qhost-backup"
	// StateDir is the state folder of the service (StateDirectory=), 0755, with the result of the last run.
	StateDir = "/var/lib/qhost-backup"
	// ResultPath is the result of the last run: root:qhost, 0640, readable by the host service.
	ResultPath = StateDir + "/result"
	// SnapshotsPath is the list of the snapshots of the regular backup as the last run saw it, with the rights of the
	// result: the tool needs the keys of the target, which only the unit has.
	SnapshotsPath = StateDir + "/snapshots"

	// snapshotTag marks the snapshots of the regular backup; forget touches no other snapshot.
	snapshotTag = backuptarget.Tag
)

// DumpsCommand lets the deploy services dump the databases of their stacks before the backup saves their state. It
// runs outside the sandbox (+), as only DescribeCommand does besides it, since it talks to the deploy services, which
// talk to the container engines. Its failure (-), qhost missing included, never stops the backup: the files of the
// databases are then saved as they are.
var DumpsCommand = []string{"/usr/local/bin/qhost", "backup", "dumps"}

// DescribeCommand writes the description of the host into the staging folder. It runs outside the sandbox (+), which
// would keep it from the firewall, the package manager and systemd, and setpriv takes every capability but two from it:
// dac_read_search reads every file and net_admin is what nft and iptables need to list rules. setpriv does not set
// no-new-privs, because SELinux then denies the package manager its own domain. Like DumpsCommand it never stops the
// backup (-).
var DescribeCommand = []string{"/usr/bin/setpriv", "--bounding-set=-all,+dac_read_search,+net_admin", "--inh-caps=-all",
	"/usr/local/bin/qhost", "backup", "describe"}

// Describes reports whether the content of the service unit describes the host (DescribeCommand); a unit an earlier
// release wrote does not, and its scope lacks the paths that came with the description.
func Describes(unit string) bool { return strings.Contains(unit, strings.Join(DescribeCommand, " ")) }

// What the steps before DescribeCommand leave for it, and where it writes.
const (
	// RunDir holds the files of the current run and exists only during one.
	RunDir = CacheDir + "/run"
	// StagingDir is saved with every backup.
	StagingDir = CacheDir + "/host"
	// DescriptionPath is the description of the host in StagingDir.
	DescriptionPath = StagingDir + "/host.json"
	// MetricsCopy is the copy of the history database of the host service, RuntimeCopies the folder with the copy of the
	// runtime database of each deploy instance, named after its state folder; both may have a write-ahead log beside them.
	MetricsCopy   = StagingDir + "/" + metricsCopy
	RuntimeCopies = StagingDir + "/" + runtimeCopies

	metricsCopy   = "metrics.db"
	runtimeCopies = "runtime"
)

// HeavyTurn is the turn of the backup in the line of heavy tasks; the run starts once the unit has it.
var HeavyTurn = ownunits.Instance(ownunits.HeavyTurn, "backup")

// Timer is the timer unit that starts the backup at calendar, the OnCalendar value of the backup place of the
// schedule. A run missed while the host was off follows at the next start.
func Timer(calendar string) string {
	return "# Written by qhost. It starts the regular backup at the backup place of the schedule ('qhost schedule show').\n" +
		"[Unit]\nDescription=qhost regular backup of the host\n\n" +
		"[Timer]\nOnCalendar=" + calendar + "\nRandomizedDelaySec=0\nPersistent=true\n\n" +
		"[Install]\nWantedBy=timers.target\n"
}

// Service is the service unit of the regular backup with the settings s to their target t; packages is the
// command that lists the installed packages (PackageList). It first lets the deploy services dump the databases of
// the stacks (DumpsCommand) and describes the host (DescribeCommand), then runs the tool of the target as root in a
// sandbox that reads everything, writes only its cache and state folders (and the folder of a local target) and reaches
// only the target as far as systemd can express it. The credentials of the target reach the tool only through LoadCredentialEncrypted=.
func Service(s Settings, t backuptarget.Target, packages []string) (string, error) {
	return hostLayout.service(s, t, packages)
}

func (l layout) service(s Settings, t backuptarget.Target, packages []string) (string, error) {
	if err := s.Validate(); err != nil {
		return "", err
	}
	if s.Target == "" {
		return "", errors.New("no target is chosen for the regular backup")
	}
	if err := t.Validate(); err != nil {
		return "", err
	}
	if len(packages) == 0 {
		return "", errors.New("this host has no package manager whose package list the backup can save")
	}
	w := &unitWriter{}
	w.line("# Written by qhost. The regular backup of the host: " + string(t.Program()) + " saves the scope to the target " + s.Target + ",")
	w.line("# then forgets the snapshots beyond the retention. qhost writes this file and reads the result; it runs only the",
		"# dumps of the databases of the stacks and the description of the host first, and the backup runs on when they fail.")
	w.line("[Unit]", "Description=qhost regular backup of the host to the target "+s.Target)
	w.line("Wants="+HeavyTurn, "After="+HeavyTurn)
	limits := network(t)
	if limits.remote {
		w.line("Wants=network-online.target", "After=network-online.target")
	}
	w.line("", "[Service]", "Type=oneshot")
	repo := backuptarget.Repo{Name: s.Target, Target: t, Dir: backuptarget.CredentialFolder(ServiceUnit), Cache: l.cache}
	credentials(w, repo)
	w.line("CacheDirectory=qhost-backup", "CacheDirectoryMode=0700", "StateDirectory=qhost-backup", "StateDirectoryMode=0755",
		"UMask=0077", "Nice=10", "IOSchedulingClass=idle")
	l.steps(w, s, repo, packages)
	w.line(sandbox...)
	// ProtectSystem=strict makes a folder on the host read-only, so the repository of a local target is the one
	// more path the run may write. The dash lets a missing folder fail in the tool, which the result then reports,
	// instead of at the start of the unit, which would leave no result.
	if t.Kind == backuptarget.KindLocal {
		w.line("ReadWritePaths=-" + t.Path)
	}
	w.line(limits.lines...)
	return w.text()
}

// credentials writes the credentials and the environment of the tool of the repository.
func credentials(w *unitWriter, repo backuptarget.Repo) {
	for _, c := range backuptarget.LoadCredentials(repo.Name, repo.Target) {
		w.line("LoadCredentialEncrypted=" + c)
	}
	for _, e := range repo.Env() {
		w.exec("Environment=", e)
	}
}

// steps writes the commands of a run: the start, the dumps of the databases, the package list, the copy of the history
// database, the description of the host, the list of the paths that exist, the backup, the retention and the list of the
// snapshots, and at the end, whatever happened, the result.
// borg frees the space of the retention in a second command of the step forget. The steps from the backup to the list
// of the snapshots share one ExecStart=.
func (l layout) steps(w *unitWriter, s Settings, repo backuptarget.Repo, packages []string) {
	sh := []string{"/bin/sh", "-c"}
	capture := func(step, out string) []string { return append(sh, l.captureScript(), step, out) }
	borg := repo.Target.Program() == backuptarget.ToolBorg
	w.exec("ExecStartPre=", append(sh, l.initScript())...)
	w.exec("ExecStartPre=-+", DumpsCommand...)
	w.exec("ExecStartPre=", append(capture(stepPackages, l.staging()+"/packages.txt"), packages...)...)
	w.exec("ExecStartPre=", append(capture(stepMetrics, "/dev/null"), append(sh, l.metricsScript())...)...)
	w.exec("ExecStartPre=-+", DescribeCommand...)
	include := append(append(sh, includeScript(borg), stepInclude), s.IncludeAll()...)
	w.exec("ExecStartPre=", append(append(capture(stepInclude, l.run()+"/include"), include...), l.staging())...)
	// Everything that reads the credentials of the target is one command, see chain.
	commands := [][]string{
		append(capture(stepBackup, l.run()+"/backup.out"), repo.Backup(l.run()+"/include", s.ExcludeAll())...),
		append(capture(stepForget, l.run()+"/forget.out"), repo.Forget(s.Keep.Daily, s.Keep.Weekly, s.Keep.Monthly)...),
	}
	if compact := repo.Compact(); compact != nil {
		commands = append(commands, append(capture(stepForget, l.run()+"/compact.out"), compact...))
	}
	fields := snapshotFields
	if borg {
		fields = borgSnapshotFields
	}
	// The list of the snapshots is the last command and always ends well.
	commands = append(commands, append(append(sh, l.snapshotsScript(), stepSnapshots, fields), repo.Snapshots()...))
	w.exec("ExecStart=", chain(commands...)...)
	w.exec("ExecStopPost=", append(sh, l.resultScript(borg), "result", s.Target)...)
}

// sandbox lets the run read every file (CAP_DAC_READ_SEARCH) and write nothing but its cache and state folders:
// ProtectSystem=strict makes everything else read-only, ProtectHome=read-only keeps the homes readable. CAP_CHOWN
// gives the result to the group qhost. There is no PrivateNetwork: it would cut the run off from the target and
// from the turn of heavy tasks, an abstract socket of the network namespace of the host.
var sandbox = []string{
	"NoNewPrivileges=yes",
	"CapabilityBoundingSet=CAP_DAC_READ_SEARCH CAP_CHOWN",
	"ProtectSystem=strict", "ProtectHome=read-only", "PrivateTmp=yes", "PrivateDevices=yes",
	"ProtectKernelTunables=yes", "ProtectKernelModules=yes", "ProtectKernelLogs=yes", "ProtectControlGroups=yes",
	"ProtectClock=yes", "ProtectHostname=yes", "RestrictNamespaces=yes", "RestrictRealtime=yes", "RestrictSUIDSGID=yes",
	"LockPersonality=yes", "SystemCallArchitectures=native", "SystemCallFilter=@system-service",
}

type netLimits struct {
	remote bool
	lines  []string
}

// network limits what the run reaches. systemd filters by IP address only: a folder on the host needs no network
// at all, a target given by its IPv4 address is the only address allowed. A target given by its host name keeps
// the IP families, since its addresses change and are known only at the run; only link-local addresses, such as
// the metadata service of a cloud, and multicast stay closed.
func network(t backuptarget.Target) netLimits {
	host := targetHost(t)
	switch {
	case host == "":
		return netLimits{lines: []string{"RestrictAddressFamilies=AF_UNIX", "IPAddressDeny=any"}}
	case net.ParseIP(host) != nil:
		return netLimits{remote: true, lines: []string{"RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6",
			"IPAddressAllow=" + host, "IPAddressDeny=any"}}
	}
	return netLimits{remote: true, lines: []string{"RestrictAddressFamilies=AF_UNIX AF_NETLINK AF_INET AF_INET6",
		"IPAddressDeny=link-local multicast"}}
}

func targetHost(t backuptarget.Target) string {
	raw := t.URL
	switch t.Kind {
	case backuptarget.KindLocal:
		return ""
	case backuptarget.KindSFTP:
		return t.Host
	case backuptarget.KindS3:
		raw = t.Endpoint
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "" // Validate refuses such a target before
	}
	return u.Hostname()
}

// unitWriter collects the lines of a unit file and the first word that cannot be written into one.
type unitWriter struct {
	b   strings.Builder
	err error
}

func (w *unitWriter) line(lines ...string) {
	for _, l := range lines {
		w.b.WriteString(l + "\n")
	}
}

// exec writes key followed by the words, each as one word of a command line of systemd.
func (w *unitWriter) exec(key string, words ...string) {
	quoted := make([]string, len(words))
	for i, word := range words {
		q, err := unitWord(word)
		if err != nil && w.err == nil {
			w.err = err
		}
		quoted[i] = q
	}
	w.line(key + strings.Join(quoted, " "))
}

func (w *unitWriter) text() (string, error) { return w.b.String(), w.err }

var plainUnitWord = regexp.MustCompile(`^[A-Za-z0-9_@+=:,./-]+$`)

// unitWord writes s as one word of a command line of systemd, whatever it holds: $ and % are doubled, so systemd
// expands no variable and no specifier, and a word with other characters is put in single quotes. A word with a
// single quote, a backslash or a control character is refused: systemd would read its escapes.
func unitWord(s string) (string, error) {
	if s == "" || strings.ContainsAny(s, `'\`) || strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r == 0x7f }) {
		return "", fmt.Errorf("%q cannot be written into a unit file", s)
	}
	s = strings.NewReplacer("$", "$$", "%", "%%").Replace(s)
	if plainUnitWord.MatchString(s) {
		return s, nil
	}
	return "'" + s + "'", nil
}
