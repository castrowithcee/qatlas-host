package service

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
)

func TestMergeAnswerIsFixedAndNamesNoPathOrValue(t *testing.T) {
	secrets := &gitrepo.SecretsError{Scan: gitrepo.Scan{Total: 1, Findings: []gitrepo.Finding{{Commit: strings.Repeat("a", 40), Path: "web/.env", Kind: "token"}}}}
	cases := map[string]struct {
		err  error
		code string
		text string
	}{
		"secrets":     {secrets, control.CodeSecrets, "not pushed"},
		"push":        {gitrepo.ErrPushRejected, control.CodePushRejected, "nothing was committed"},
		"not a merge": {gitrepo.ErrNotMerge, control.CodeInvalid, "qhost source abort"},
		"unmerged":    {&gitrepo.PathError{Path: "web/secret-name.env", Err: gitrepo.ErrUnmerged}, control.CodeInvalid, "still to be resolved"},
		"markers":     {&gitrepo.PathError{Path: "web/secret-name.env", Err: gitrepo.ErrConflictMarkers}, control.CodeInvalid, "conflict markers"},
		"head":        {gitrepo.ErrHeadMoved, control.CodeHeadMoved, "moved"},
	}
	for name, tc := range cases {
		err, ok := resolveAnswer(tc.err).(*control.Error)
		if !ok || err.Code != tc.code || !strings.Contains(err.Message, tc.text) || strings.Contains(err.Message, "secret-name") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
