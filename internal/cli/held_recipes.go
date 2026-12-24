package cli

import (
	"fmt"
	"slices"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// noteRecipesOver says on standard error which limits the stacks that changes bring go over, before their plan or their
// run. Each change is an action with its arguments. Container recipes put their stack into the system engine.
func noteRecipesOver(c *cobra.Command, changes ...[]string) {
	var names []string
	for _, a := range changes {
		if len(a) < 2 || a[0] != hostchange.ActionRecipeInstall && a[0] != hostchange.ActionProxySwitch {
			continue
		}
		if rec, ok := softwareEnv.recipes().Get(a[1]); ok {
			if _, container := rec.Stack(); container {
				names = append(names, rec.Name)
			}
		}
	}
	if len(names) == 0 {
		return
	}
	ctx := withEngine(c.Context(), engineTarget{})
	var res control.StatusResult
	if err := callFor(ctx, peerLimit, engineTarget{}.endpoint(), control.StatusCommand, nil, &res); err != nil {
		return
	}
	// A stack that was removed before is remembered and is no new one.
	names = slices.DeleteFunc(names, func(n string) bool {
		return slices.ContainsFunc(res.Engine.Stacks, func(s control.StackStatus) bool { return s.Name == n })
	})
	if note := overNote(ctx, len(names)); note != "" {
		_, _ = fmt.Fprintln(c.ErrOrStderr(), note)
	}
}
