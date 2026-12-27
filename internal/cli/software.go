package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/toolrelease"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// softwareEnv is what list and show read: the recipes of this build, the package manager and the state file.
// Production code never changes it; tests replace it so that no real host is read.
var softwareEnv = softwareEnvironment{recipes: recipes.Default, collections: recipes.Collections, pkg: pkgmgr.SystemEnv, readState: readRecipeStateFile}

type softwareEnvironment struct {
	recipes     func() *recipe.Registry
	collections func() *recipe.Collections
	pkg         func() pkgmgr.Env
	readState   func() (recipe.State, error)
}

// hostRecipes are the recipes with the package names of this host.
func (e softwareEnvironment) hostRecipes() *recipe.Registry {
	return e.recipes().For(pkgmgr.BackendName(e.pkg()))
}

// readRecipeStateFile reads the state file without creating it: a host without a recipe has none.
func readRecipeStateFile() (recipe.State, error) { return recipe.ReadState() }

type softwareReader struct{ env pkgmgr.Env }

func (r softwareReader) Installed(ctx context.Context, names []string) (map[string]string, error) {
	return pkgmgr.Installed(ctx, r.env, names)
}

func (r softwareReader) Release(ctx context.Context, rel recipe.Release, user string) (recipe.ReleaseFound, error) {
	return toolrelease.Find(ctx, r.env.FS, rel, user), nil
}

func init() {
	tools.Register("software.list", func(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
		if err := hostEnv.requireAdmin(); err != nil {
			return nil, err
		}
		r, err := softwareList(ctx, output.FormatJSON)
		return encodeResult(r, err)
	})
	tools.Register("software.show", func(ctx context.Context, args json.RawMessage) (json.RawMessage, error) {
		var a struct{ Name string }
		if err := parseArgs(args, &a); err != nil {
			return nil, err
		}
		if err := hostEnv.requireAdmin(); err != nil {
			return nil, err
		}
		r, err := softwareShow(ctx, output.FormatJSON, a.Name)
		return encodeResult(r, err)
	})
}

func newSoftwareCommand(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "software",
		Short: "List, install, set up, remove and take over the tools of the recipes",
		Long: "A recipe installs and sets up one tool from fixed steps: packages or the signed release of the tool, files from a\n" +
			"template, a service and a check. The commands list, show and bans read the host live and change nothing; install,\n" +
			"configure, correct, remove, take-over, switch and unban change it as root. Each shows the sentence and the exact\n" +
			"commands first and changes nothing without --confirm (exit code 2), and each is a journal entry that\n" +
			"'sudo qhost host undo' takes back. install installs only what is missing, configure writes the files again with new\n" +
			"settings, correct brings a tool that is installed already to what this release of qhost sets up, with its stored\n" +
			"settings, remove removes only what qhost installed, and take-over only records that qhost leads a tool that is\n" +
			"already there. A file of a recipe changed by hand is never overwritten or removed\n" +
			"silently: install, configure, correct, remove and switch refuse, show the file and its difference, and go on only with\n" +
			"--replace-changed=<version>:<path> for exactly the content shown.\n" +
			"switch replaces the reverse proxy that qhost leads (Traefik or Caddy) by the other recipe: it stops and\n" +
			"removes the old proxy, because both need the ports 80 and 443, starts the new one with a file for every route and keeps\n" +
			"the list of routes, the networks of your apps and the data of both proxies. A tool that is there stays as it is until you take it over.\n" +
			"install also takes the collection web-host: Docker, the reverse proxy of proxy=<traefik|caddy> and fail2ban in this order, each as its\n" +
			"own change and journal entry, so if one stops, the finished ones stay. A secret setting is never an\n" +
			"argument: install, configure and take-over read it with --secrets-stdin as a JSON object on standard\n" +
			"input and hand it to the vault of the host service first. Only root and the administrators of the group qhost may use these\n" +
			"commands. See 'qhost help software-recipes'.",
		PersistentPreRunE: func(_ *cobra.Command, _ []string) error { return hostEnv.requireAdmin() },
		RunE:              func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	cmd.AddCommand(newSoftwareListCommand(program), newSoftwareShowCommand(program), newSoftwareBansCommand(program, state),
		newSoftwareUnbanCommand(program, secrets),
		newSoftwareChangeCommand(program, state, secrets, "install", hostchange.ActionRecipeInstall, true,
			"Install the tool of a recipe, or a collection such as web-host, and set it up (needs root)"),
		newSoftwareChangeCommand(program, state, secrets, "configure", hostchange.ActionRecipeConfigure, true,
			"Change the settings of a tool that qhost leads (needs root)"),
		newSoftwareCorrectCommand(program, state, secrets), newSoftwareAsUserCommand(),
		newSoftwareChangeCommand(program, state, secrets, "remove", hostchange.ActionRecipeRemove, false,
			"Remove a tool that qhost leads (needs root)"),
		newSoftwareChangeCommand(program, state, secrets, "take-over", hostchange.ActionRecipeTakeOver, true,
			"Hand a tool that is already there to qhost (needs root)"),
		newSoftwareChangeCommand(program, state, secrets, "switch", hostchange.ActionProxySwitch, false,
			"Replace the reverse proxy (Traefik or Caddy) by the other one and keep all routes (needs root)"))
	return cmd
}

func newSoftwareListCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the recipes with what is on this host (reads only)",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			result, err := softwareList(c.Context(), program.Format())
			if err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), result)
		},
	}
}

func softwareList(ctx context.Context, f output.Format) (output.Collection, error) {
	reg := softwareEnv.hostRecipes()
	st, err := softwareEnv.readState()
	if err != nil {
		return output.Collection{}, hostError("software list", err)
	}
	result := output.Collection{Columns: []string{"name", "title", "status", "correction", "versions", "summary"}}
	if f != output.FormatTable { // there show has the details, so that the lines stay short
		result.Columns = append(result.Columns, "correction_changes", "correction_restarts", "correction_unread")
	}
	for _, name := range reg.Names() {
		rec, _ := reg.Get(name)
		d, err := recipe.Detect(ctx, softwareReader{softwareEnv.pkg()}, rec, st)
		if err != nil {
			return output.Collection{}, hostError("software list", err)
		}
		row := output.Row{"name": name, "title": rec.Title.EN, "status": string(d.Status),
			"versions": listValueSep(f, versionList(d), ", "), "summary": rec.Summary.EN}
		for _, field := range correctionFields(f, rec.Pending(d, st, softwareEnv.pkg())) {
			row[field.Name] = field.Value
		}
		result.Rows = append(result.Rows, row)
	}
	return result, nil
}

func versionList(d recipe.Detection) []string {
	out := make([]string, 0, len(d.Versions))
	for pkg, ver := range d.Versions {
		line := pkg + " " + ver
		if min, old := d.TooOld[pkg]; old {
			line += " (too old: needs " + min + " or newer)"
		}
		out = append(out, line)
	}
	slices.Sort(out)
	return out
}

func noticeList(d recipe.Detection) []string {
	out := make([]string, 0, len(d.Notices))
	for _, n := range d.Notices {
		out = append(out, n.EN)
	}
	return out
}

func newSoftwareShowCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "show <recipe>",
		Short: "Show one recipe, its settings and what is on this host (reads only)",
		Args:  exactlyOne("recipe name"),
		RunE: func(c *cobra.Command, args []string) error {
			result, err := softwareShow(c.Context(), program.Format(), args[0])
			if err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), result)
		},
	}
}

func softwareShow(ctx context.Context, f output.Format, name string) (output.Object, error) {
	reg := softwareEnv.hostRecipes()
	rec, ok := reg.Get(name)
	if !ok {
		return output.Object{}, usageFailure(reg.Unknown(name).Error(), "Run 'qhost software list' for the recipes.")
	}
	st, err := softwareEnv.readState()
	if err != nil {
		return output.Object{}, hostError("software show", err)
	}
	be := pkgmgr.BackendName(softwareEnv.pkg())
	d, err := recipe.Detect(ctx, softwareReader{softwareEnv.pkg()}, rec, st)
	if err != nil {
		return output.Object{}, hostError("software show", err)
	}
	origin, settings := "", map[string]string(nil)
	if d.Entry != nil {
		origin, settings = string(d.Entry.Origin), rec.Stored(d.Entry.Settings)
	}
	fields := []output.Field{
		{Name: "name", Value: rec.Name},
		{Name: "title", Value: rec.Title.EN},
		{Name: "summary", Value: rec.Summary.EN},
		{Name: "status", Value: string(d.Status)},
		{Name: "origin", Value: origin},
		{Name: "stale", Value: d.Stale},
	}
	fields = append(fields, correctionFields(f, rec.Pending(d, st, softwareEnv.pkg()))...)
	return output.Object{Fields: append(fields, []output.Field{
		{Name: "packages", Value: listValue(f, rec.Packages())},
		{Name: "installable", Value: be == "" || rec.InstallableOn(be)},
		{Name: "versions", Value: listValueSep(f, versionList(d), ", ")},
		{Name: "notices", Value: listValueSep(f, noticeList(d), " ")},
		{Name: "files", Value: listValue(f, recipeFiles(rec, be))},
		{Name: "services", Value: listValue(f, rec.Units())},
		{Name: "settings", Value: listValueSep(f, settingLines(rec, settings), "; ")},
	}...)}, nil
}

func recipeFiles(rec recipe.Recipe, backend string) []string {
	if st, ok := rec.Stack(); ok {
		return st.Paths(rec.Name)
	}
	files, _ := rec.Files(backend, map[string]string{})
	var out []string
	for _, f := range files {
		out = append(out, f.Path)
	}
	return out
}

// settingLines describes each setting with its kind and its stored value; a secret never shows a value.
func settingLines(rec recipe.Recipe, stored map[string]string) []string {
	out := []string{}
	for _, s := range rec.Settings {
		line := s.Key + " (" + string(s.Kind) + ")"
		switch v, ok := stored[s.Key]; {
		case s.Secret():
			line += ": secret, kept in the vault"
		case ok:
			line += ": " + v
		case s.Default != "":
			line += ": default " + s.Default
		}
		out = append(out, line)
	}
	return out
}

// newSoftwareChangeCommand is a command that runs one recipe action as 'host apply' does: sentence, commands,
// confirmation and journal. With --secrets-stdin it first hands the secret settings to the host service, which
// stores them in its vault; a failure there stops the action. A secret that is stored stays when the action
// then fails: no state refers to it, the next attempt replaces it, and removing it could take away the value a
// working setup still uses.
func newSoftwareChangeCommand(program *cobracli.Program, state *notRunning, secrets *redact.Redactor, verb, action string, settings bool, short string) *cobra.Command {
	var gate *cobracli.Gate
	var secretsStdin, enableDeploy bool
	var replace []string
	use, args := verb+" <recipe>", exactlyOne("recipe name")
	if settings {
		use = verb + " <recipe> [key=value...] [--secrets-stdin]"
		if verb == "install" {
			use += " [--enable-deploy]"
		}
		args = cobra.MinimumNArgs(1)
	}
	if hostchange.ChangesRecipeFiles(action) {
		use += " [--replace-changed=<version>:<path>]"
	}
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Args:  args,
		RunE: func(c *cobra.Command, args []string) error {
			if col, ok := softwareEnv.collections().Get(args[0]); ok && verb == "install" {
				return installCollection(c, program, col, args[1:], collectionFlags{secretsStdin, enableDeploy, replaceArgs(replace)}, gate)
			}
			secret, err := givenSecrets(verb, settings, secretsStdin, args, secrets)
			if err != nil {
				return err
			}
			change := hostChange{question: recipeQuestions[verb](args[0])}
			if len(secret) > 0 {
				// The values are known to this process alone; a step that needs one reads it from the context.
				c.SetContext(hostchange.WithRecipeSecrets(c.Context(), secret))
				change.before = func() error {
					c.SetContext(withEngine(c.Context(), engineTarget{host: true}))
					a := control.SoftwareSecretsSetArgs{Recipe: args[0], Secrets: secret}
					return vaultCall(c, state, control.SoftwareSecretsSetCommand, a, nil)
				}
			}
			if verb == "install" {
				hintNewerRelease(c.Context(), c.ErrOrStderr())
			}
			change.args = append([]string{action}, changeArgs(args, enableDeploy, replace)...)
			return applyChange(c, program, secrets, clitext.ConsentOf(program, gate), change)
		},
	}
	if settings {
		cmd.Flags().BoolVar(&secretsStdin, "secrets-stdin", false,
			"read the secret settings from standard input as a JSON object of key and value, for the vault of the host service")
	}
	if verb == "install" {
		cmd.Flags().BoolVar(&enableDeploy, "enable-deploy", false,
			"for a container recipe on a host without a deploy service: set it up first and turn the area deploy on, as part of the change")
	}
	if hostchange.ChangesRecipeFiles(action) {
		addReplaceChangedFlag(cmd, &replace)
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

// recipeQuestions are the questions of newSoftwareChangeCommand, by its verb.
var recipeQuestions = map[string]func(recipe string) string{
	"install":   func(r string) string { return "Install the recipe " + r + " on this host?" },
	"configure": func(r string) string { return "Change the settings of " + r + "?" },
	"correct":   func(r string) string { return "Apply the corrections of this release to " + r + "?" },
	"remove":    func(r string) string { return "Remove " + r + " from this host?" },
	"take-over": func(r string) string { return "Let qhost lead " + r + " from now on?" },
	"switch":    func(r string) string { return "Replace the reverse proxy of this host by " + r + "?" },
}

// changeArgs adds the options of the command to the arguments of its change.
func changeArgs(args []string, enableDeploy bool, replace []string) []string {
	if enableDeploy {
		args = append(args, hostchange.OptionEnableDeploy)
	}
	return append(args, replaceArgs(replace)...)
}

// givenSecrets checks root and the arguments of a change and reads the secret settings from standard input when asked.
func givenSecrets(verb string, settings, secretsStdin bool, args []string, secrets *redact.Redactor) (map[string]string, error) {
	if err := requireRoot("software " + verb); err != nil {
		return nil, err
	}
	if err := refuseSecretSettings(args); err != nil {
		return nil, err
	}
	var secret map[string]string
	if secretsStdin {
		var err error
		if secret, err = readSoftwareSecrets(secrets); err != nil {
			return nil, err
		}
	}
	if rec, ok := softwareEnv.recipes().Get(args[0]); ok && settings {
		check := rec.CheckSecrets
		if verb == "install" {
			check = rec.RequireSecrets
		}
		if err := check(secret); err != nil {
			return nil, usageFailure(err.Error(), "Give the secret settings as a JSON object on standard input with --secrets-stdin.")
		}
	}
	return secret, nil
}

// readSoftwareSecrets reads the secret settings as one JSON object from standard input, never from a terminal,
// where they would show, and adds every value to the redactor.
func readSoftwareSecrets(secrets *redact.Redactor) (map[string]string, error) {
	in := stdinStream()
	if f, ok := in.(*os.File); ok && isTerminal(f) {
		return nil, usageFailure("--secrets-stdin reads standard input, which is a terminal",
			`Pipe the secret settings as a JSON object, for example {"key":"value"}, on standard input.`)
	}
	raw, err := readChangeSecret(in)
	if err != nil {
		return nil, err
	}
	defer clear(raw)
	secrets.Add(string(raw))
	fix := `Pipe the secret settings as a JSON object, for example {"key":"value"}, on standard input.`
	dec := json.NewDecoder(bytes.NewReader(raw))
	var out map[string]string
	if err := dec.Decode(&out); err != nil || len(out) == 0 {
		return nil, usageFailure("standard input must hold the secret settings as a JSON object of strings", fix)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, usageFailure("standard input has data after the JSON object", fix)
	}
	for _, v := range out {
		secrets.Add(v)
	}
	return out, nil
}

// refuseSecretSettings stops a key=value for a secret setting before it is echoed anywhere: a secret never is
// an argument.
func refuseSecretSettings(args []string) error {
	rec, ok := softwareEnv.recipes().Get(args[0])
	if !ok {
		return nil
	}
	for _, kv := range args[1:] {
		key, _, _ := strings.Cut(kv, "=")
		for _, s := range rec.Settings {
			if s.Key == key && s.Secret() {
				return usageFailure(fmt.Sprintf("the setting %s is secret and cannot be given as an argument", key),
					"Leave it out and pipe it as a JSON object on standard input with --secrets-stdin.")
			}
		}
	}
	return nil
}
