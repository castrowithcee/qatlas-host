package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// softwareEnv is what list and show read: the recipes of this build, the package manager and the state file.
// Production code never changes it; tests replace it so that no real host is read.
var softwareEnv = softwareEnvironment{recipes: recipes.Default, pkg: pkgmgr.SystemEnv, readState: readRecipeStateFile}

type softwareEnvironment struct {
	recipes   func() *recipe.Registry
	pkg       func() pkgmgr.Env
	readState func() (recipe.State, error)
}

// readRecipeStateFile reads the state file without creating it: a host without a recipe has none.
func readRecipeStateFile() (recipe.State, error) {
	data, err := os.ReadFile(recipe.StatePath)
	if errors.Is(err, fs.ErrNotExist) {
		return recipe.NewState(), nil
	}
	if err != nil {
		return recipe.State{}, err
	}
	return recipe.ParseState(data)
}

type softwareReader struct{ env pkgmgr.Env }

func (r softwareReader) Installed(ctx context.Context, names []string) (map[string]string, error) {
	return pkgmgr.Installed(ctx, r.env, names)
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

func newSoftwareCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "software",
		Short: "List, install, set up, remove and take over the tools of the recipes",
		Long: "A recipe installs and sets up one tool from fixed steps: packages, files from a template, a service and a\n" +
			"check. The commands list and show read the host live and change nothing; install, configure, remove and\n" +
			"take-over change it as root. Each shows the sentence and the exact commands first and changes nothing\n" +
			"without --confirm (exit code 2), and each is a journal entry that 'sudo qhost host undo' takes back.\n" +
			"install installs only the missing packages, configure writes the files again with new settings, remove\n" +
			"removes only the packages qhost installed, and take-over only records that qhost leads a tool that is\n" +
			"already there. A tool that is there stays as it is until you take it over. A secret setting cannot be\n" +
			"given on the command line yet. Only root and the administrators of the group qhost may use these\n" +
			"commands. See 'qhost help software-recipes'.",
		PersistentPreRunE: func(_ *cobra.Command, _ []string) error { return hostEnv.requireAdmin() },
		RunE:              func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	cmd.AddCommand(newSoftwareListCommand(program), newSoftwareShowCommand(program),
		newSoftwareChangeCommand(program, secrets, "install", hostchange.ActionRecipeInstall, true,
			"Install the tool of a recipe and set it up (needs root)"),
		newSoftwareChangeCommand(program, secrets, "configure", hostchange.ActionRecipeConfigure, true,
			"Change the settings of a tool that qhost leads (needs root)"),
		newSoftwareChangeCommand(program, secrets, "remove", hostchange.ActionRecipeRemove, false,
			"Remove a tool that qhost leads (needs root)"),
		newSoftwareChangeCommand(program, secrets, "take-over", hostchange.ActionRecipeTakeOver, true,
			"Hand a tool that is already there to qhost (needs root)"))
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
	reg := softwareEnv.recipes()
	st, err := softwareEnv.readState()
	if err != nil {
		return output.Collection{}, hostError("software list", err)
	}
	result := output.Collection{Columns: []string{"name", "title", "status", "versions", "summary"}}
	for _, name := range reg.Names() {
		rec, _ := reg.Get(name)
		d, err := recipe.Detect(ctx, softwareReader{softwareEnv.pkg()}, rec, st)
		if err != nil {
			return output.Collection{}, hostError("software list", err)
		}
		result.Rows = append(result.Rows, output.Row{"name": name, "title": rec.Title.EN, "status": string(d.Status),
			"versions": listValueSep(f, versionList(d.Versions), ", "), "summary": rec.Summary.EN})
	}
	return result, nil
}

func versionList(v map[string]string) []string {
	out := make([]string, 0, len(v))
	for pkg, ver := range v {
		out = append(out, pkg+" "+ver)
	}
	slices.Sort(out)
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
	reg := softwareEnv.recipes()
	rec, ok := reg.Get(name)
	if !ok {
		return output.Object{}, usageFailure(reg.Unknown(name).Error(), "Run 'qhost software list' for the recipes.")
	}
	st, err := softwareEnv.readState()
	if err != nil {
		return output.Object{}, hostError("software show", err)
	}
	d, err := recipe.Detect(ctx, softwareReader{softwareEnv.pkg()}, rec, st)
	if err != nil {
		return output.Object{}, hostError("software show", err)
	}
	origin, settings := "", map[string]string(nil)
	if d.Entry != nil {
		origin, settings = string(d.Entry.Origin), d.Entry.Settings
	}
	return output.Object{Fields: []output.Field{
		{Name: "name", Value: rec.Name},
		{Name: "title", Value: rec.Title.EN},
		{Name: "summary", Value: rec.Summary.EN},
		{Name: "status", Value: string(d.Status)},
		{Name: "origin", Value: origin},
		{Name: "stale", Value: d.Stale},
		{Name: "packages", Value: listValue(f, rec.Packages())},
		{Name: "versions", Value: listValueSep(f, versionList(d.Versions), ", ")},
		{Name: "files", Value: listValue(f, recipeFiles(rec))},
		{Name: "services", Value: listValue(f, rec.Units())},
		{Name: "settings", Value: listValueSep(f, settingLines(rec, settings), "; ")},
	}}, nil
}

func recipeFiles(rec recipe.Recipe) []string {
	files, _ := rec.Files(map[string]string{})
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
// confirmation and journal. Secret settings are not passed here: nothing reaches the vault from the command line.
func newSoftwareChangeCommand(program *cobracli.Program, secrets *redact.Redactor, verb, action string, settings bool, short string) *cobra.Command {
	var gate *cobracli.Gate
	use, args := verb+" <recipe>", exactlyOne("recipe name")
	if settings {
		use = verb + " <recipe> [key=value...]"
		args = cobra.MinimumNArgs(1)
	}
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Args:  args,
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("software " + verb); err != nil {
				return err
			}
			if err := refuseSecretSettings(args); err != nil {
				return err
			}
			unconfirmed := gate.Run(cobracli.Request{Changes: true}, func() error { return nil })
			return applyChange(c, program, secrets, append([]string{action}, args...), unconfirmed)
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

// refuseSecretSettings stops a key=value for a secret setting before it is echoed anywhere. The recipe action
// refuses it too; this says what is missing instead of pointing at a vault the command line cannot reach.
func refuseSecretSettings(args []string) error {
	rec, ok := softwareEnv.recipes().Get(args[0])
	if !ok {
		return nil
	}
	for _, kv := range args[1:] {
		key, _, _ := strings.Cut(kv, "=")
		for _, s := range rec.Settings {
			if s.Key == key && s.Secret() {
				return usageFailure(fmt.Sprintf("the setting %s is secret and cannot be given on the command line", key),
					"Leave it out; secret settings have no way in yet.")
			}
		}
	}
	return nil
}
