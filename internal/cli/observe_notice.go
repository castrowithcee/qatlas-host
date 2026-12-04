package cli

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The sentences the help of the affected commands add about a running observation.
const (
	restoreObserveHelp = " While the observation after an update runs, the question first says when it ends:\n" +
		"a later automatic return restores the backup of the update over the restored data again."
	rollbackObserveHelp = " While the observation after an update runs, the question first says when it ends;\n" +
		"the return ends it, and nothing returns an update automatically afterwards."
	settingsObserveHelp = " While the observation after an update runs, a warning with its end and the\n" +
		"consequence goes to standard error; the command asks nothing and is not stopped."
)

// withObserveNotice puts the warning for a running observation of the stack before a question. The deploy
// service of the routed engine is asked; when it cannot answer, the question stays as it is, because a
// warning must never keep an action from being asked.
func withObserveNotice(c *cobra.Command, question, action, stack string) string {
	var st control.StatusResult
	if err := callFor(c.Context(), peerLimit, targetOf(c.Context()).endpoint(), control.StatusCommand, nil, &st); err != nil {
		return question
	}
	for _, s := range st.Engine.Stacks {
		if s.Name == stack && s.Observe != nil && s.Observe.Until.After(time.Now()) {
			return control.ObserveNotice(action, s.Observe) + "\n" + question
		}
	}
	return question
}

// writeNotice writes a notice of a result to standard error, so the output of the command stays as it is.
func writeNotice(c *cobra.Command, notice string) {
	if notice != "" {
		_, _ = fmt.Fprintln(c.ErrOrStderr(), "warning: "+notice)
	}
}

// settingsSetFields is the output of settings set; a notice of the result goes to standard error.
func settingsSetFields(c *cobra.Command, format output.Format, res control.StackSettingsSetResult) []output.Field {
	writeNotice(c, res.Notice)
	for _, w := range res.Warnings {
		writeNotice(c, w)
	}
	fields := []output.Field{{Name: "stack", Value: res.Stack}, {Name: "changed", Value: res.Changed}}
	if res.Commit != "" {
		fields = append(fields, output.Field{Name: "commit", Value: res.Commit})
	}
	if len(res.Warnings) > 0 && structuredFormat(format) {
		fields = append(fields, output.Field{Name: "warnings", Value: res.Warnings})
	}
	return append(fields, settingsOutput(format, res.Settings)...)
}
