package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// checkSizes reads the stored measurements for 'stack check', of one stack or of all. It never measures. A
// service that cannot answer is a warning line and the check goes on without sizes.
func checkSizes(c *cobra.Command, stack string) []control.StackSize {
	var res control.StackSizeResult
	err := callFor(c.Context(), remoteCallLimit, targetOf(c.Context()).endpoint(), control.StackSizeGetCommand, control.StackSizeArgs{Stack: stack}, &res)
	var remote *control.Error
	if errors.As(err, &remote) && remote.Code == control.CodeNoSizes {
		return nil
	}
	if err != nil {
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "warning: the stored sizes could not be read: %v\n", err)
		return nil
	}
	return res.Sizes
}

// sizeCheckRows is the row of the stored sizes of one stack, and a warning row when the space is low.
func sizeCheckRows(sizes []control.StackSize, stack string) []output.Row {
	for _, s := range sizes {
		if s.Stack != stack {
			continue
		}
		rows := []output.Row{{"stack": stack, "item": "size", "result": "ok", "reason": sizeSummary(s)}}
		if w := sizeLow(s); w != "" {
			rows = append(rows, output.Row{"stack": stack, "item": "backup-space", "result": "warning", "reason": w,
				"action": "Free space where backups are kept, or reduce what the stack settings back up."})
		}
		return rows
	}
	return nil
}
