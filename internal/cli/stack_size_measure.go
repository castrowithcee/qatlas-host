package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// measureStacks measures each stack now through the service the command is bound to and returns what it got. A
// stack that cannot be measured is a warning line on w and no result: the command that asks has done its work.
func measureStacks(ctx context.Context, w io.Writer, names ...string) []control.StackSize {
	var out []control.StackSize
	for _, name := range names {
		var res control.StackSizeResult
		err := callFor(ctx, control.StackSizeTimeout, targetOf(ctx).endpoint(), control.StackSizeMeasureCommand, control.StackSizeArgs{Stack: name}, &res)
		if err == nil && len(res.Sizes) == 0 {
			err = errors.New("the service returned no measurement")
		}
		if err != nil {
			_, _ = fmt.Fprintf(w, "warning: the sizes of stack %s could not be measured: %v\n", name, err)
			continue
		}
		out = append(out, res.Sizes...)
	}
	return out
}

// stacksOfSource names the stacks that lie in the stack folder at path, readable and not in collision. A list
// that cannot be read gives none, with a warning.
func stacksOfSource(ctx context.Context, w io.Writer, path string) []string {
	var res control.StacksResult
	if err := callFor(ctx, remoteCallLimit, targetOf(ctx).endpoint(), control.StacksListCommand, nil, &res); err != nil {
		_, _ = fmt.Fprintf(w, "warning: the stacks of %s could not be listed, so their sizes are not measured: %v\n", path, err)
		return nil
	}
	var names []string
	for _, s := range res.Stacks {
		if filepath.Clean(cmp.Or(s.SourceDir, res.Dir)) == filepath.Clean(path) && s.Error == "" && s.Collision == "" {
			names = append(names, s.Name)
		}
	}
	return names
}

// encodeAdded writes the result of 'source add' with the sizes of the stacks the source now holds.
func encodeAdded(c *cobra.Command, program *cobracli.Program, path string, fields []output.Field) error {
	noteStopped(c)
	sizes := measureStacks(c.Context(), c.ErrOrStderr(), stacksOfSource(c.Context(), c.ErrOrStderr(), path)...)
	return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: append(fields, sizeFields(program.Format(), sizes)...)})
}

func nonNil[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}
