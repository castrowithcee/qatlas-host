package persistence

import (
	"io/fs"
	"regexp"
	"strings"
)

// snapFolder holds the snaps that snapd installed, as "<name>_<revision>.snap".
const snapFolder = "/var/lib/snapd/snaps"

var (
	snapFile = regexp.MustCompile(`^([a-z0-9-]+(?:_[a-z0-9]+)?)_x?[0-9]+\.snap$`)
	snapUnit = regexp.MustCompile(`^snap\.([a-z0-9-]+(?:_[a-z0-9]+)?)\.([A-Za-z0-9-]+)\.(service|timer)$`)
	// snapRun is a command line that snapd writes, for the start, the stop and a timer of an app.
	snapRun = regexp.MustCompile(`^/usr/bin/snap run (?:--command=(?:stop|reload|post-stop) |--timer="[^"\\]*" )?([A-Za-z0-9_.-]+)$`)
)

// snapKeys are the settings snapd writes that neither name a program nor change what one loads.
var snapKeys = map[string]bool{
	"Description": true, "Documentation": true, "Requires": true, "Wants": true, "After": true, "Before": true, "PartOf": true, "X-Snappy": true,
	"SyslogIdentifier": true, "Restart": true, "RestartSec": true, "WorkingDirectory": true, "TimeoutStartSec": true, "TimeoutStopSec": true,
	"WatchdogSec": true, "Type": true, "RemainAfterExit": true, "BusName": true, "KillMode": true, "KillSignal": true, "OOMScoreAdjust": true,
	"OOMPolicy": true, "SuccessExitStatus": true, "Slice": true, "LogNamespace": true, "Delegate": true, "Sockets": true,
	"OnCalendar": true, "WantedBy": true,
}

// snaps are the names of the installed snaps.
func (s *Scanner) snaps() map[string]bool {
	out := map[string]bool{}
	entries, err := fs.ReadDir(s.Env.FS, strings.TrimPrefix(snapFolder, "/"))
	if err != nil {
		return out // without snapd there is no unit of a snap
	}
	for _, e := range entries {
		if m := snapFile.FindStringSubmatch(e.Name()); m != nil {
			out[m[1]] = true
		}
	}
	return out
}

// snapOf is the snap whose app the unit starts, or "" when the unit has another name than snapd gives it or holds a line
// that snapd would not write for exactly this app.
func snapOf(name string, content []byte) string {
	m := snapUnit.FindStringSubmatch(name)
	if m == nil {
		return ""
	}
	for line := range strings.Lines(string(content)) {
		if !snapLine(strings.TrimSpace(line), m[1], m[2]) {
			return ""
		}
	}
	return m[1]
}

func snapLine(line, snap, app string) bool {
	if strings.HasSuffix(line, `\`) {
		return false // the next line would belong to this one
	}
	if line == "" || strings.ContainsRune("#;[", rune(line[0])) {
		return true
	}
	key, value, ok := strings.Cut(line, "=")
	key, value = strings.TrimSpace(key), strings.TrimSpace(value)
	switch key {
	case "ExecStart", "ExecStop", "ExecReload", "ExecStopPost":
		r := snapRun.FindStringSubmatch(value)
		return r != nil && (r[1] == snap+"."+app || app == snap && r[1] == snap)
	case "EnvironmentFile":
		return value == "-/etc/environment"
	case "Unit":
		return value == "snap."+snap+"."+app+".service"
	}
	return ok && snapKeys[key]
}
