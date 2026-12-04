package cli

import (
	"errors"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/updategroup"
)

// The status shown for a stack that has no per-variable result to list.
const (
	statusNeverChecked = "never-checked"
	statusNoVariables  = "no-variables"
	statusUnreadable   = "unreadable"
)

const updatesLong = "updates lists, per stack and image version variable, the current version, the version the stack settings\n" +
	"allow it to move to (available), the first step on the way there (next, only when it differs from\n" +
	"available: a stepwise update over major versions or an update.line minor variable moves in steps) and, if a newer major version exists, major_available, which is never\n" +
	"taken automatically. The settings that count are update.ceiling and update.tags; a stack without settings\n" +
	"is listed too. update.tags is optional: without a filter only complete MAJOR.MINOR.PATCH tags with the\n" +
	"prefix, variant and build marker of the current tag are candidates, never a pre-release or a moving tag\n" +
	"such as 'latest' or '2'; a filter narrows that further and is not anchored, so write ^ and $ yourself (see\n" +
	"qhost help stack-settings). Statuses: current, update, not-comparable (the current tag cannot be\n" +
	"ordered, for example 'latest') and error (the registry could not be asked); the error column says why.\n" +
	"A variable that is the tag of several images lists one row, with those images in the images column, and\n" +
	"only offers versions all those images have; if the registry cannot be asked for one of them, the row shows\n" +
	"that image and its error. Images with another current value are listed in separate rows.\n" +
	"The variables of an update group (update.groups in the stack settings) with the same result share one row: the\n" +
	"variable column lists them joined by commas and the group column names the group; a version is only offered\n" +
	"when every image of the group has it.\n\n" +
	"Several stacks may be named, if they are all in one engine; the result lists them in the order given.\n\n" +
	"The window column shows the result of the last maintenance window for the stack: updated, nothing-to-do, skipped or\n" +
	"deferred, with its time, for a skip the reason and how many windows in a row ended skipped; it is empty until a window\n" +
	"gave the stack a result.\n\n" +
	"Without --refresh the result of the last check is shown with its time; a stack never checked says so.\n" +
	"Right after the first successful run of a stack with nothing stored, the service checks it once on its\n" +
	"own; that check only stores the result, updates nothing and sends no notice.\n" +
	"With --refresh the service asks the registries now and stores the result. Nothing in any stack, in the\n" +
	"repository or in a deployment is changed. A private registry needs a stored login (see qhost help\n" +
	"credentials); without one it is asked anonymously. It all runs without sudo for an administrator in\n" +
	"the group qhost. Without root the registries are asked for a stack at most every 5 minutes and GitHub at\n" +
	"most every 15 minutes: within that time the stored result is shown, with the row marked cached and its\n" +
	"checked time, or the stored release notes with their fetched time. root, and a user whose grant for\n" +
	"update.check covers the named stack, are not held back (see qhost help grants).\n\n" +
	"With --changelog the release notes between the current and the available version are shown instead of\n" +
	"the version table, followed by those above the ceiling up to major_available, marked kind major;\n" +
	"--major shows only the latter (see qhost stack changelog).\n\n" +
	"With --suggest and one stack the command shows, per image version variable, the tag filter derived from the\n" +
	"running version (prefix and ending fixed, the version as MAJOR.MINOR.PATCH) with a sentence on what it\n" +
	"allows, the registry tags that pass it (newest first, at most 20), the version qhost would choose with it\n" +
	"and the GitHub repository the image label org.opencontainers.image.source names, which can be set as\n" +
	"update.changelog. --var limits it to one variable; --filter previews a regular expression of your own,\n" +
	"at most 512 bytes, instead; it is applied to every variable shown. The registry is asked now, with the\n" +
	"login and limits of --refresh, but nothing is stored or changed, so it runs without sudo like the listing."

func newUpdatesCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var refresh, withChangelog, major bool
	var engine string
	var sg suggestFlags
	cmd := &cobra.Command{
		Use:   "updates [stack]... [--refresh] [--changelog [--major]] | --suggest <stack> [--var <VAR>] [--filter <regex>]",
		Short: "Show the current and the available image versions of the stacks",
		Long:  updatesLong,
		Args:  cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
			if err := checkSuggestUsage(sg, refresh, withChangelog, args); err != nil {
				return err
			}
			if major && !withChangelog {
				return usageFailure("--major needs --changelog", "Run 'qhost stack updates --changelog --major'.")
			}
			a := control.UpdatesArgs{Refresh: refresh, Changelog: withChangelog, Major: major}
			stacks := args
			if len(args) > 0 {
				if err := routeStacks(c, state, engine, args...); err != nil {
					return err
				}
			} else {
				if err := routeInstance(c, engine); err != nil {
					return err
				}
				stacks = []string{""} // the whole engine in one call
			}
			limit := client.CallTimeout
			if refresh {
				limit = control.UpdatesRefreshTimeout + client.CallTimeout
			}
			if withChangelog {
				limit += control.ChangelogTimeout
			}
			if sg.suggest {
				return runSuggest(c, program, state, args[0], sg)
			}
			res, err := listUpdates(c, state, limit, a, stacks)
			if err != nil {
				return err
			}
			if withChangelog {
				return encodeChangelogs(c.OutOrStdout(), program.Format(), changelogsOfUpdates(res))
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Collection{Columns: updateColumns, Rows: updateRows(res)})
		},
	}
	cmd.Flags().BoolVar(&refresh, "refresh", false, "ask the registries now and store the result")
	cmd.Flags().BoolVar(&major, "major", false, "with --changelog: only the release notes above the ceiling, up to the newest major version")
	cmd.Flags().BoolVar(&withChangelog, "changelog", false, "show the release notes of the available updates instead of the version table")
	addSuggestFlags(cmd, &sg)
	addEngineFlag(cmd, &engine, optionalStackEngineUsage, stackEngineNote+" "+wholeEngineNote)
	return cmd
}

// listUpdates asks the service once per named stack, as it lists one stack or all, and joins the lists.
func listUpdates(c *cobra.Command, state *notRunning, limit time.Duration, a control.UpdatesArgs, stacks []string) (control.UpdatesResult, error) {
	var res control.UpdatesResult
	for _, s := range stacks {
		var one control.UpdatesResult
		a.Stack = s
		if err := callFor(c.Context(), limit, targetOf(c.Context()).endpoint(), control.UpdatesListCommand, a, &one); err != nil {
			if errors.Is(err, client.ErrNotRunning) {
				state.seen = true
			}
			return res, targetFailure(c.Context(), err)
		}
		res.Stacks = append(res.Stacks, one.Stacks...)
		res.NotChecked = append(res.NotChecked, one.NotChecked...)
	}
	return res, nil
}

var updateColumns = []string{"stack", "update", "variable", "current", "available", "next", "major_available", "status", "checked", "cached", "error", "images", "window", "group", "origin"}

func updateRows(res control.UpdatesResult) []output.Row {
	var rows []output.Row
	for _, s := range res.Stacks {
		base := output.Row{"stack": s.Name, "update": s.Update}
		if text := windowText(s.Window); text != "" {
			base["window"] = text
		}
		if !s.Checked.IsZero() {
			base["checked"] = s.Checked.UTC().Format(time.RFC3339)
		}
		if s.Cached {
			base["cached"] = true
		}
		only := func(status, text string) {
			row := output.Row{"stack": s.Name, "update": s.Update, "status": status, "error": text}
			if w, ok := base["window"]; ok {
				row["window"] = w
			}
			rows = append(rows, row)
		}
		switch {
		case s.Error != "":
			only(statusUnreadable, s.Error)
		case s.Checked.IsZero():
			only(statusNeverChecked, "")
		case len(s.Items) == 0:
			base["status"] = statusNoVariables
			rows = append(rows, base)
		}
		for _, it := range updategroup.Groups(updategroup.Merge(s.Items)) {
			row := output.Row{}
			for k, v := range base {
				row[k] = v
			}
			row["variable"], row["current"], row["available"] = it.Variable, it.Current, it.Selected
			row["next"] = it.Next
			row["major_available"], row["status"], row["error"] = it.MajorAvailable, it.Status, it.Error
			row["images"] = strings.Join(it.Images, ",")
			if it.Group != "" {
				row["group"] = it.Group
			}
			row["origin"] = it.Origin
			rows = append(rows, row)
		}
	}
	return rows
}
