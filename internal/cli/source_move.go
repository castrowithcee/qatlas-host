package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// moveLong is the long help of source move.
const moveLong = "move shows what moving the project in <folder> into the source <source> would do, and does it after you\n" +
	"confirm: at a terminal by answering the question, without a terminal with --yes. Without --yes and without a\n" +
	"terminal it is the preview only and changes nothing. The folder must lie outside every source and hold one\n" +
	"Compose project with its compose file at its root; <source> is the path of a source that exists. The\n" +
	"project gets the folder <source>/<name of the folder>, by renaming the folder on the same file system: the\n" +
	"data stays untouched, and the way back is renaming it back. The preview shows that target folder, the files\n" +
	"a commit into the source takes, as source inspect lists them for a folder of files, what is left out and\n" +
	"the lines for the .gitignore of the folder, and for a secrets.env that other users can read or write the\n" +
	"planned change of its mode (secrets_env). It also shows the check of the stack as source inspect does, the\n" +
	"update and backup lines and the findings with cause and fix (stack in --output json); findings inform and never\n" +
	"block, and nothing is asked of a registry. It changes nothing: no file is written, no container is\n" +
	"touched, nothing is fetched or committed, and no value of secrets.env or of a secret-like .env key is shown.\n" +
	"--include <path> (repeatable, a path below the folder) takes a file into the commit although it is left out:\n" +
	"a file a stack mounts writable or names as a secrets file, or a file no stack refers to, such as a README,\n" +
	"which the preview marks as can be chosen and lists as included once chosen. A file in a data folder, a\n" +
	"secrets.env, a link, a folder and a path outside the folder are refused with the reason and nothing\n" +
	"changes; a chosen file with a secret in it is still checked before a push.\n" +
	"A block means the move cannot be done as it is; each block names its code, the reason and what to do.\n" +
	"Several folders: with more than one <folder> the projects move one after the other into the same <source>,\n" +
	"after one question that names each project with its target, its downtime and the files that stay out of the\n" +
	"commit; the command needs sudo once. A block in any folder stops the command before anything changes.\n" +
	"Right before the turn of a project the preview is taken again, and a project that is blocked now is skipped\n" +
	"with the reason. A project whose move failed is taken back completely and the next one follows; when a way\n" +
	"back does not finish the command stops, the rest is not attempted, and remaining says what to do by hand.\n" +
	"The result of each folder is moved, rolled-back, skipped or not-attempted (rollback-incomplete for the one\n" +
	"that stopped it); the command exits 1 unless every project moved. --include takes one folder only.\n" +
	"Blocks: root-stack (the source is one root stack), source-unreadable, target-exists, target-overlaps,\n" +
	"target-name (a leading dot, or other characters than letters, digits, ., _ and -), other-filesystem,\n" +
	"engine-differs (the project runs in another Docker engine than the source), name-taken (a stack of that\n" +
	"name exists in any engine), project-name-changes (the Compose project name would change, which would\n" +
	"create new, empty volumes), absolute-bind-mount (a bind mount names a path inside the old folder),\n" +
	"secrets-in-env (values of secret-like keys in .env, for a source with a remote; the keys are named, never\n" +
	"the values), and folder-rejected, not-a-project, project-is-repository and stack-unreadable for a folder\n" +
	"that cannot be looked at as a project. Warnings do not block: secrets-in-env for a local source,\n" +
	"fixed-tags (images with a fixed tag, which qhost cannot update; they stay deploy only, and the whole stack\n" +
	"does only when no image has a version variable), downtime\n" +
	"(the containers are recreated) and not-checked (an engine or a deploy service could not be asked, or the\n" +
	"containers could not be read). qhost never rewrites compose files or .env: what does not fit is named, and\n" +
	"you change it yourself.\n" +
	"The deploy service of the engine that has <source> bound answers. The Docker engines of the host are\n" +
	"read like source inspect does, only with sudo; the system and rootless engines, and the deploy services of\n" +
	"the other engines, are asked for containers of the folder, stack folders and stack names. The preview\n" +
	"exits 0 also for a rejection or a block; read the movable field of --output json. With --yes a block stops\n" +
	"the command with exit code 2 and changes nothing.\n" +
	"The move takes these steps in this order: down (docker compose down in the old folder, without -v, so\n" +
	"named volumes stay), rename (the folder into the source; never over something at the target and never\n" +
	"through a symbolic link), permissions (a rootless engine: the group of the service account with group write\n" +
	"on the folder, the folders of the listed files and the listed files, as source add does; both engines: a\n" +
	"secrets.env that other users can read or write loses the permissions of others, and with a rootless engine\n" +
	"gets the group of the service account with group read, as the preview says; the owner, bind-mount sources\n" +
	"that hold data and unlisted files stay; a read-only mounted configuration file or folder is listed and changes like any listed file), commit (the listed files and the .gitignore lines in one commit as the person\n" +
	"behind sudo, pushed when the source has a remote) and deploy (the normal run of the new stack with its\n" +
	"check; the command waits for its result). The folder lies in the source uncommitted only between rename\n" +
	"and commit; meanwhile the source skips its fast-forwards and catches up right after the commit.\n" +
	"When a step fails, everything is taken back: the folder is renamed back, the containers of the project\n" +
	"are removed once the deploy was tried, a commit that reached the branch is taken back by a revert commit\n" +
	"that is pushed, group and mode of each path, the secrets.env included, and the .gitignore are put back as\n" +
	"they were, and a project that ran is started in its old folder with docker compose up -d. The output lists every step and every\n" +
	"step of the way back with its result; result is moved, rolled-back or rollback-incomplete, location says\n" +
	"where the folder is, and for rollback-incomplete remaining says what is left to do by hand. A move that was\n" +
	"taken back or not finished exits 1; one whose run ended not-ready stays moved and exits 4. Data is never copied or deleted. Run it with sudo."

func newSourceMoveCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var into string
	var include []string
	var gate *cobracli.Gate
	move := &cobra.Command{
		Use:   "move <folder>... --into <id|path> [--yes]",
		Short: "Move Compose projects into an existing source after a preview, with the way back when a step fails",
		Long:  moveLong,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) < 1 {
				return usageFailure("source move takes the path of at least one project folder",
					"Run 'qhost source move <folder>... --into <source>'.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			if len(args) > 1 {
				return runSourceMoveBatch(c, program, gate, state, args, into, include)
			}
			return runSourceMove(c, program, gate, state, args[0], into, include)
		},
	}
	move.Flags().StringVar(&into, "into", "", "id or absolute path of the source the project moves into")
	move.Flags().StringArrayVar(&include, "include", nil, moveIncludeUsage)
	_ = move.MarkFlagRequired("into")
	gate = program.AddGate(move, cobracli.Gates{Question: true})
	return move
}

// moveIncludeUsage is the help of --include of source move.
const moveIncludeUsage = "file of the project folder to take into the commit although it is left out (a writable mount, a secrets file or a file no stack refers to, such as a README); repeatable"

func runSourceMove(c *cobra.Command, program *cobracli.Program, gate *cobracli.Gate, state *notRunning, path, into string, include []string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return usageFailure("the folder must be an absolute and clean path", "Pass the absolute path of the folder.")
	}
	into, err := routeSource(c, state, "", into)
	if err != nil {
		return err
	}
	res, err := previewMove(c, state, path, into, include)
	if err != nil {
		return err
	}
	return runConfirmedMove(c, program, gate, state, res)
}

// addMoveHost adds to the answer of the service what only a client on the host can tell: the file system, the
// engines of the containers of the folder, and the stack folders and names of the other engines. It reads and
// changes nothing.
func addMoveHost(ctx context.Context, res control.SourceMoveResult, path, into string) (control.SourceMoveResult, error) {
	own := targetOf(ctx)
	res.Engine = own.id()
	shown := maskedText(path)
	target := filepath.Join(into, filepath.Base(path))

	if res.Target != "" {
		same, err := folders.sameFS(path, into)
		var gone *fs.PathError
		switch {
		case errors.As(err, &gone) && errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return res, folderFailure("cannot compare the file systems of "+shown+" and "+res.Into, err)
		case !same:
			res.Blocks = append(res.Blocks, control.SourceMoveIssue{Code: control.MoveOtherFilesystem,
				Reason: fmt.Sprintf("the folder %s and the source %s are on different file systems, so the folder cannot be moved by renaming it and its data would have to be copied", shown, res.Into),
				Fix:    "Choose a source on the same file system as the project folder."})
		}
	}

	engines := map[string]bool{}
	if len(res.Running) > 0 {
		engines[own.id()] = true
	}
	var notChecked []control.EngineNotChecked
	scan := folders.scanEngines(ctx)
	for _, cf := range scan.Conflicts(path) {
		if cf.Engine != own.id() {
			engines[cf.Engine] = true
		}
	}
	for _, nc := range scan.NotChecked {
		notChecked = append(notChecked, control.EngineNotChecked{Engine: nc.Engine, Reason: nc.Reason})
	}
	if own.inst != nil {
		// The rootless service does not see the system engine.
		switch {
		case !deployInstalled():
			notChecked = append(notChecked, control.EngineNotChecked{Engine: control.EngineSystem,
				Reason: "the deploy service of the system engine is not set up, so its containers cannot be read"})
		default:
			var list control.ContainerListResult
			if err := callFor(ctx, peerLimit, engineTarget{}.endpoint(), control.ContainerListCommand, control.ContainerListArgs{}, &list); err != nil {
				notChecked = append(notChecked, control.EngineNotChecked{Engine: control.EngineSystem,
					Reason: "the deploy service of the system engine could not be asked (" + briefReason(err) + ")"})
			}
			for _, g := range list.Groups {
				if g.WorkingDir != "" && filepath.Clean(g.WorkingDir) == maskedText(path) {
					engines[control.EngineSystem] = true
				}
			}
		}
	}
	res.EnginesNotChecked = notChecked
	for e := range engines {
		res.ProjectEngines = append(res.ProjectEngines, e)
	}
	sort.Strings(res.ProjectEngines)
	if other := slices.DeleteFunc(slices.Clone(res.ProjectEngines), func(e string) bool { return e == own.id() }); len(other) > 0 {
		res.Blocks = append(res.Blocks, control.SourceMoveIssue{Code: control.MoveEngineDiffers,
			Reason: fmt.Sprintf("containers of the project run in the engine %s, and the source is in the engine %s; qhost does not move a project between engines",
				strings.Join(other, ", "), own.id()),
			Fix: "Take the folder over into the engine it runs in with 'qhost source add --engine', or choose a source of that engine.", Items: other})
	}

	peers, err := folders.askPeers(ctx, own)
	if err != nil {
		return res, err
	}
	var peerNotes []string
	for _, p := range peers {
		if p.err != nil {
			peerNotes = append(peerNotes, uncheckedText(p))
			continue
		}
		for _, src := range p.status.Engine.Sources {
			switch {
			case overlapping(path, src.Path):
				res.Blocks = append(res.Blocks, control.SourceMoveIssue{Code: control.MoveFolderRejected,
					Reason: fmt.Sprintf("the project folder overlaps the stack folder %s of the %s engine, which is a source", maskedText(src.Path), p.engine()),
					Fix:    "Choose a folder that does not overlap a stack folder that is in use."})
			case overlapping(target, src.Path):
				res.Blocks = append(res.Blocks, control.SourceMoveIssue{Code: control.MoveTargetOverlaps,
					Reason: fmt.Sprintf("the target folder %s overlaps the stack folder %s of the %s engine", res.Target, maskedText(src.Path), p.engine()),
					Fix:    "Choose a source whose folders do not overlap a stack folder of another engine."})
			}
		}
		for _, st := range p.status.Engine.Stacks {
			if res.NewProject != "" && st.Name == res.NewProject {
				res.Blocks = append(res.Blocks, control.SourceMoveIssue{Code: control.MoveNameTaken,
					Reason: fmt.Sprintf("the %s engine already has a stack named %s", p.engine(), maskedText(st.Name)),
					Fix:    "Rename or remove that stack first."})
				break
			}
		}
	}

	if len(res.Running) > 0 || len(engines) > 0 {
		res.Warnings = append(res.Warnings, control.SourceMoveIssue{Code: control.MoveDowntime,
			Reason: "the containers of the project are recreated from the new folder, so the project is down for a short time",
			Fix:    "Move in a quiet period."})
	}
	var items []string
	if res.ContainersError != "" {
		items = append(items, "containers of the engine "+own.id()+" were not read: "+res.ContainersError)
	}
	for _, nc := range res.EnginesNotChecked {
		items = append(items, notCheckedText(nc))
	}
	items = append(items, peerNotes...)
	if len(items) > 0 {
		res.Warnings = append(res.Warnings, control.SourceMoveIssue{Code: control.MoveNotChecked,
			Reason: "not every engine could be asked, so containers, stack folders or stack names there are unknown",
			Fix:    "Start the engine or its deploy service, run the command with sudo, then run the preview again.", Items: items})
	}
	sortIssues(res.Blocks)
	sortIssues(res.Warnings)
	return res, nil
}

// issueOrder is the order of blocks and warnings in the answer.
var issueOrder = []string{
	control.MoveFolderRejected, control.MoveNotAProject, control.MoveIsRepository, control.MoveStackUnreadable,
	control.MoveSourceUnreadable, control.MoveRootStack, control.MoveTargetName, control.MoveTargetExists,
	control.MoveTargetOverlaps, control.MoveOtherFilesystem, control.MoveEngineDiffers, control.MoveNameTaken,
	control.MoveProjectName, control.MoveAbsoluteBind, control.MoveSecretsInEnv, control.MoveFixedTags,
	control.MoveDowntime, control.MoveNotChecked,
}

func sortIssues(list []control.SourceMoveIssue) {
	sort.SliceStable(list, func(i, j int) bool {
		return slices.Index(issueOrder, list[i].Code) < slices.Index(issueOrder, list[j].Code)
	})
}

// maskedText replaces what is not printable, as the service does for the paths it reads.
func maskedText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return unicode.ReplacementChar
	}, s)
}

// showMovePreview writes the preview of a move before it is confirmed. JSON and TOON have none. With --yes the
// question is answered, so a text format shows only the blocks and warnings, one line each.
func showMovePreview(w io.Writer, format output.Format, yes bool, res control.SourceMoveResult) error {
	if structuredFormat(format) {
		return nil
	}
	if !yes {
		return output.Encode(w, format, moveResult(format, res))
	}
	for _, b := range res.Blocks {
		_, _ = fmt.Fprintf(w, "block %s: %s\n", b.Code, issueText(b))
	}
	for _, x := range res.Warnings {
		_, _ = fmt.Fprintf(w, "warning %s: %s\n", x.Code, issueText(x))
	}
	return nil
}

func issueText(i control.SourceMoveIssue) string {
	out := i.Reason + " Fix: " + i.Fix
	if len(i.Items) > 0 {
		out += " (" + strings.Join(i.Items, ", ") + ")"
	}
	return out
}

// moveResult is the nested result for JSON and TOON and one flat field list for the text formats.
func moveResult(format output.Format, res control.SourceMoveResult) output.Object {
	var f []output.Field
	add := func(name string, value any) { f = append(f, output.Field{Name: name, Value: value}) }
	addText := func(name, value string) {
		if value != "" {
			add(name, value)
		}
	}
	movable := len(res.Blocks) == 0
	if structuredFormat(format) {
		add("path", res.Path)
		add("into", res.Into)
		addText("target", res.Target)
		addText("engine", res.Engine)
		addText("source_kind", res.SourceKind)
		addText("project", res.Project)
		addText("new_project", res.NewProject)
		add("movable", movable)
		add("blocks", structured(format, res.Blocks))
		add("warnings", structured(format, res.Warnings))
		add("planned_files", res.PlannedFiles)
		add("excluded", structured(format, res.Excluded))
		f = append(f, moveStructuredFiles(format, res)...)
		if res.Stack != nil {
			add("stack", structured(format, res.Stack))
		}
		add("running", structured(format, res.Running))
		add("project_engines", res.ProjectEngines)
		add("containers_checked", res.ContainersChecked)
		addText("containers_error", res.ContainersError)
		if len(res.EnginesNotChecked) > 0 {
			add("engines_not_checked", structured(format, res.EnginesNotChecked))
		}
		return output.Object{Fields: f}
	}
	return output.Object{Fields: moveTextFields(res)}
}

// moveTextFields is the flat field list of the text formats.
func moveTextFields(res control.SourceMoveResult) []output.Field {
	var f []output.Field
	add := func(name string, value any) { f = append(f, output.Field{Name: name, Value: value}) }
	addText := func(name, value string) {
		if value != "" {
			add(name, value)
		}
	}
	movable := len(res.Blocks) == 0
	add("path", res.Path)
	add("into", res.Into)
	addText("target", res.Target)
	addText("engine", res.Engine)
	addText("project", res.Project)
	addText("new_project", res.NewProject)
	if movable {
		add("movable", "yes")
	} else {
		add("movable", "no")
	}
	for _, b := range res.Blocks {
		add("block."+b.Code, issueText(b))
	}
	for _, w := range res.Warnings {
		add("warning."+w.Code, issueText(w))
	}
	for _, r := range res.Running {
		add("running", fmt.Sprintf("container %s of project %s", r.Container, r.Project))
	}
	if res.Stack != nil {
		f = append(f, stackFields(*res.Stack)...)
	}
	f = append(f, moveFileFields(res)...)
	return f
}

// moveFileFields are the text fields of the files of the commit, what is left out, the .gitignore lines and the
// planned change of the secrets.env.
func moveFileFields(res control.SourceMoveResult) []output.Field {
	var f []output.Field
	add := func(name, value string) { f = append(f, output.Field{Name: name, Value: value}) }
	for _, p := range res.PlannedFiles {
		add("planned_file", p)
	}
	for _, e := range res.Excluded {
		add("excluded", excludedText(e))
	}
	for _, e := range res.Included {
		add("included", e.Path+": "+e.Reason+" (chosen)")
	}
	if ig := res.Ignore; ig != nil {
		add("gitignore", ig.Action)
		for _, l := range ig.Lines {
			add("gitignore_line", l)
		}
	}
	if res.SecretsEnv != nil {
		add("secrets_env", secretsEnvText(res.SecretsEnv))
	}
	return f
}

// includedPaths are the paths of the chosen files of a preview, as --include names them.
func includedPaths(list []control.SourceExcluded) []string {
	var out []string
	for _, e := range list {
		out = append(out, e.Path)
	}
	return out
}

// moveStructuredFiles are the JSON and TOON fields after the left-out files: the chosen ones, the .gitignore
// lines and the planned change of the secrets.env.
func moveStructuredFiles(format output.Format, res control.SourceMoveResult) []output.Field {
	var f []output.Field
	if len(res.Included) > 0 {
		f = append(f, output.Field{Name: "included", Value: structured(format, res.Included)})
	}
	if res.Ignore != nil {
		f = append(f, output.Field{Name: "ignore", Value: structured(format, res.Ignore)})
	}
	if res.SecretsEnv != nil {
		f = append(f, output.Field{Name: "secrets_env", Value: structured(format, res.SecretsEnv)})
	}
	return f
}
