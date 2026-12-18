package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// updatesEnv is what the updates are read from. Tests replace it so no real package manager is involved.
var updatesEnv = pkgmgr.SystemEnv

func init() {
	tools.Register("host.updates.list", func(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
		if err := hostEnv.requireAdmin(); err != nil {
			return nil, err
		}
		r, err := updatesResult(ctx, output.FormatJSON)
		return encodeResult(r, err)
	})
}

func newHostUpdatesCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "updates",
		Short: "List the software updates that are available",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			result, err := updatesResult(c.Context(), program.Format())
			if err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), result)
		},
	}
}

func updatesResult(ctx context.Context, f output.Format) (output.Object, error) {
	o, err := pkgmgr.Read(ctx, updatesEnv())
	var noList *pkgmgr.NoListError
	if err != nil && !errors.As(err, &noList) {
		return output.Object{}, hostError("host updates", err)
	}
	note, missing := "", ""
	if !o.Supported {
		note = "Updates are not supported on this system yet."
	}
	listUpdated, updates := any(nil), any(o.Updates)
	if f != output.FormatJSON {
		listUpdated, updates = "unknown", updatesText(o.Updates)
	}
	if noList != nil {
		missing = noList.Source
		note = "The package list of the source " + missing + " is not loaded yet, so the updates are unknown. Load it with 'sudo qhost host apply " +
			hostchange.ActionPackagesRefresh + " --confirm'."
		if updates = nil; f != output.FormatJSON {
			updates = "unknown"
		}
	}
	if !o.ListUpdated.IsZero() {
		listUpdated = o.ListUpdated.UTC().Format(time.RFC3339)
		if f != output.FormatJSON {
			listUpdated = ageText(o.ListAge)
		}
	}
	return output.Object{Fields: []output.Field{
		{Name: "supported", Value: o.Supported},
		{Name: "note", Value: note},
		{Name: "backend", Value: o.Backend},
		{Name: "list_updated", Value: listUpdated},
		{Name: "list_age_seconds", Value: int64(o.ListAge.Seconds())},
		{Name: "list_missing", Value: missing},
		{Name: "reboot_required", Value: o.Reboot.Required},
		{Name: "reboot_reason", Value: o.Reboot.Reason},
		{Name: "reboot_packages", Value: listValue(f, o.Reboot.Packages)},
		{Name: "updates", Value: updates},
	}}, nil
}

func updatesText(ups []pkgmgr.Update) string {
	if len(ups) == 0 {
		return "none"
	}
	parts := make([]string, len(ups))
	for i, u := range ups {
		s := u.Package + " " + u.Installed + " -> " + u.Available
		switch {
		case u.Held:
			s += " (held back: " + u.HeldReason + ")"
		case u.Security:
			s += " (SECURITY)"
		}
		parts[i] = s
	}
	return strings.Join(parts, "; ")
}

func ageText(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%d minutes ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d hours ago", int(d.Hours()))
	}
	return fmt.Sprintf("%d days ago", int(d.Hours()/24))
}
