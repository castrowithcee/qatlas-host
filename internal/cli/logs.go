package cli

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/host/hostlogs"
)

// logsEuid and logsReader are replaced by tests: who runs the command and where the journal comes from.
var (
	logsEuid   = os.Geteuid
	logsReader = hostlogs.Reader{}
)

const maxLogsPageSize = 1000

const logsLong = "logs reads the system log (the journal) of the host. It changes nothing and reads only the journal, with limits\n" +
	"for the period and the number of entries (the newest 5000 are kept). It needs root, because the journal of\n" +
	"other accounts and of the system is not readable otherwise; run it with sudo. It reads the journal itself and\n" +
	"never asks the host service, which never reads it.\n\n" +
	"Without --full it shows a summary of the errors and warnings of the period: one line per service with the\n" +
	"number of errors and warnings, the first and the last time, and an example message. Known patterns, such as\n" +
	"memory that ran out, a full disk, a service that failed or a program that crashed, are explained in plain\n" +
	"words. When more entries exist than were read, the counts are a lower bound and the text says so.\n\n" +
	"--full shows the entries themselves, newest first, page by page. --service shows one service (the unit, with\n" +
	"or without .service). --level shows entries of at least that severity: error, warning, notice, info or debug.\n" +
	"--text shows entries whose message or service contains the text, ignoring case. --page and --page-size choose\n" +
	"the page (from 1; 50 entries by default, at most 1000). The summary takes only --since and --until.\n\n" +
	"--since and --until take a duration back from now (90s, 15m, 2h) or a time (2026-01-02T15:04:05Z). Without\n" +
	"--since the period is the last 24 hours. With --output json the summary has the fields since, until,\n" +
	"truncated, errors, warnings and groups; with --full the page has entries, page, pages, size, total and\n" +
	"truncated. Texts of explanations are given in English and German."

// logsLevels maps the names of --level to the highest priority number shown.
var logsLevels = map[string]int{"error": hostlogs.PriorityErr, "warning": hostlogs.PriorityWarning,
	"notice": hostlogs.PriorityNotice, "info": hostlogs.PriorityInfo, "debug": hostlogs.PriorityDebug}

type logsOptions struct {
	since, until, service, level, text string
	full                               bool
	page, size                         int
}

func newLogsCommand(program *cobracli.Program) *cobra.Command {
	var o logsOptions
	cmd := &cobra.Command{
		Use:   "logs [--full] [--since <time>] [--until <time>] [--service <unit>] [--level <level>] [--text <text>] [--page <n>] [--page-size <n>]",
		Short: "Read the system log of the host: a summary of errors and warnings, or all entries with filters",
		Long:  logsLong,
		Args:  cobra.NoArgs,
		RunE:  func(c *cobra.Command, _ []string) error { return runLogs(c, program.Format(), o) },
	}
	f := cmd.Flags()
	f.BoolVar(&o.full, "full", false, "show the entries instead of the summary")
	f.StringVar(&o.since, "since", "", "start of the period: a duration back from now or an RFC 3339 time (default: 24h)")
	f.StringVar(&o.until, "until", "", "end of the period: a duration back from now or an RFC 3339 time (default: now)")
	f.StringVar(&o.service, "service", "", "with --full: only this service, such as sshd.service or sshd")
	f.StringVar(&o.level, "level", "", "with --full: only entries of at least this severity: error, warning, notice, info or debug")
	f.StringVar(&o.text, "text", "", "with --full: only entries whose message or service contains this text")
	f.IntVar(&o.page, "page", 1, "with --full: the page, from 1")
	f.IntVar(&o.size, "page-size", 50, "with --full: entries per page")
	return cmd
}

func runLogs(c *cobra.Command, format output.Format, o logsOptions) error {
	if logsEuid() != 0 {
		return &cli.Failure{Code: output.CodePermission, Message: "reading the system log needs root; run with sudo",
			NextStep: "Run the same command with sudo, for example: sudo qhost logs"}
	}
	now := time.Now()
	q, err := logsQuery(o.since, o.until, now)
	if err != nil {
		return err
	}
	if !o.full {
		for _, f := range []string{"service", "level", "text", "page", "page-size"} {
			if c.Flags().Changed(f) {
				return usageFailure("--"+f+" needs --full", "Add --full to see the entries, or drop --"+f+" for the summary.")
			}
		}
		return logsSummary(c, format, q, now)
	}
	maxPrio, ok := logsLevels[o.level]
	if o.level != "" && !ok {
		return usageFailure("--level must be error, warning, notice, info or debug", "Fix the value and run the command again.")
	}
	if o.page < 1 || o.size < 1 || o.size > maxLogsPageSize {
		return usageFailure(fmt.Sprintf("--page must be at least 1 and --page-size between 1 and %d", maxLogsPageSize),
			"Fix the values and run the command again.")
	}
	q.MaxPriority = maxPrio
	return logsFull(c, format, q, hostlogs.Filter{Service: o.service, Text: o.text}, o.page, o.size)
}

func logsQuery(since, until string, now time.Time) (hostlogs.Query, error) {
	from, err := parseLogTime("--since", since, now)
	if err != nil {
		return hostlogs.Query{}, err
	}
	to, err := parseLogTime("--until", until, now)
	if err != nil {
		return hostlogs.Query{}, err
	}
	if from.IsZero() {
		from = now.Add(-hostlogs.DefaultWindow)
	}
	if !to.IsZero() && !to.After(from) {
		return hostlogs.Query{}, usageFailure("--until must be later than --since", "Fix the period and run the command again.")
	}
	return hostlogs.Query{Since: from, Until: to}, nil
}

func logsSummary(c *cobra.Command, format output.Format, q hostlogs.Query, now time.Time) error {
	q.MaxPriority = hostlogs.PriorityWarning // so that entries of a lower severity do not fill the limit
	res, err := logsReader.Read(c.Context(), q)
	if err != nil {
		return logsReadFailure(err)
	}
	until := q.Until
	if until.IsZero() {
		until = now
	}
	s := hostlogs.Summarize(res, q.Since, until)
	w := c.OutOrStdout()
	if structuredFormat(format) {
		return output.Encode(w, format, output.Object{Fields: []output.Field{
			{Name: "since", Value: s.Since.UTC().Format(time.RFC3339)}, {Name: "until", Value: s.Until.UTC().Format(time.RFC3339)},
			{Name: "truncated", Value: s.Truncated}, {Name: "errors", Value: s.Errors}, {Name: "warnings", Value: s.Warnings},
			{Name: "groups", Value: structured(format, s.Groups)}}})
	}
	rows := make([]output.Row, 0, len(s.Groups))
	for _, g := range s.Groups {
		var meaning []string
		for _, e := range g.Explanations {
			meaning = append(meaning, e.Title.In("en"))
		}
		rows = append(rows, output.Row{"service": g.Service, "errors": g.Errors, "warnings": g.Warnings,
			"first": g.First.UTC().Format(time.RFC3339), "last": g.Last.UTC().Format(time.RFC3339),
			"meaning": strings.Join(meaning, "; "), "example": g.Example.Message})
	}
	if format == output.FormatTable {
		fmt.Fprintf(w, "Errors: %d, warnings: %d, from %s to %s.\n", s.Errors, s.Warnings, s.Since.UTC().Format(time.RFC3339), s.Until.UTC().Format(time.RFC3339))
		if s.Truncated {
			fmt.Fprintln(w, "More entries exist than were read, so the counts are a lower bound. Narrow the period with --since to see all of them.")
		}
	}
	if len(rows) > 0 {
		cols := []string{"service", "errors", "warnings", "first", "last", "meaning", "example"}
		if err := output.Encode(w, format, output.Collection{Columns: cols, Rows: rows}); err != nil {
			return err
		}
	}
	if format != output.FormatTable {
		return nil
	}
	if len(rows) == 0 {
		fmt.Fprintln(w, "Nothing to report: the log holds no errors or warnings in this period.")
		return nil
	}
	fmt.Fprintln(w, "\nWhat it means:")
	for _, g := range s.Groups {
		for _, e := range g.Explanations {
			fmt.Fprintf(w, "\n%s (%s)\n%s\n", e.Title.In("en"), g.Service, e.Text.In("en"))
		}
	}
	fmt.Fprintln(w, "\nSee the entries of one service with: sudo qhost logs --full --service <service>")
	return nil
}

func logsFull(c *cobra.Command, format output.Format, q hostlogs.Query, f hostlogs.Filter, page, size int) error {
	res, err := logsReader.Read(c.Context(), q)
	if err != nil {
		return logsReadFailure(err)
	}
	p := hostlogs.Paginate(f.Apply(res.Entries), page, size)
	w := c.OutOrStdout()
	if structuredFormat(format) {
		return output.Encode(w, format, output.Object{Fields: []output.Field{
			{Name: "entries", Value: structured(format, p.Entries)}, {Name: "page", Value: p.Page}, {Name: "pages", Value: p.Pages},
			{Name: "size", Value: p.Size}, {Name: "total", Value: p.Total}, {Name: "truncated", Value: res.Truncated}}})
	}
	if len(p.Entries) > 0 {
		rows := make([]output.Row, 0, len(p.Entries))
		for _, e := range p.Entries {
			rows = append(rows, output.Row{"time": e.Time.UTC().Format(time.RFC3339), "level": e.Level(), "service": e.Service, "message": e.Message})
		}
		if err := output.Encode(w, format, output.Collection{Columns: []string{"time", "level", "service", "message"}, Rows: rows}); err != nil {
			return err
		}
	}
	if format == output.FormatTable {
		if p.Total == 0 {
			fmt.Fprintln(w, "No entries match.")
		} else {
			fmt.Fprintf(w, "Page %d of %d, %d entries match.\n", p.Page, p.Pages, p.Total)
		}
		if res.Truncated {
			fmt.Fprintln(w, "More entries exist than were read; narrow the period with --since to see older ones.")
		}
	}
	return nil
}

func logsReadFailure(err error) error {
	return &cli.Failure{Code: output.CodeRuntime, Message: "cannot read the system log: " + err.Error(),
		NextStep: "Check that journalctl works for root, then run the command again."}
}
