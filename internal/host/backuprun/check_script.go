package backuprun

import "strconv"

// The steps of a check run, which name its files in the run folder and the step that failed in the result.
const (
	stepCheck   = "check"
	stepSelect  = "select"
	stepRestore = "restore"
)

// selectProgram is the awk program that chooses k random files from the listing of a snapshot (restic ls --json):
// one reservoir pass, so the listing of millions of files is never kept. It reads the path of a node of the type file
// and skips every path that holds a wildcard, which restic would read as a pattern, or a backslash, which is how the
// listing writes quotes and line breaks. It holds no backslash and no single quote itself, as a word of a unit file
// cannot (unitWord).
const selectProgram = `BEGIN { FS = sprintf("%c", 34); srand() } ` +
	`$6 == "type" && $8 == "file" && $10 == "path" && substr($12, 1, 1) == "/" && $12 !~ "[*?[]" && index($12, sprintf("%c", 92)) == 0 ` +
	`{ n++; if (n <= k) a[n] = $12; else { j = int(rand() * n) + 1; if (j <= k) a[j] = $12 } } ` +
	`END { for (i = 1; i <= k && i <= n; i++) print a[i] }`

// checkInitScript clears the files of an earlier run, whatever it left, and notes the start. rm does not follow a
// link, so a link in the restored files is deleted, not entered.
func (l layout) checkInitScript() string {
	return "rm -rf " + l.run() + " " + l.restore() + " && mkdir -m 0700 " + l.run() + " " + l.restore() +
		" && date +%s > " + l.run() + "/started"
}

// selectScript chooses the files to restore: $0 names the step, $1 is how many, $2 the awk program and the rest the
// restic command. It looks only at the snapshots of this host, which may share the repository with others. Without one
// the list stays empty, which the result shows as a restore that was left out.
func (l layout) selectScript() string {
	r := l.run()
	return `k=$1; prog=$2; shift 2; h=$(uname -n); "$@" snapshots --json --tag qhost --host "$h" --latest 1 > ` + r + `/snapshots.json || exit 1; ` +
		`case "$(cat ` + r + `/snapshots.json)" in "[]"|null|"") : > ` + r + `/selected; exit 0;; esac; ` +
		`{ "$@" ls --json --tag qhost --host "$h" latest; echo $? > ` + r + `/ls.rc; } | awk -v k="$k" "$prog" > ` + r + `/selected; ` +
		`[ "$(cat ` + r + `/ls.rc)" = 0 ]`
}

// restoreScript restores the chosen files of the last snapshot of this host into the private folder and has restic read them
// again against the repository (--verify). It fails when restic does, and when fewer files than chosen came back, which
// restic reports as a success. $0 names the step and the rest is the restic command.
func (l layout) restoreScript() string {
	r := l.run()
	return `[ -s ` + r + `/selected ] || exit 0; set -- "$@" restore --tag qhost --host "$(uname -n)" --verify --target ` + l.restore() + `; ` +
		`while IFS= read -r p; do set -- "$@" --include "$p"; done < ` + r + `/selected; "$@" latest || exit 1; ` +
		`[ "$(find ` + l.restore() + ` -type f | wc -l)" -eq "$(wc -l < ` + r + `/selected)" ] || ` +
		`{ echo "fewer files were restored than were chosen" >&2; exit 1; }`
}

// checkResultScript writes the result of the run, whether it succeeded or not, like resultScript: $1 is the target, $2
// the share of the data read and $3 the number of files wanted; SERVICE_RESULT and EXIT_STATUS come from systemd. It
// then deletes the restored files and the files of the run, which it does in every case.
func (l layout) checkResultScript() string {
	r, tmp := l.run(), l.result()+".tmp"
	lines := []string{
		`echo "format=` + strconv.Itoa(CheckResultFormat) + `"`,
		`echo "target=$1"`,
		`echo "started=$(cat ` + r + `/started 2>/dev/null)"`,
		`echo "finished=$(date +%s)"`,
		`echo "service_result=$SERVICE_RESULT"`,
		`echo "exit_status=$EXIT_STATUS"`,
		`echo "failed_step=$failed"`,
		`echo "data_percent=$2"`,
		`echo "files_wanted=$3"`,
		`echo "files_chosen=$(cat ` + r + `/selected 2>/dev/null | wc -l)"`,
		`echo "files_restored=$(find ` + l.restore() + ` -type f 2>/dev/null | wc -l)"`,
		`if [ -n "$failed" ]; then echo "error=$(tail -n 5 ` + r + `/"$failed".err | tr -c "[:print:]" " " | cut -c 1-` +
			strconv.Itoa(maxError) + `)"; else echo "error="; fi`,
	}
	return `failed=$(cat ` + r + `/failed 2>/dev/null); { ` + joinCommands(lines) + `; } > ` + tmp +
		` && chgrp ` + l.group + ` ` + tmp + ` && chmod 0640 ` + tmp + ` && mv -f ` + tmp + ` ` + l.result() +
		`; rc=$?; rm -rf ` + l.restore() + ` ` + r + `; exit "$rc"`
}

// borgSelectProgram is selectProgram for the listing of an archive of borg in the form "{type} {path}{NL}": it chooses
// k random regular files (type -). Their paths are relative to / and are restored as path prefixes (pp:), so no
// character of a path is read as a pattern.
const borgSelectProgram = `BEGIN { srand() } substr($0, 1, 2) == "- " && length($0) > 2 ` +
	`{ n++; p = substr($0, 3); if (n <= k) a[n] = p; else { j = int(rand() * n) + 1; if (j <= k) a[j] = p } } ` +
	`END { for (i = 1; i <= k && i <= n; i++) print a[i] }`

// borgSelectScript is selectScript for borg: it notes the name of the last archive of the regular backup of this host,
// which the restore reads, and lists that archive. It compares the host borg recorded, the part of its name before the
// first dot, since an archive of an earlier release has no host in its name.
func (l layout) borgSelectScript() string {
	r := l.run()
	return `k=$1; prog=$2; shift 2; h=$(uname -n); ` +
		`l=$("$@" list --glob-archives "` + snapshotTag + `-*" --format "{hostname} {archive}{NL}") || exit 1; ` +
		`echo "$l" | { a=; while read -r o n; do if [ "$o" = "${h%%.*}" ]; then a=$n; fi; done; [ -z "$a" ] || echo "$a"; } > ` + r + `/latest; ` +
		`[ -s ` + r + `/latest ] || { : > ` + r + `/selected; exit 0; }; ` +
		`{ "$@" list --format "{type} {path}{NL}" "::$(cat ` + r + `/latest)"; echo $? > ` + r + `/ls.rc; } | awk -v k="$k" "$prog" > ` + r + `/selected; ` +
		`[ "$(cat ` + r + `/ls.rc)" = 0 ]`
}

// borgRestoreScript is restoreScript for borg: borg extract restores into the current folder and checks every piece of
// data as it decrypts it.
func (l layout) borgRestoreScript() string {
	r := l.run()
	return `[ -s ` + r + `/selected ] || exit 0; set -- "$@" extract "::$(cat ` + r + `/latest)"; ` +
		`while IFS= read -r p; do set -- "$@" "pp:$p"; done < ` + r + `/selected; cd ` + l.restore() + ` && "$@" || exit 1; ` +
		`[ "$(find ` + l.restore() + ` -type f | wc -l)" -eq "$(wc -l < ` + r + `/selected)" ] || ` +
		`{ echo "fewer files were restored than were chosen" >&2; exit 1; }`
}
