package backuprun

import (
	"strconv"
	"strings"
)

// The steps of a run, which name its files in the run folder and the step that failed in the result.
const (
	stepPackages = "packages"
	stepMetrics  = "metrics"
	stepInclude  = "include"
	stepBackup   = "backup"
	stepForget   = "forget"
	// stepSnapshots lists the snapshots for the host service. It never fails the run: its error is the
	// snapshots_error of the result.
	stepSnapshots = "snapshots"
)

// layout names what the scripts of the unit read and write. Tests run the scripts below a temporary folder.
type layout struct {
	// cache is the cache folder of the unit, state its state folder with the result.
	cache, state string
	// metrics is the live history database of the host service; group may read the result.
	metrics, group string
	// deploy is the pattern of the state folders of the deploy instances.
	deploy string
}

var hostLayout = layout{cache: CacheDir, state: StateDir, metrics: metricsDB, group: "qhost", deploy: deployState}

// run holds the files of the current run; the result step removes it.
func (l layout) run() string { return l.cache + "/run" }

// staging holds what the backup saves besides the paths of the host: the package list, the copies of the
// history database and of the runtime databases and the description of the host.
func (l layout) staging() string { return l.cache + "/host" }

func (l layout) result() string { return l.state + "/result" }

func (l layout) snapshots() string { return l.state + "/snapshots" }

// The scripts below are plain POSIX sh without single quotes and backslashes, so each fits into one quoted word of
// a unit file (unitWord). Values reach them as arguments, never as part of the text.

// initScript clears the files of the run before and notes the start.
func (l layout) initScript() string {
	return "rm -rf " + l.run() + " " + l.staging() + " && mkdir -m 0700 " + l.run() + " " + l.staging() +
		" && date +%s > " + l.run() + "/started"
}

// captureScript runs a step: $0 names it, $1 is the file of its standard output and the rest is the command. Its
// errors go to the file of the step and to the journal; a failure names the step for the result.
func (l layout) captureScript() string {
	r := l.run()
	return `out=$1; shift; "$@" > "$out" 2> ` + r + `/"$0".err; rc=$?; cat ` + r + `/"$0".err >&2; ` +
		`if [ "$rc" -ne 0 ]; then echo "$0" > ` + r + `/failed; fi; exit "$rc"`
}

// chainScript runs the commands of chain one after the other and ends with the code of the first that fails. step
// turns the words of one command, the first $1 after the count, into its own arguments.
const chainScript = `step() { n=$1; shift; c=$#; for w do [ "$n" -gt 0 ] || break; n=$((n-1)); set -- "$@" "$w"; done; shift "$c"; "$@"; }; ` +
	`while [ "$#" -gt 0 ]; do step "$@" || exit "$?"; shift "$(($1+1))"; done`

// chain is the one command that runs the commands in their order up to the first that fails. The steps that read the
// credentials of the target need it: systemd 252 of RHEL 9 takes the credentials of a unit with a mount namespace of
// its own away after the first ExecStart=.
func chain(commands ...[]string) []string {
	out := []string{"/bin/sh", "-c", chainScript, "steps"}
	for _, c := range commands {
		out = append(append(out, strconv.Itoa(len(c))), c...)
	}
	return out
}

// KeepsCredentials reports whether the content of a service unit reads the credentials of the target in one command
// only (chain); a unit an earlier release wrote does not.
func KeepsCredentials(unit string) bool { return strings.Count(unit, "\nExecStart=") == 1 }

// includeScript prints the paths of its arguments that exist, with the wildcards of each expanded, so restic reads
// them verbatim; for borg each line is the root of a pattern file (R <path>). The arguments hold no space
// (CheckPath), so the unquoted expansion only expands wildcards.
func includeScript(borg bool) string {
	line := `"$p"`
	if borg {
		line = `"R $p"`
	}
	return `for pat in "$@"; do for p in $pat; do if [ -e "$p" ] || [ -L "$p" ]; then echo ` + line + `; fi; done; done`
}

// metricsScript copies the history database of the host service and the runtime database of every deploy
// instance while they are written. A copy takes the file and its write-ahead log and is accepted once both still
// equal the live files, which shows that nothing wrote between the copies. It tries 10 times and then leaves
// that database out of the run, which is no reason to lose the backup. The state folder of a rootless instance
// belongs to its user, so a link there is never followed: neither the folder nor the file is copied through one,
// and a link is copied as a link. The copies of the instances lie in runtime/ named after the state folder.
func (l layout) metricsScript() string {
	return `copydb() { m=$1; c=$2; i=0; [ -f "$m" ] && [ ! -L "$m" ] || return 0; while :; do ` +
		`cp -P "$m" "$c" && if [ -e "$m-wal" ]; then cp -P "$m-wal" "$c-wal"; else rm -f "$c-wal"; fi && ` +
		`cmp -s "$m" "$c" && if [ -e "$m-wal" ]; then cmp -s "$m-wal" "$c-wal"; fi && return 0; ` +
		`i=$((i+1)); if [ "$i" -ge 10 ]; then rm -f "$c" "$c-wal"; ` +
		`echo "$m changed during 10 copies and is left out of this backup" >&2; return 0; fi; sleep 3; done; }; ` +
		`copydb ` + l.metrics + ` ` + l.staging() + `/` + metricsCopy + `; mkdir -p ` + l.staging() + `/` + runtimeCopies + `; ` +
		`for d in ` + l.deploy + `; do [ -d "$d" ] && [ ! -L "$d" ] && copydb "$d/` + runtimeFile + `" ` +
		l.staging() + `/` + runtimeCopies + `/"${d##*/}".db; done; exit 0`
}

// SavesRuntimeData reports whether the content of the service unit copies the runtime databases; a unit an earlier
// release wrote does not.
func SavesRuntimeData(unit string) bool { return strings.Contains(unit, runtimeFile) }

// resultScript writes the result of the run, whether it succeeded or not: $1 is the target, SERVICE_RESULT and
// EXIT_STATUS come from systemd. It writes a new file and renames it, so a reader never sees half a result, and
// removes the files of the run. The summary is the last summary line of restic or the JSON of borg on one line.
func (l layout) resultScript(borg bool) string {
	r, tmp := l.run(), l.result()+".tmp"
	summary := `grep -h message_type.:.summary ` + r + `/backup.out 2>/dev/null | tail -n 1`
	if borg {
		summary = `cat ` + r + `/backup.out 2>/dev/null | tr -d "[:cntrl:]"`
	}
	lines := []string{
		`echo "format=` + strconv.Itoa(ResultFormat) + `"`,
		`echo "target=$1"`,
		`echo "started=$(cat ` + r + `/started 2>/dev/null)"`,
		`echo "finished=$(date +%s)"`,
		`echo "service_result=$SERVICE_RESULT"`,
		`echo "exit_status=$EXIT_STATUS"`,
		`echo "failed_step=$failed"`,
		`echo "summary=$(` + summary + `)"`,
		`if [ -n "$failed" ]; then echo "error=$(tail -n 5 ` + r + `/"$failed".err | tr -c "[:print:]" " " | cut -c 1-` +
			strconv.Itoa(maxError) + `)"; else echo "error="; fi`,
		`if [ -e ` + r + `/snapshots.failed ]; then echo "snapshots_error=$(tail -n 5 ` + r + `/snapshots.err | tr -c "[:print:]" " " | cut -c 1-` +
			strconv.Itoa(maxError) + `)"; else echo "snapshots_error="; fi`,
	}
	return `failed=$(cat ` + r + `/failed 2>/dev/null); { ` + joinCommands(lines) + `; } > ` + tmp +
		` && chgrp ` + l.group + ` ` + tmp + ` && chmod 0640 ` + tmp + ` && mv -f ` + tmp + ` ` + l.result() +
		`; rc=$?; rm -rf ` + r + `; exit "$rc"`
}

func joinCommands(lines []string) string { return strings.Join(lines, "; ") }

// snapshotsScript saves the snapshots of the regular backup for the host service, which cannot open the repository: $0
// names the step, $1 is the sed command that drops the paths and exclusions of each snapshot, and the rest is the
// command of the tool that lists them. The list is written to a new file and renamed, like the result, with a format
// number and its time. The step always ends well; a failure leaves the old list and its error in the files of the
// run, where the result step reads it.
func (l layout) snapshotsScript() string {
	r, j, e, tmp := l.run(), l.run()+"/snapshots.json", l.run()+"/snapshots.err", l.snapshots()+".tmp"
	return `s=$1; shift; if "$@" > ` + j + ` 2> ` + e + ` && [ "$(wc -c < ` + j + `)" -le ` + strconv.Itoa(maxSnapshots) + ` ] && ` +
		`{ echo "format=` + strconv.Itoa(SnapshotsFormat) + `"; echo "generated=$(date +%s)"; echo "snapshots=$(sed "$s" ` + j + `)"; } > ` + tmp +
		` && chgrp ` + l.group + ` ` + tmp + ` && chmod 0640 ` + tmp + ` && mv -f ` + tmp + ` ` + l.snapshots() + `; then :; else ` +
		`echo "the list of the snapshots could not be made or saved" >> ` + e + `; : > ` + r + `/snapshots.failed; fi; cat ` + e + ` >&2; exit 0`
}
