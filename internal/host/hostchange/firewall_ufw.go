package hostchange

import (
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// ufwPorts is the one place that knows the command line of ufw. The comment of a rule is how ufw keeps the reason.
type ufwPorts struct{ env hostfirewall.Env }

func (ufwPorts) openCommand(port int, proto, reason string) Command {
	argv := []string{"ufw", "allow", strconv.Itoa(port) + "/" + proto}
	if reason != "" {
		argv = append(argv, "comment", reason)
	}
	return Command{Argv: argv}
}

// reasonCommand changes the comment of a rule that is there; ufw removes it for an empty one.
func (ufwPorts) reasonCommand(port int, proto, reason string) Command {
	return Command{Argv: []string{"ufw", "allow", strconv.Itoa(port) + "/" + proto, "comment", reason}}
}

// closeCommand needs --force: without it ufw asks "Proceed with operation (y|n)?" and stops without a terminal.
func (ufwPorts) closeCommand(port int, proto string) Command {
	return Command{Argv: []string{"ufw", "--force", "delete", "allow", strconv.Itoa(port) + "/" + proto}}
}

func (u ufwPorts) openPorts() ([]hostfirewall.OpenPort, error) {
	rules, err := hostfirewall.ReadUFWRules(u.env.FS)
	return hostfirewall.OpenPorts(rules), err
}

func sortedPorts(p []hostfirewall.OpenPort) []hostfirewall.OpenPort {
	slices.SortStableFunc(p, func(a, b hostfirewall.OpenPort) int {
		if a.Port != b.Port {
			return a.Port - b.Port
		}
		switch {
		case a.Protocol < b.Protocol:
			return -1
		case a.Protocol > b.Protocol:
			return 1
		}
		return 0
	})
	return p
}
