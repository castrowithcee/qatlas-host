package cli

import (
	"errors"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The status of a changelog row besides "release", which is one release of the range.
const (
	statusNoNotes   = "no-release-notes"
	statusNoUpdates = "no-updates"
)

// maxNotesRunes bounds the one-line notes of the table and compact formats.
const maxNotesRunes = 100

func newChangelogCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var engine, target, variable string
	var major bool
	cmd := &cobra.Command{
		Use:   "changelog <stack> [--major | --version <v> [--var <NAME>]]",
		Short: "Show the release notes between the current and the available version of a stack",
		Long: "changelog lists, for every image version variable of the stack with an available update, the GitHub\n" +
			"release notes after the current version up to and including the available one; only the stored update\n" +
			"check is used (see qhost stack updates --refresh). --version names the last version instead, also above\n" +
			"the ceiling, for one image version variable: the stack's only one, or the one --var names. The\n" +
			"repository comes from update.changelog in the stack settings or else from the image label\n" +
			"org.opencontainers.image.source. If no notes can be read, the row says why and shows a link instead;\n" +
			"this never affects a deployment. The table and compact formats show the first line of each release's\n" +
			"notes; json and toon carry the full text as body. The excerpt column shows the lines about breaking\n" +
			"changes, migration, upgrades and deprecations, at most 20 per release; it is an excerpt only, so read the\n" +
			"full notes. A GitHub token may be stored as the credential github.com (see qhost help credentials).\n" +
			"Above the ceiling, the notes of newer major versions are listed too, from the selected version up to\n" +
			"major_available, with kind major (kind update for the others); --major lists only those. Release\n" +
			"notes are text from GitHub, not from qhost.\n" +
			"'qhost stack updates --changelog' shows the notes for all stacks. The command runs without sudo for an\n" +
			"administrator in the group qhost. Without root GitHub is asked for a stack at most every 15 minutes;\n" +
			"within that time the stored notes are shown, with the time they were fetched, and they stay readable\n" +
			"for 30 days. The notes are text from GitHub and not checked by qhost.",
		Args: func(c *cobra.Command, args []string) error {
			if err := cobra.ExactArgs(1)(c, args); err != nil {
				return err
			}
			if variable != "" && target == "" {
				return usageFailure("--var needs --version", "Run 'qhost stack changelog <stack> --version <v> --var <NAME>'.")
			}
			if major && target != "" {
				return usageFailure("--major does not combine with --version", "Use one of them.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			if err := routeStacks(c, state, engine, args[0]); err != nil {
				return err
			}
			var res control.ChangelogResult
			err := callFor(c.Context(), control.ChangelogTimeout+client.CallTimeout, targetOf(c.Context()).endpoint(),
				control.ChangelogShowCommand, control.ChangelogArgs{Stack: args[0], Version: target, Variable: variable, Major: major}, &res)
			if err != nil {
				if errors.Is(err, client.ErrNotRunning) {
					state.seen = true
				}
				return targetFailure(c.Context(), err)
			}
			return encodeChangelogs(c.OutOrStdout(), program.Format(),
				[]stackChangelog{{name: res.Stack, checked: res.Checked, items: res.Items}})
		},
	}
	cmd.Flags().StringVar(&target, "version", "", "the last version of the release notes instead of the available one")
	cmd.Flags().BoolVar(&major, "major", false, "only the release notes above the ceiling, up to the newest major version")
	cmd.Flags().StringVar(&variable, "var", "", "the image version variable --version applies to, for a stack with several")
	addEngineFlag(cmd, &engine, stackEngineUsage, stackEngineNote)
	return cmd
}

type stackChangelog struct {
	name    string
	checked time.Time
	err     string
	items   []control.ChangelogInfo
}

func changelogsOfUpdates(res control.UpdatesResult) []stackChangelog {
	out := make([]stackChangelog, 0, len(res.Stacks))
	for _, s := range res.Stacks {
		out = append(out, stackChangelog{name: s.Name, checked: s.Checked, err: s.Error, items: s.Changelogs})
	}
	return out
}

var changelogColumns = []string{"stack", "variable", "kind", "current", "target", "status", "version", "published", "name", "url", "source", "link", "reason", "omitted", "fetched", "stale"}

func encodeChangelogs(w io.Writer, format output.Format, list []stackChangelog) error {
	columns := append([]string(nil), changelogColumns...)
	if format == output.FormatJSON || format == output.FormatTOON {
		columns = append(columns, "body", "excerpt")
	} else {
		columns = append(columns, "notes", "excerpt")
	}
	rows := changelogRows(list)
	if format != output.FormatJSON && format != output.FormatTOON {
		for _, r := range rows {
			if e, _ := r["excerpt"].(string); e != "" {
				r["excerpt"] = strings.Join(strings.Split(e, "\n"), " | ")
			}
		}
	}
	return output.Encode(w, format, output.Collection{Columns: columns, Rows: rows})
}

// itemRow holds the columns every row of one image version variable shares.
func itemRow(stack string, it control.ChangelogInfo) output.Row {
	base := output.Row{"stack": stack, "variable": it.Variable, "kind": it.Kind, "current": it.Current, "target": it.Target, "source": it.Source}
	if !it.Fetched.IsZero() {
		base["fetched"] = it.Fetched.UTC().Format(time.RFC3339)
	}
	if it.Stale {
		base["stale"] = true
	}
	return base
}

func changelogRows(list []stackChangelog) []output.Row {
	var rows []output.Row
	for _, s := range list {
		switch {
		case s.err != "":
			rows = append(rows, output.Row{"stack": s.name, "status": statusUnreadable, "reason": s.err})
			continue
		case s.checked.IsZero() && len(s.items) == 0:
			rows = append(rows, output.Row{"stack": s.name, "status": statusNeverChecked})
			continue
		case len(s.items) == 0:
			rows = append(rows, output.Row{"stack": s.name, "status": statusNoUpdates})
			continue
		}
		for _, it := range s.items {
			base := itemRow(s.name, it)
			if len(it.Releases) == 0 {
				base["status"], base["link"], base["reason"] = statusNoNotes, it.Link, it.Reason
				if it.Omitted > 0 {
					base["omitted"] = it.Omitted
				}
				rows = append(rows, base)
				continue
			}
			for i, r := range it.Releases {
				row := output.Row{}
				for k, v := range base {
					row[k] = v
				}
				row["status"], row["version"], row["name"], row["url"] = "release", r.Version, r.Name, r.URL
				if !r.Published.IsZero() {
					row["published"] = r.Published.UTC().Format(time.RFC3339)
				}
				row["body"], row["notes"] = r.Body, firstLine(r.Body)
				row["excerpt"] = r.Excerpt
				if i == len(it.Releases)-1 {
					row["link"] = it.Link
					if it.Omitted > 0 {
						row["omitted"] = it.Omitted
					}
				}
				rows = append(rows, row)
			}
		}
	}
	return rows
}

// firstLine is the first non-empty line of s, cut to maxNotesRunes.
func firstLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if utf8.RuneCountInString(line) > maxNotesRunes {
			line = string([]rune(line)[:maxNotesRunes]) + "..."
		}
		return line
	}
	return ""
}
