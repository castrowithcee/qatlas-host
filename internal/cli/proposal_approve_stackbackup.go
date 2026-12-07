package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// approveStackBackup reviews and applies a proposal of the kind stack-backup: it shows the stack and its backups
// as they are now, asks, checks proposal and state again and creates the backup the way 'qhost stack backup
// create' does.
func approveStackBackup(c *cobra.Command, program *cobracli.Program, state *notRunning, _ *redact.Redactor,
	first control.ProposalShowResult, o approveOptions) error {
	var content control.ProposalStackBackup
	if json.Unmarshal(first.Content, &content) != nil || !backup.ValidStack(content.Stack) {
		return unreadableContent(first.ID)
	}
	return approveServiceCmd(c, program, state, first, o, serviceCmdApproval{
		question: "Approve proposal " + first.ID + " and back up the stack " + content.Stack + " now?",
		effect:   func() (string, error) { return stackBackupEffect(c, state, content) },
		apply: func() ([]output.Field, error) {
			var res control.BackupCreateResult
			err := backupCall(c, state, control.BackupCreateCommand, control.BackupArgs{Stack: content.Stack}, &res)
			b := res.Backup
			return []output.Field{{Name: "stack", Value: b.Stack}, {Name: "backup", Value: b.ID},
				{Name: "created", Value: b.Created.UTC().Format(time.RFC3339)}, {Name: "size", Value: b.Size},
				{Name: "removed", Value: strings.Join(res.Removed, ",")}}, err
		},
	})
}

// stackBackupEffect names the stack and how many backups it has now, and says what the backup does and which
// backups the retention removes afterwards. A stack that is gone refuses. It only reads.
func stackBackupEffect(c *cobra.Command, state *notRunning, content control.ProposalStackBackup) (string, error) {
	var list control.BackupListResult
	if err := backupCall(c, state, control.BackupListCommand, control.BackupArgs{Stack: content.Stack}, &list); err != nil {
		return "", err
	}
	return "  stack:    " + shortText(content.Stack) + "\n" + fmt.Sprintf("  backups:  %d exist now\n", len(list.Backups)) +
		"Effect: the stack would be stopped, its data directories and volumes saved and the stack started again, so it is " +
		"down while the backup runs, which can take long. Backups beyond the retention limits of the stack are removed afterwards. " +
		"It refuses a stack with a run in progress or local changes.\n", nil
}
