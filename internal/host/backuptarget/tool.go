package backuptarget

import (
	"regexp"
	"strconv"
	"strings"
)

// Tool is the program that keeps the backups of a target.
type Tool string

const (
	ToolRestic Tool = "restic"
	ToolBorg   Tool = "borg"
)

// Tools lists the tools in the order they are offered; restic, the first, reaches every kind of target.
var Tools = []Tool{ToolRestic, ToolBorg}

// Tag marks the snapshots of the regular backup: the tag of restic, the start of the archive names of borg
// (Tag-<host>-<time>). The retention touches no other snapshot and none of another host.
const Tag = "qhost"

// archiveTime is the pattern of the time at the end of an archive name. With it the pattern of the host web does not
// match the archives of the host web-2.
const archiveTime = "[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*"

// borgPruneScript keeps $1 days, $2 weeks and $3 months of the archives of this host; the rest is the borg command. borg
// prunes by name only, so an archive of this host that an earlier release named Tag-<time> first gets the host into its
// name. borg names a host by the part before the first dot.
const borgPruneScript = `d=$1; w=$2; m=$3; shift 3; h=$(uname -n); h=${h%%.*}; ` +
	`old=$("$@" list --glob-archives "` + Tag + `-` + archiveTime + `" --format "{hostname} {archive}{NL}") || exit 1; ` +
	`echo "$old" | while read -r o a; do if [ "$o" = "$h" ]; then ` +
	`"$@" rename "::$a" "` + Tag + `-$h-${a#` + Tag + `-}" < /dev/null || exit 1; fi; done || exit 1; ` +
	`"$@" prune --glob-archives "` + Tag + `-$h-` + archiveTime + `" --keep-daily "$d" --keep-weekly "$w" --keep-monthly "$m"`

// Program is the tool of the target; a target listed without one uses restic.
func (t Target) Program() Tool {
	if t.Tool == "" {
		return ToolRestic
	}
	return t.Tool
}

// Repo is the repository of the target Name as its tool opens it inside a unit. Each command of an operation is the
// whole argument list, so the operations read the same for both tools.
type Repo struct {
	Name   string
	Target Target
	// Dir is the private credential folder of the unit (CredentialFolder).
	Dir string
	// Cache is the folder the tool keeps its cache in, borg also its security data. Empty runs restic without a
	// cache and keeps them for borg in /tmp, which must be private to the unit.
	Cache string
	// ReadOnly takes no lock in the repository, so the run only reads, even from a folder it may not write.
	ReadOnly bool
	// NumericIDs lets Extract keep the numbers of the owners as the old host had them. borg otherwise gives a file to the
	// account of this host with the name of the old owner; restic always keeps the number.
	NumericIDs bool
}

// Env is the environment the tool needs: S3 for restic takes the access key from the credentials file it names;
// borg reads the repository, its passphrase through a command that reads the key credential, and where to keep its
// cache, and refuses a repository that moved or is not encrypted instead of asking.
func (r Repo) Env() []string {
	if r.Target.Program() == ToolBorg {
		base := r.Cache + "/borg"
		if r.Cache == "" {
			base = "/tmp/borg"
		}
		return []string{"BORG_REPO=" + r.Target.Repository(), "BORG_PASSCOMMAND=cat " + r.Dir + KeyCredential(r.Name),
			"BORG_BASE_DIR=" + base, "BORG_RELOCATED_REPO_ACCESS_IS_OK=no", "BORG_UNKNOWN_UNENCRYPTED_REPO_ACCESS_IS_OK=no"}
	}
	if r.Target.Kind == KindS3 {
		return []string{"AWS_SHARED_CREDENTIALS_FILE=" + r.Dir + AccessCredential(r.Name)}
	}
	return nil
}

// Base is the tool against the repository, before the command of an operation. restic reads the key from its
// password file and a REST server with a user from its repository file; borg reads both from its environment (Env).
// SFTP logs in through an ssh command with the private key or, for a password, through sshpass, which reads it
// from its file; borg adds the port and the login itself.
func (r Repo) Base() []string {
	t, access := r.Target, r.Dir+AccessCredential(r.Name)
	ssh := append(sshpass(t, access), "ssh")
	if t.Program() == ToolBorg {
		argv := []string{"borg"}
		if r.ReadOnly {
			argv = append(argv, "--bypass-lock")
		}
		if t.Kind == KindSFTP {
			argv = append(argv, "--rsh", strings.Join(append(ssh, sshOptions(t, access)...), " "))
		}
		return argv
	}
	argv := []string{"restic", "--no-cache"}
	if r.Cache != "" {
		argv = []string{"restic", "--cache-dir", r.Cache + "/restic"}
	}
	argv = append(argv, "--password-file", r.Dir+KeyCredential(r.Name))
	if t.Kind == KindREST && t.User != "" {
		argv = append(argv, "--repository-file", access)
	} else {
		argv = append(argv, "--repo", t.Repository())
	}
	if t.Kind == KindSFTP {
		ssh = append(append(ssh, "-p", strconv.Itoa(t.Port)), sshOptions(t, access)...)
		argv = append(argv, "--option", "sftp.command="+strings.Join(append(ssh, t.User+"@"+t.Host, "-s", "sftp"), " "))
	}
	if r.ReadOnly {
		argv = append(argv, "--no-lock")
	}
	return argv
}

func (r Repo) run(restic, borg []string) []string {
	if r.Target.Program() == ToolBorg {
		return append(r.Base(), borg...)
	}
	return append(r.Base(), restic...)
}

// Init creates the repository, for borg encrypted with a key kept in the repository and opened by the key of the
// backups (repokey), like restic.
func (r Repo) Init() []string {
	return r.run([]string{"init"}, []string{"init", "--encryption=repokey", "--make-parent-dirs"})
}

// Open reads the repository with its key and changes nothing, which shows that it is reachable and the key fits.
func (r Repo) Open() []string {
	r.ReadOnly = r.ReadOnly || r.Target.Program() == ToolBorg
	return r.run([]string{"cat", "config"}, []string{"list", "--short", "--last", "1"})
}

// Backup saves the paths listed in the file from, one per line, as a snapshot marked with Tag, without the
// patterns of exclude and without the folders marked with a CACHEDIR.TAG, and prints its summary as JSON. borg
// reads the paths as the roots of a pattern file, so each line there is "R <path>"; its patterns are shell
// patterns like those of restic. A borg run that ends with warnings, such as a file that changed while it was read,
// still made the archive and ends well, as restic does.
func (r Repo) Backup(from string, exclude []string) []string {
	if r.Target.Program() == ToolBorg {
		argv := []string{"/bin/sh", "-c", `"$@"; rc=$?; if [ "$rc" -eq 1 ]; then exit 0; fi; exit "$rc"`, "borg-create"}
		argv = append(append(argv, r.Base()...), "create", "--json", "--exclude-caches", "--patterns-from", from)
		for _, p := range exclude {
			argv = append(argv, "--exclude=sh:"+p)
		}
		return append(argv, "::"+Tag+"-{hostname}-{now}")
	}
	argv := append(r.Base(), "backup", "--json", "--tag", Tag, "--exclude-caches", "--files-from-verbatim", from)
	for _, p := range exclude {
		argv = append(argv, "--exclude="+p)
	}
	return argv
}

// resticForgetScript runs the restic command for the snapshots of this host only: grouping by host alone would apply the
// retention of this host to the snapshots of the others as well.
const resticForgetScript = `"$@" --host "$(uname -n)"`

// Forget removes the snapshots of this host marked with Tag beyond the last one of so many days, weeks and months. restic
// frees the space in the same run, borg with Compact.
func (r Repo) Forget(daily, weekly, monthly int) []string {
	d, w, m := strconv.Itoa(daily), strconv.Itoa(weekly), strconv.Itoa(monthly)
	if r.Target.Program() == ToolBorg {
		return append([]string{"/bin/sh", "-c", borgPruneScript, "borg-prune", d, w, m}, r.Base()...)
	}
	argv := append([]string{"/bin/sh", "-c", resticForgetScript, "restic-forget"}, r.Base()...)
	return append(argv, "forget", "--prune", "--tag", Tag, "--group-by", "host", "--keep-daily", d, "--keep-weekly", w, "--keep-monthly", m)
}

// Compact frees the space of the snapshots Forget removed; nil for restic, whose forget does it.
func (r Repo) Compact() []string {
	if r.Target.Program() == ToolBorg {
		return r.run(nil, []string{"compact"})
	}
	return nil
}

// Snapshots lists the snapshots of every host marked with Tag as JSON: for restic an array of snapshots, for borg an
// object whose field archives holds them, each with the host the format adds.
func (r Repo) Snapshots() []string {
	return r.run([]string{"snapshots", "--json", "--tag", Tag}, []string{"list", "--json", "--format", "{hostname}", "--glob-archives", Tag + "-*"})
}

// Check checks the repository. restic reads percent of the data and verifies it. borg cannot read a share: it
// checks the checksums of all the data where the repository lies, without sending it, and the metadata of the
// archives (borg check without --verify-data), so it counts as reading all data; DataPercent tells the share.
func (r Repo) Check(percent int) []string {
	return r.run([]string{"check", "--read-data-subset=" + strconv.Itoa(percent) + "%"}, []string{"check"})
}

// DataPercent is the share of the data Check reads for the share asked for.
func (t Target) DataPercent(percent int) int {
	if t.Program() == ToolBorg {
		return 100
	}
	return percent
}

// Extract restores the absolute paths of the snapshot, or all of it without paths, into the folder and verifies
// what it restored: restic reads the files again (--verify), borg checks every piece of data as it decrypts it.
// borg restores into the current folder, so the command first changes into the folder.
func (r Repo) Extract(snapshot, folder string, paths ...string) []string {
	if r.Target.Program() == ToolBorg {
		argv := append(append([]string{"env", "--chdir=" + folder}, r.Base()...), "extract")
		if r.NumericIDs {
			argv = append(argv, "--numeric-ids")
		}
		argv = append(argv, "::"+snapshot)
		for _, p := range paths {
			argv = append(argv, "pp:"+strings.TrimPrefix(p, "/"))
		}
		return argv
	}
	argv := append(r.Base(), "restore", "--verify", "--target", folder)
	for _, p := range paths {
		argv = append(argv, "--include", p)
	}
	return append(argv, snapshot)
}

// Cat prints the content of the file at the absolute path of the snapshot.
func (r Repo) Cat(snapshot, path string) []string {
	if r.Target.Program() == ToolBorg {
		r.ReadOnly = true
		return r.run(nil, []string{"extract", "--stdout", "::" + snapshot, "pp:" + strings.TrimPrefix(path, "/")})
	}
	return r.run([]string{"dump", snapshot, path}, nil)
}

// Export writes the snapshot, or only the absolute folder path in it ("/" is all of it), as an archive of the format
// (FormatTar or FormatZip) to standard output. borg writes only tar, whatever the format asks for (NativeArchive).
func (r Repo) Export(snapshot, path, format string) []string {
	if r.Target.Program() == ToolBorg {
		argv := r.run(nil, []string{"export-tar", "::" + snapshot, "-"})
		if p := strings.TrimPrefix(path, "/"); p != "" {
			argv = append(argv, p)
		}
		return argv
	}
	return r.run([]string{"dump", "--archive", format, snapshot, path}, nil)
}

// snapshotRef is how a snapshot is named to the tool: the ID of a restic snapshot, the name of a borg archive of the
// regular backup. Neither starts with a dash, so no value is read as an option.
var snapshotRef = regexp.MustCompile(`^([0-9a-f]{4,64}|` + Tag + `-[A-Za-z0-9._:+-]{1,100})$`)

// ValidSnapshot reports whether s names a snapshot as Extract and List take it.
func ValidSnapshot(s string) bool { return snapshotRef.MatchString(s) }

// List prints the entries of the snapshot below the absolute path ("/" for all), one per line with the mode, owner,
// size and time where the tool has them. restic lists one folder level from version 0.17 and everything below
// before; borg lists everything below the path. A borg run takes no lock, since it only reads.
func (r Repo) List(snapshot, path string) []string {
	if r.Target.Program() == ToolBorg {
		r.ReadOnly = true
		argv := r.run(nil, []string{"list", "--format", "{mode} {user} {group} {size} {isomtime} {path}{NL}", "::" + snapshot})
		if p := strings.TrimPrefix(path, "/"); p != "" {
			argv = append(argv, "pp:"+p)
		}
		return argv
	}
	return r.run([]string{"ls", "--long", snapshot, path}, nil)
}

// ListTree prints everything below the absolute paths of the snapshot, one JSON object per entry and line with its
// path, type and size. borg names the paths without the first slash and ends with 1 when the snapshot lacks one of
// them, which is no failure.
func (r Repo) ListTree(snapshot string, paths ...string) []string {
	if r.Target.Program() == ToolBorg {
		r.ReadOnly = true
		argv := []string{"/bin/sh", "-c", `"$@"; rc=$?; if [ "$rc" -eq 1 ]; then exit 0; fi; exit "$rc"`, "borg-list"}
		argv = append(append(argv, r.Base()...), "list", "--json-lines", "::"+snapshot)
		for _, p := range paths {
			argv = append(argv, "pp:"+strings.TrimPrefix(p, "/"))
		}
		return argv
	}
	return append(append(r.Base(), "ls", "--json", "--recursive", snapshot), paths...)
}
