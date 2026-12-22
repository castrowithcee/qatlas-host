package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// readActionSecret reads the secret input of an action from standard input and hands the secrets in it to the
// redactor.
func readActionSecret(id string, secrets *redact.Redactor) ([]byte, error) {
	read := readChangeSecret
	if id == hostchange.ActionFileWrite || id == hostchange.ActionRecipeTmuxConfig || id == hostchange.ActionProfileAssign {
		read = readFileContent
	}
	secret, err := read(stdinStream())
	if err != nil {
		return nil, err
	}
	secrets.Add(string(secret))
	var in hostchange.CreateInput
	if json.Unmarshal(secret, &in) == nil && in.Password != "" {
		secrets.Add(in.Password)
	}
	var backup backuptarget.Input
	if (id == hostchange.ActionBackupAddTarget || id == hostchange.ActionBackupAttachTarget) && json.Unmarshal(secret, &backup) == nil {
		for _, v := range backup.Secrets() {
			secrets.Add(string(v))
		}
	}
	addSealedSecrets(id, secret, secrets)
	return secret, nil
}

// addSealedSecrets hands over what opens an export, an import or the vault of a snapshot.
func addSealedSecrets(id string, secret []byte, secrets *redact.Redactor) {
	var export hostchange.StackExportInput
	if id == hostchange.ActionStackExport && json.Unmarshal(secret, &export) == nil {
		secrets.Add(export.Passphrase)
		secrets.Add(export.Receipt)
	}
	var imported hostchange.StackImportInput
	if id == hostchange.ActionStackImport && json.Unmarshal(secret, &imported) == nil {
		secrets.Add(imported.Passphrase)
		secrets.Add(imported.Identity)
	}
	var vault hostchange.RestoreVaultInput
	if id == hostchange.ActionBackupRestoreQhost && json.Unmarshal(secret, &vault) == nil {
		secrets.Add(vault.Passphrase, vault.RecoveryKey)
	}
}

func readChangeSecret(in io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(in, maxSecretInput+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxSecretInput {
		return nil, usageFailure("the secret input on standard input is too long", "Provide a shorter secret on standard input.")
	}
	data = bytes.TrimSuffix(data, []byte("\n"))
	if len(data) == 0 {
		return nil, usageFailure("this action reads its secret from standard input, which is empty", "Provide the secret on standard input.")
	}
	return data, nil
}

// readFileContent reads the content of file.write exactly as given: no newline is trimmed, and an empty input
// writes an empty file.
func readFileContent(in io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(in, hostchange.MaxFileContent+1))
	if err != nil {
		return nil, err
	}
	if len(data) > hostchange.MaxFileContent {
		return nil, usageFailure(fmt.Sprintf("the content on standard input is larger than %d bytes", hostchange.MaxFileContent),
			"Write a text file of at most 1 MiB.")
	}
	return data, nil
}
