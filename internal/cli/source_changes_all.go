package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const changesAllNote = "Without a folder it lists every bound stack folder of every engine, or of the one --engine names, and groups " +
	"the files by stack. Each group is ready, which means 'qhost source commit' takes its files as they are, or has the " +
	"reason why not: conflict, run-active, unreadable (the stack does not load), not-regular (such as a link), secret-like " +
	"(only with a remote, because the commit is pushed) or too-many-files (more than one commit takes). Stacks that share a " +
	"changed file are one group, the settings of a stack count as its file, and files of no stack are a group of their own per " +
	"folder. state is a hash of the paths, kinds and contents of the files of the group, the same whatever the head is; " +
	"empty when a file cannot be hashed. head is the commit to pass to 'qhost source commit'. A folder that cannot be read shows the error, and the " +
	"others are listed. A remote that refuses the push is only known at the commit."

// engineFolderChanges is the grouped changes of one stack folder with the engine whose deploy service holds it.
type engineFolderChanges struct {
	control.SourceFolderChanges
	Engine string `json:"engine"`
}

// listAllChanges prints the grouped changes of every stack folder, of the named engine only when it is set.
func listAllChanges(c *cobra.Command, program *cobracli.Program, state *notRunning, engine string) error {
	replies, err := askChanges(c, state, engine)
	if err != nil {
		return err
	}
	folders, truncated := []engineFolderChanges{}, false
	for _, r := range replies {
		truncated = truncated || r.value.Truncated
		for _, f := range r.value.Folders {
			folders = append(folders, engineFolderChanges{SourceFolderChanges: f, Engine: r.target.id()})
		}
	}
	return output.Encode(c.OutOrStdout(), program.Format(), allChangesResult(program.Format(), folders, truncated))
}

func askChanges(c *cobra.Command, state *notRunning, engine string) ([]engineReply[control.SourceChangesAllResult], error) {
	if engine == "" {
		return askOverview[control.SourceChangesAllResult](c, state, control.SourceChangesAllCommand)
	}
	if err := routeInstance(c, engine); err != nil {
		return nil, err
	}
	reply := engineReply[control.SourceChangesAllResult]{target: targetOf(c.Context())}
	if err := credentialCall(c, state, control.SourceChangesAllCommand, nil, &reply.value); err != nil {
		return nil, err
	}
	return []engineReply[control.SourceChangesAllResult]{reply}, nil
}

func allChangesResult(format output.Format, folders []engineFolderChanges, truncated bool) output.Object {
	var out []output.Field
	add := func(name string, value any) { out = append(out, output.Field{Name: name, Value: value}) }
	if structuredFormat(format) {
		add("folders", structured(format, folders))
	} else {
		for i, f := range folders {
			p := fmt.Sprintf("folder.%d.", i+1)
			add(p+"path", f.Path)
			add(p+"engine", f.Engine)
			for _, kv := range [][2]string{{"head", f.Head}, {"operation", f.Operation}, {"error", f.Error}} {
				if kv[1] != "" {
					add(p+kv[0], kv[1])
				}
			}
			for n, g := range f.Groups {
				addChangeGroup(add, fmt.Sprintf("%sgroup.%d.", p, n+1), g)
			}
		}
	}
	if truncated {
		add("truncated", true)
	}
	return output.Object{Fields: out}
}

func addChangeGroup(add func(name string, value any), p string, g control.SourceChangeGroup) {
	if len(g.Stacks) > 0 {
		add(p+"stacks", strings.Join(g.Stacks, ", "))
	}
	add(p+"ready", g.Ready)
	if g.State != "" {
		add(p+"state", g.State)
	}
	if !g.Ready {
		add(p+"reason", g.Reason)
		add(p+"detail", g.Detail)
	}
	for i, file := range g.Files {
		add(fmt.Sprintf("%sfile.%d.path", p, i+1), file.Path)
		add(fmt.Sprintf("%sfile.%d.kind", p, i+1), file.Kind)
	}
}
