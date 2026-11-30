package stackcheck

import (
	"fmt"
	"sort"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// deployFunction: every error finding keeps the stack from being deployed, except a versioned secrets.env.
func deployFunction(s stacks.Stack, findings []Finding) Function {
	var blockers []Finding
	for _, f := range findings {
		if f.Severity == SeverityError && f.Rule != RuleTrackedSecretsEnv {
			blockers = append(blockers, f)
		}
	}
	if len(blockers) > 0 {
		reason := blockers[0].Cause
		if len(blockers) > 1 {
			reason += fmt.Sprintf(" (%d more error(s) in the findings)", len(blockers)-1)
		}
		return Function{Name: FuncDeploy, Reason: reason, Action: blockers[0].Fix}
	}
	reason := "Compose starts the stack from " + strings.Join(s.ComposeFiles, ", ")
	if s.EnvErr != nil {
		reason += "; qhost cannot read .env, Compose reads it itself"
	}
	return Function{Name: FuncDeploy, Works: true, Reason: reason}
}

// rollbackFunction is the rollback with data: a failed run always goes back to the previous commit, and
// restores the data only from the backup the run made.
func rollbackFunction(deployOK bool, bk Function) Function {
	f := Function{Name: FuncRollback}
	switch {
	case !deployOK:
		f.Reason, f.Action = "the stack cannot be deployed", fixDeployFirst
	case !bk.Works:
		f.Reason = "a failed run goes back to the previous commit, but leaves the data as the failed run changed it: " + bk.Reason
		f.Action = bk.Action
	default:
		f.Works = true
		f.Reason = "a failed run goes back to the previous commit and restores the backup it made before the change"
	}
	return f
}

// dataRoot is the only folder below which a backup saves data directories.
const dataRoot = "data"

func backupFunction(s stacks.Stack) Function {
	f := Function{Name: FuncBackup}
	settings := "in the qhost TUI or with 'qhost stack settings set " + s.Name + " --file <file>'"
	switch {
	case s.Err != nil:
		f.Reason, f.Action = "the stack cannot be read", fixDeployFirst
		return f
	case s.Rules == nil || s.Rules.Backup == nil:
		f.Reason = "the stack settings have no backup section"
		f.Action = "Add backup.paths, backup.volumes or backup.command to the stack settings " + settings + " (see qhost help backups)."
		return f
	case !backup.ValidStack(s.Name):
		f.Reason = "the stack name " + s.Name + " cannot be used for backups: it needs lowercase letters, digits, - and _ and at most 63 characters"
		f.Action = "Name the stack so with COMPOSE_PROJECT_NAME in .env or name: in the compose file."
		return f
	}
	b := s.Rules.Backup
	for _, p := range b.Paths {
		if p != dataRoot && !strings.HasPrefix(p, dataRoot+"/") {
			f.Reason = fmt.Sprintf("backup path %s is not below %s/, and a backup saves only data directories", p, dataRoot)
			f.Action = "List only data directories below " + dataRoot + "/ in backup.paths of the stack settings " + settings + "."
			return f
		}
	}
	var parts []string
	if len(b.Paths) > 0 {
		parts = append(parts, "the data directories "+strings.Join(b.Paths, ", "))
	}
	if len(b.Volumes) > 0 {
		parts = append(parts, "the volumes "+strings.Join(b.Volumes, ", "))
	}
	if len(b.Command) > 0 {
		parts = append(parts, "the output of the backup command")
	}
	f.Works, f.Reason = true, "a backup saves "+strings.Join(parts, " and ")
	return f
}

// redactFunction: the service redacts the values of secrets.env and of the .env keys named like a secret.
func redactFunction(s stacks.Stack, secretKeys int, secretsExist bool, secretsErr error) Function {
	f := Function{Name: FuncRedact}
	var envKeys []string
	for k := range s.Env {
		if stacks.SecretLikeKey(k) {
			envKeys = append(envKeys, k)
		}
	}
	sort.Strings(envKeys)
	keepInSecrets := "Keep the secrets in secrets.env: set them in the stack detail of the qhost TUI or with 'qhost stack secret set " + s.Name + " <KEY>'."
	switch {
	case secretsErr != nil:
		f.Reason = "secrets.env cannot be read, so its values are not redacted: " + secretsErr.Error()
		f.Action = fixSecretsFile
	case secretsExist:
		f.Works = true
		f.Reason = fmt.Sprintf("the values of secrets.env (%d key(s))", secretKeys)
		if len(envKeys) > 0 {
			f.Reason += " and of the .env keys named like a secret (" + strings.Join(envKeys, ", ") + ")"
		}
		f.Reason += " are redacted in logs and messages"
	case len(envKeys) > 0:
		f.Works = true
		f.Reason = "the stack has no secrets.env; the values of the .env keys named like a secret (" + strings.Join(envKeys, ", ") +
			") are redacted, other .env values are not"
		f.Action = keepInSecrets
	default:
		f.Reason = "the stack has no secrets.env and no .env key named like a secret (PASSWORD, SECRET, TOKEN, KEY), so no value is redacted"
		f.Action = "If the stack has secrets: " + keepInSecrets
	}
	return f
}
