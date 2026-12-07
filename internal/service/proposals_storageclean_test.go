package service

import (
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestStorageCleanProposalTakesNoMemberAndRunsNothingWhenSubmitted(t *testing.T) {
	h := serviceCmdHarness(t, true)
	info, err := h.submit(admin, control.ProposalKindStorageClean, `{}`)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := h.show(info.ID); err != nil || string(got.Content) != `{}` {
		t.Fatalf("show = %s, %v", got.Content, err)
	}
	for name, content := range map[string]string{"member": `{"engine":"system"}`, "null": `null`, "array": `[]`, "empty": ``, "trailing": `{} {}`} {
		t.Run(name, func(t *testing.T) {
			if _, err := h.submit(admin, control.ProposalKindStorageClean, content); codeOf(t, err) != control.CodeInvalid {
				t.Fatalf("err = %v", err)
			}
		})
	}
	// The deploy service keeps no proposal of a kind of the host service.
	for _, kind := range []string{control.ProposalKindHostStorageClean, control.ProposalKindHookRefresh} {
		if _, err := h.submit(admin, kind, `{}`); codeOf(t, err) != control.CodeInvalid {
			t.Fatalf("%s: err = %v", kind, err)
		}
	}
}
