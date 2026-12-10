package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// settingsLong is the description of the show command.
const settingsLong = "settings shows the settings of the stack with every default written out. The service keeps them in\n" +
	"the stacks repository and changes them only on request, from the TUI or with 'qhost stack settings\n" +
	"set' and 'remove'; they are not edited by hand. --output json gives the object 'qhost stack\n" +
	"settings set' takes as its settings member.\n" +
	"For a human format it also shows backup_source (configured, default, off-stack, off-host or none) and\n" +
	"backup_saves, what the backup saves and keeps.\n\n"

const settingsFields = "The settings are one object with these members, each optional except version:\n\n" +
	"  version: 1\n" +
	"  compose.files: the compose files in merge order, relative to the stack folder\n" +
	"  update.mode: automatic or manual (manual); update.trigger: window, interval or webhook (window);\n" +
	"  update.interval: seconds from 30 to 86400 between two registry queries (60), only with update.trigger: interval;\n" +
	"  update.ceiling: patch, minor or major (minor);\n" +
	"  update.major: direct or stepwise (stepwise); update.observe: minutes, 0 off, at most 1440 (60); update.tags: image version variable to a regular\n" +
	"  expression its tags must match; update.changelog: image version variable to a GitHub repository;\n" +
	"  update.line: image version variable to its release line, major (default) or minor;\n" +
	"  update.groups: group name to a list of two or more image version variables that carry one version together;\n" +
	"  update.promote_source: the stack whose versions 'qhost stack promote <stack>' takes over\n" +
	"  backup.paths, backup.volumes, backup.command: data folders of the stack (data/ and mounted folders that are no configuration)\n" +
	"  or paths below them, named volumes\n" +
	"  and an argument vector; backup.retention.keep and backup.retention.max_age_days (keep 7,\n" +
	"  3 for the default backup); backup.enabled: false switches the automatic backups of the stack off (true);\n" +
	"  backup.database: none, command or stop (none), what the regular backup does for a database qhost does not know:\n" +
	"  command runs backup.command while the stack runs, stop stops the stack for the time of a local copy of its data\n" +
	"  check.containers: true or false (true); check.http.url or check.http.service with check.http.port,\n" +
	"  check.http.path (/) and check.http.scheme (http, or https without checking the certificate), check.http.status (200),\n" +
	"  check.http.ready_within: how long a run waits after the start for the stack to be ready, 1s to 60m (5m);\n" +
	"  check.http.request_timeout: the time of one request, 1s to ready_within (10s);\n" +
	"  check.http.contains and check.http.excludes: a text the first 64 KiB of the response must or must not contain\n" +
	"  promote.compare_images: true or false (false), a promotion refuses unless the images are those the source runs\n\n" +
	"A stack without settings is deployed but never updated."

func newSettingsCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var showEngine, setEngine, removeEngine string
	show := &cobra.Command{
		Use:   "settings <stack>",
		Short: "Show, replace or remove the settings of a stack: update, backup, check and compose files",
		Long:  settingsLong + settingsFields,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageFailure("settings takes exactly one stack", "Run 'qhost stack settings <stack>'; 'qhost stack list' names the stacks.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			if err := routeStacks(c, state, showEngine, args[0]); err != nil {
				return err
			}
			var res control.StackSettingsResult
			if err := credentialCall(c, state, control.StackSettingsGetCommand, control.StackSettingsArgs{Stack: args[0]}, &res); err != nil {
				return err
			}
			fields := settingsHead(program.Format(), res)
			if res.Settings != nil {
				fields = append(fields, settingsOutput(program.Format(), *res.Settings)...)
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: fields})
		},
	}
	var file string
	set := &cobra.Command{
		Use:   "set <stack> --file <path>",
		Short: "Replace the settings of a stack",
		Long: "set replaces all settings of the stack with the object read from --file, as YAML or JSON; '-' reads\n" +
			"standard input. A member left out takes its default, so give the whole object, for example the\n" +
			"settings member of 'qhost stack settings <stack> --output json' with the changes made. The service\n" +
			"checks the settings against the stack, commits them to the stacks repository, pushes the commit and\n" +
			"moves the working copy to it; the deploy key needs write access to the branch. It waits until no run\n" +
			"is active. Settings that do not fit change nothing, and settings equal to the present ones commit\n" +
			"nothing (changed false). An HTTP check whose target the stack does not meet yet and an entry for a variable no image uses are saved with a warning (also in the JSON output as warnings); to rename a version\n" +
			"variable, add the entry for the new one, commit the compose files and .env, then remove the old entry." + settingsObserveHelp + "\n\n" + settingsFields,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageFailure("settings set takes exactly one stack", "Run 'qhost stack settings set <stack> --file <path>'.")
			}
			if file == "" {
				return usageFailure("settings set needs --file", "Run 'qhost stack settings set <stack> --file <path>', or --file - to read standard input.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			s, err := readSettingsFile(file)
			if err != nil {
				return err
			}
			if err := routeStacks(c, state, setEngine, args[0]); err != nil {
				return err
			}
			var res control.StackSettingsSetResult
			if err := remoteCall(c, state, control.StackSettingsTimeout, control.StackSettingsSetCommand,
				control.StackSettingsSetArgs{Stack: args[0], Settings: s}, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: settingsSetFields(c, program.Format(), res)})
		},
	}
	remove := &cobra.Command{
		Use:   "remove <stack>",
		Short: "Remove the settings of a stack, so it is only deployed",
		Long: "remove deletes the settings of the stack: the service commits the removal of its settings file to the\n" +
			"stacks repository, pushes the commit and moves the working copy to it; the deploy key needs write\n" +
			"access to the branch. It waits until no run is active. Afterwards the stack is deployed but never\n" +
			"updated, and its backup, check and compose settings are gone with the rest. A stack without\n" +
			"settings is reported and nothing is committed.",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageFailure("settings remove takes exactly one stack", "Run 'qhost stack settings remove <stack>'; 'qhost stack list' names the stacks.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			if err := routeStacks(c, state, removeEngine, args[0]); err != nil {
				return err
			}
			var res control.StackSettingsRemoveResult
			if err := remoteCall(c, state, control.StackSettingsTimeout, control.StackSettingsRemoveCommand,
				control.StackSettingsArgs{Stack: args[0]}, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
				{Name: "stack", Value: res.Stack}, {Name: "removed", Value: true}, {Name: "commit", Value: res.Commit}}})
		},
	}
	set.Flags().StringVar(&file, "file", "", "the settings as YAML or JSON; - reads standard input")
	addEngineFlag(show, &showEngine, stackEngineUsage, stackEngineNote)
	addEngineFlag(set, &setEngine, stackEngineUsage, stackEngineNote)
	addEngineFlag(remove, &removeEngine, stackEngineUsage, stackEngineNote)
	show.AddCommand(set, remove)
	return show
}

// readSettingsFile reads the settings object from path, or from standard input for "-". The file is YAML or
// JSON; an unknown member, a repeated key or a second document is a usage error. The service checks the
// values.
func readSettingsFile(path string) (control.StackSettings, error) {
	var in io.Reader
	if path == "-" {
		in = stdinStream()
	} else {
		f, err := os.Open(path)
		if err != nil {
			return control.StackSettings{}, &cli.Failure{Code: output.CodeNotFound, Message: "cannot read the settings file",
				NextStep: "Check the path given with --file.", Cause: err}
		}
		defer f.Close()
		in = f
	}
	data, err := io.ReadAll(io.LimitReader(in, stacks.MaxFileSize+1))
	if err != nil {
		return control.StackSettings{}, &cli.Failure{Code: output.CodeRuntime, Message: "cannot read the settings",
			NextStep: "Check the file given with --file and run the command again.", Cause: err}
	}
	invalid := func(why string) error {
		return usageFailure("the settings are not valid: "+why,
			"Give one object as YAML or JSON with the members 'qhost stack settings --help' lists.")
	}
	if len(data) > stacks.MaxFileSize {
		return control.StackSettings{}, invalid(fmt.Sprintf("larger than %d bytes", stacks.MaxFileSize))
	}
	var doc any
	dec := yaml.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return control.StackSettings{}, invalid("the input is empty")
		}
		return control.StackSettings{}, invalid(strings.TrimPrefix(err.Error(), "yaml: "))
	}
	if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
		return control.StackSettings{}, invalid("only one document is allowed")
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return control.StackSettings{}, invalid(err.Error())
	}
	var s control.StackSettings
	jd := json.NewDecoder(bytes.NewReader(raw))
	jd.DisallowUnknownFields()
	if err := jd.Decode(&s); err != nil {
		return control.StackSettings{}, invalid(strings.TrimPrefix(err.Error(), "json: "))
	}
	return s, nil
}

// settingsOutput lists the settings as one structured field for JSON and TOON, and as one scalar field per
// setting, named by its path, for the text formats.
func settingsOutput(format output.Format, s control.StackSettings) []output.Field {
	if format == output.FormatJSON || format == output.FormatTOON {
		return []output.Field{{Name: "settings", Value: structured(format, s)}}
	}
	fields := []output.Field{{Name: "version", Value: s.Version}}
	add := func(name string, v any) { fields = append(fields, output.Field{Name: name, Value: v}) }
	list := func(v []string) string { return strings.Join(v, ",") }
	byKey := func(prefix string, m map[string]string) {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			add(prefix+"."+k, m[k])
		}
	}
	if c := s.Compose; c != nil {
		add("compose.files", list(c.Files))
	}
	if u := s.Update; u != nil {
		updateOutput(u, add, byKey)
	}
	if b := s.Backup; b != nil {
		backupOutput(b, add, list)
	}
	if ch := s.Check; ch != nil {
		checkOutput(ch, add)
	}
	return fields
}

// checkOutput adds the check settings to the text form of the settings.
func checkOutput(ch *control.StackCheckSettings, add func(string, any)) {
	if ch.Containers != nil {
		add("check.containers", *ch.Containers)
	}
	if h := ch.HTTP; h != nil {
		if h.Service != "" {
			add("check.http.service", h.Service)
			add("check.http.port", h.Port)
			add("check.http.path", h.Path)
			add("check.http.scheme", h.Scheme)
		} else {
			add("check.http.url", h.URL)
		}
		add("check.http.status", h.Status)
		add("check.http.ready_within", h.ReadyWithin)
		add("check.http.request_timeout", h.RequestTimeout)
		if h.Contains != "" {
			add("check.http.contains", h.Contains)
		}
		if h.Excludes != "" {
			add("check.http.excludes", h.Excludes)
		}
	}
}

// backupOutput adds the backup settings to the text form of the settings.
func backupOutput(b *control.StackBackupSettings, add func(string, any), list func([]string) string) {
	if b.Enabled != nil {
		add("backup.enabled", *b.Enabled)
	}
	add("backup.paths", list(b.Paths))
	add("backup.volumes", list(b.Volumes))
	if len(b.Command) > 0 {
		cmd, _ := json.Marshal(b.Command)
		add("backup.command", string(cmd))
	}
	if b.Database != "" {
		add("backup.database", b.Database)
	}
	if r := b.Retention; r != nil {
		if r.Keep > 0 {
			add("backup.retention.keep", r.Keep)
		}
		if r.MaxAgeDays > 0 {
			add("backup.retention.max_age_days", r.MaxAgeDays)
		}
	}
}

// updateOutput adds the update settings to the text form of the settings.
func updateOutput(u *control.StackUpdateSettings, add func(string, any), byKey func(string, map[string]string)) {
	add("update.mode", u.Mode)
	if u.Trigger != "" {
		add("update.trigger", u.Trigger)
	}
	if u.Interval != nil {
		add("update.interval", *u.Interval)
	}
	add("update.ceiling", u.Ceiling)
	add("update.major", u.Major)
	if u.Observe != nil {
		add("update.observe", *u.Observe)
	}
	if u.RunLimit != "" {
		add("update.run_limit", u.RunLimit)
	}
	byKey("update.tags", u.Tags)
	byKey("update.changelog", u.Changelog)
	byKey("update.line", u.Line)
	byKey("update.groups", groupTexts(u.Groups))
	if u.PromoteSource != "" {
		add("update.promote_source", u.PromoteSource)
	}
}

// groupTexts shows each group as its variables joined by commas.
func groupTexts(groups map[string][]string) map[string]string {
	out := make(map[string]string, len(groups))
	for k, v := range groups {
		out[k] = strings.Join(v, ",")
	}
	return out
}
