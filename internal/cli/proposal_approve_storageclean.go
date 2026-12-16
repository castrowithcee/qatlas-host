package cli

import (
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// storageCleanKeys are the stores each service applies a retention to when it cleans up, as its overview names
// them. Everything else a service keeps is not touched by the cleanup.
var storageCleanKeys = map[bool][]string{
	true:  {"metrics.db", "logs", "proposals"},
	false: {"audit", "service-log", "changelog-cache", "runtime.db"},
}

// approveStorageClean reviews and applies a proposal of the kind storage-clean or host-storage-clean: it shows the
// stores of the one service that stores the proposal with their retention, says that expired entries are deleted
// for good, asks, checks proposal and effect again and runs the cleanup of that service the way 'qhost storage
// clean' does, without touching any other service.
func approveStorageClean(c *cobra.Command, program *cobracli.Program, state *notRunning, _ *redact.Redactor,
	first control.ProposalShowResult, o approveOptions) error {
	host := first.Kind == control.ProposalKindHostStorageClean
	service := storageHost
	if !host {
		service = targetOf(c.Context()).id()
	}
	return approveServiceCmd(c, program, state, first, o, serviceCmdApproval{
		question: "Approve proposal " + first.ID + " and delete the expired data of the " + service + " service for good?",
		effect:   func() (string, error) { return storageCleanEffect(c, state, host, service) },
		apply: func() ([]output.Field, error) {
			var res control.StorageCleanupResult
			err := callRemote(c, state, storageCleanupLimit, control.StorageCleanupCommand, &res)
			return storageCleanFields(service, res), err
		},
	})
}

// callRemote asks the service the context names without arguments.
func callRemote(c *cobra.Command, state *notRunning, limit time.Duration, command string, result any) error {
	return remoteCall(c, state, limit, command, nil, result)
}

// storageCleanFields is the result of a cleanup: the service, the bytes given back in all and for each store, and
// the stores that could not be cleaned completely.
func storageCleanFields(service string, res control.StorageCleanupResult) []output.Field {
	var total int64
	var stores, problems []string
	for _, s := range res.Stores {
		total += max(s.FreedBytes, 0)
		stores = append(stores, s.Key+"="+bytesText(uint64(max(s.FreedBytes, 0))))
		if s.Code != "" || s.Message != "" {
			problems = append(problems, s.Key+": "+shortText(s.Message))
		}
	}
	return []output.Field{{Name: "service", Value: service}, {Name: "freed_bytes", Value: total},
		{Name: "stores", Value: strings.Join(stores, ",")}, {Name: "problems", Value: strings.Join(problems, "; ")}}
}

// storageCleanEffect names the stores the cleanup applies to with their retention, and says what it deletes and
// what it leaves. It shows no size, which changes with every read. It only reads.
func storageCleanEffect(c *cobra.Command, state *notRunning, host bool, service string) (string, error) {
	var overview control.StorageResult
	if err := callRemote(c, state, peerLimit, control.StorageCommand, &overview); err != nil {
		return "", err
	}
	var out strings.Builder
	writeWrapped(&out, "  service:  ", service)
	for _, key := range storageCleanKeys[host] {
		for _, s := range overview.Stores {
			if s.Key == key {
				writeWrapped(&out, "  store:    ", s.Name+", keeps "+retentionText(s.Retention))
			}
		}
	}
	out.WriteString("Effect: in each store above, entries older than its retention are deleted for good, as the store would delete " +
		"them itself at its next write or rotation; entries inside the retention are kept. Action logs lose only whole day files, " +
		"never single entries. A deleted log or history entry cannot be restored. Backups, run history, notification channels " +
		"and settings are not touched.")
	if host {
		out.WriteString(" The usage history is compacted afterwards, which needs free space as large as its file; with less, the expired " +
			"entries are still deleted.")
	}
	out.WriteString("\n")
	return out.String(), nil
}
