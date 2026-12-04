package cli

import (
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// freshFolder says the case brings no file of its own: the folder is missing or empty and gets a clone or a new
// empty repository.
func freshFolder(kase string) bool {
	return kase == control.SourceCaseClone || kase == control.SourceCaseEmpty
}

// needsAddress says the case cannot be taken over without the SSH address of a repository.
func needsAddress(kase, url string) bool {
	return url == "" && (kase == control.SourceCaseClone || kase == control.SourceCaseAdopt)
}

// emptyPreview describes the empty stack folder source add creates.
func emptyPreview(t engineTarget, path string) []string {
	return []string{
		fmt.Sprintf("Create the empty stack folder %s; a missing folder is created with owner %s:%s and mode %04o.",
			path, t.account(), t.account(), folderMode),
		fmt.Sprintf("Start a git repository in it (branch main, no remote) with a first commit over an empty tree, made as %s, and bind it as a local source.", commitAuthor),
		"No file is written to the folder. Give it a remote later with 'qhost source remote'.",
	}
}
