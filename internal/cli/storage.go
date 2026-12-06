package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// storageHost is the service column of the stores of the host service.
const storageHost = "host"

// storageCleanupLimit bounds one cleanup call: compacting a large history database takes longer than a normal call.
const storageCleanupLimit = 10 * time.Minute

const storageLong = "storage shows the data that the host service and every deploy service keep: each store with its name, its\n" +
	"size, its oldest entry and how long it keeps its data (its retention). A store without any retention shows\n" +
	"none and grows until it is cleaned by hand. It shows no raw data and changes nothing. show needs no sudo for\n" +
	"an administrator in the group qhost; clean needs sudo. See 'qhost help stored-data'."

// storageSource is one service that keeps data: the host service or the deploy service of an engine.
type storageSource struct {
	label  string
	target engineTarget
	host   bool
}

func (s storageSource) call(c *cobra.Command, limit time.Duration, command string, result any) error {
	if s.host {
		return callFor(c.Context(), limit, hostEndpoint(), command, nil, result)
	}
	return callFor(c.Context(), limit, s.target.endpoint(), command, nil, result)
}

// failure turns an error of this service into a diagnostic that names it.
func (s storageSource) failure(err error) error {
	if s.host {
		return hostFailure(err)
	}
	return targetFailure(withEngine(context.Background(), s.target), err)
}

// storageSources lists the host service and the deploy service of every engine; --engine names one deploy
// service and leaves out the host service.
func storageSources(engine string) ([]storageSource, error) {
	if engine != "" {
		t, err := folders.namedEngine(engine)
		if err != nil {
			return nil, err
		}
		return []storageSource{{label: t.id(), target: t}}, nil
	}
	targets, err := folders.engineTargets()
	if err != nil {
		return nil, err
	}
	out := []storageSource{{label: storageHost, host: true}}
	for _, t := range targets {
		out = append(out, storageSource{label: t.id(), target: t})
	}
	return out, nil
}

type storageReply[T any] struct {
	src   storageSource
	value T
	err   error
}

// askStorage sends one command to every source at the same time and answers in the order of sources.
func askStorage[T any](c *cobra.Command, limit time.Duration, sources []storageSource, command string) []storageReply[T] {
	out := make([]storageReply[T], len(sources))
	var wg sync.WaitGroup
	for i, s := range sources {
		out[i].src = s
		wg.Go(func() { out[i].err = s.call(c, limit, command, &out[i].value) })
	}
	wg.Wait()
	return out
}

// storageOutcome keeps the answers of the services that could be reached. A service that could not be asked is
// named in a warning; the command fails only when none answered.
func storageOutcome[T any](c *cobra.Command, state *notRunning, replies []storageReply[T]) ([]storageReply[T], []storageReply[T], error) {
	var ok, failed []storageReply[T]
	for _, r := range replies {
		if r.err == nil {
			ok = append(ok, r)
		} else {
			failed = append(failed, r)
		}
	}
	if len(ok) == 0 {
		if errors.Is(failed[0].err, client.ErrNotRunning) {
			state.seen = true
		}
		return nil, nil, failed[0].src.failure(failed[0].err)
	}
	return ok, failed, nil
}

func warnStorage[T any](c *cobra.Command, failed []storageReply[T]) {
	for _, f := range failed {
		what := "the deploy service of the " + f.src.label + " engine"
		if f.src.host {
			what = "the host service"
		}
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "warning: %s could not be asked (%s); its stores are unknown\n", what, briefReason(f.err))
	}
}

// retentionText says how long a store keeps its data, or none.
func retentionText(r control.StorageRetention) string {
	if r.None() {
		return "none"
	}
	var parts []string
	if r.Seconds > 0 {
		parts = append(parts, control.FormatRetention(r.Seconds))
	}
	if r.Count > 0 {
		parts = append(parts, fmt.Sprintf("%d entries", r.Count))
	}
	if r.Detail != "" {
		parts = append(parts, r.Detail)
	}
	return strings.Join(parts, ", ")
}

func storageRow(service string, s control.StorageInfo) output.Row {
	row := output.Row{"service": service, "name": s.Name, "store": s.Key, "size": bytesText(uint64(max(s.SizeBytes, 0))),
		"size_bytes": s.SizeBytes, "oldest": "", "retention": retentionText(s.Retention)}
	if s.Oldest != nil {
		row["oldest"] = s.Oldest.UTC().Format(time.RFC3339)
	}
	return row
}

func cleanupRow(service string, s control.StorageCleanupInfo) output.Row {
	row := output.Row{"service": service, "store": s.Key, "freed": bytesText(uint64(max(s.FreedBytes, 0))), "freed_bytes": s.FreedBytes, "note": "", "code": s.Code, "message": s.Message}
	switch {
	case s.Code == control.CodeNoSpace:
		row["note"] = "not compacted, too little free space: " + s.Message
	case s.Code != "" || s.Message != "":
		row["note"] = s.Message
	}
	return row
}

func newStorageCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	group := &cobra.Command{
		Use:   "storage",
		Short: "Show the data the host service and the deploy services keep, or clean up what is expired",
		Long:  storageLong,
	}
	group.AddCommand(newStorageShowCommand(program, state), newStorageCleanCommand(program, state))
	return group
}

func newStorageShowCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Show every store with its size, its oldest entry and its retention",
		Long: "show prints one line for each store of the host service and of the deploy service of every engine: the\n" +
			"service (host, system or rootless:<user>), the name of the store, its size, its oldest entry and how long it\n" +
			"keeps its data. A store with no retention shows none. The machine-readable output also gives size_bytes.\n" +
			"A service that cannot be asked, such as one that is not running, is named in a warning and the others are\n" +
			"still shown. It shows no raw data and changes nothing, and needs no sudo for an administrator in the\n" +
			"group qhost. See 'qhost help stored-data'.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			sources, err := storageSources("")
			if err != nil {
				return err
			}
			ok, failed, err := storageOutcome(c, state, askStorage[control.StorageResult](c, peerLimit, sources, control.StorageCommand))
			if err != nil {
				return err
			}
			warnStorage(c, failed)
			rows := []output.Row{}
			for _, r := range ok {
				for _, s := range r.value.Stores {
					rows = append(rows, storageRow(r.src.label, s))
				}
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Collection{
				Columns: []string{"service", "name", "size", "oldest", "retention", "store", "size_bytes"}, Rows: rows})
		},
	}
}

func newStorageCleanCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var engine string
	var gate *cobracli.Gate
	clean := &cobra.Command{
		Use:   "clean [--engine <id>] [--yes]",
		Short: "Apply the retention of every store at once and give the free space back (needs root)",
		Long: "clean applies the retention of the stores of the host service and of every deploy service at once and shows,\n" +
			"for each store, how many bytes it gave back. It deletes only what the retention would delete anyway, never\n" +
			"more. The history database of the host load is compacted afterwards, which needs free space on its file\n" +
			"system as large as the file; where there is too little, the expired data is still deleted and the store\n" +
			"shows a note that it was not compacted. Action logs lose only whole day files that are older than their\n" +
			"retention, never single entries, so their hash chain stays intact. Backups keep following the rules of\n" +
			"their stack. A service that cannot be reached is named and the command ends with exit code 1 after the\n" +
			"report of the others. The command asks first (default no); without a terminal it refuses unless --yes is\n" +
			"given (with --agent, --yes is always needed). Run it with sudo; every cleanup is written to the action log.\n" +
			"--engine cleans the deploy service of one engine only: " + engineIDs + ". See 'qhost help stored-data'.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			sources, err := storageSources(engine)
			if err != nil {
				return err
			}
			question := "Apply the retention of every store now? Expired data is deleted for good; nothing else is."
			return gate.Run(cobracli.Request{Question: question}, func() error {
				replies := askStorage[control.StorageCleanupResult](c, storageCleanupLimit, sources, control.StorageCleanupCommand)
				ok, failed, err := storageOutcome(c, state, replies)
				if err != nil {
					return err
				}
				rows := []output.Row{}
				for _, r := range ok {
					for _, s := range r.value.Stores {
						rows = append(rows, cleanupRow(r.src.label, s))
					}
				}
				if err := output.Encode(c.OutOrStdout(), program.Format(), output.Collection{
					Columns: []string{"service", "store", "freed", "note", "freed_bytes", "code", "message"}, Rows: rows}); err != nil {
					return err
				}
				if len(failed) == 0 {
					return nil
				}
				warnStorage(c, failed)
				return &cli.Failure{Code: output.CodeRuntime, Message: "the cleanup did not reach every service",
					NextStep: "Start the service named in the warning, then run the command again."}
			})
		},
	}
	clean.Flags().StringVar(&engine, "engine", "", "clean only the deploy service of this engine: "+engineIDs)
	gate = program.AddGate(clean, cobracli.Gates{Question: true})
	return clean
}
