package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// sourceRefHelp is the sentence of the help of every command that names a bound source.
const sourceRefHelp = "A source is named by its id or by the absolute path of its stack folder, as 'qhost source list' shows them."

// routeSource resolves a bound source named by id or by path to its path and makes the deploy
// service that holds it the target of every later call. An id is looked up in every engine (or in the one
// --engine names); one that several engines hold stops the command and names the paths.
func routeSource(c *cobra.Command, state *notRunning, engine, ref string) (string, error) {
	// An id has no slash, so anything with one is a path and is checked as before, without asking a service.
	if strings.Contains(ref, "/") {
		if err := folderArg(ref); err != nil {
			return "", err
		}
		return ref, routeFolder(c, state, engine, ref)
	}
	replies, err := askOverview[control.SourceListResult](c, state, control.SourceListCommand)
	if err != nil {
		return "", err
	}
	var found []engineSource
	var targets []engineTarget
	for _, r := range replies {
		if engine != "" && r.target.id() != engine {
			continue
		}
		for _, src := range r.value.Sources {
			if src.ID == ref {
				found = append(found, engineSource{SourceStatus: src, Engine: r.target.id()})
				targets = append(targets, r.target)
			}
		}
	}
	switch len(found) {
	case 0:
		return "", usageFailure(fmt.Sprintf("%q is neither the absolute path of a stack folder nor the id of a bound source", ref),
			"List the bound sources with 'qhost source list' and pass an id or an absolute path.")
	case 1:
		c.SetContext(withEngine(c.Context(), targets[0]))
		return found[0].Path, nil
	}
	list := make([]string, len(found))
	for i, f := range found {
		list[i] = f.Path + " (" + f.Engine + ")"
	}
	return "", usageFailure(fmt.Sprintf("the source id %s is held by several engines: %s", ref, strings.Join(list, ", ")),
		"Pass the absolute path of the stack folder you mean.")
}
