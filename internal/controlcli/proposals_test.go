package controlcli

import (
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/cli"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const coupledName = "198.51.100.7:2222"

func TestControlProposeFailuresNameTheNextStep(t *testing.T) {
	for code, want := range map[string]string{
		control.CodeControlAreaOff:     "sudo qhost area on control",
		control.CodeNotCoupled:         "qhost control hosts",
		control.CodeCoupledReadOnly:    "--role propose",
		control.CodeCoupledUnreachable: "SSH port",
		control.CodeCoupledTimeout:     "Nothing was proposed",
		control.CodeHostKeyMismatch:    "before you trust it",
		control.CodeCoupledRejected:    "was removed there",
		control.CodeCoupledInvalid:     "qhost doctor",
		control.CodeCoupledUnsupported: "Update qhost on that host",
		control.CodeCoupledRefused:     "qhost control proposals --host " + coupledName,
		control.CodeCoupledUnclear:     "before you send it again",
	} {
		var f *cli.Failure
		if err := coupledFailure(newFake(false, nil), control.NewError(code, "what happened"), coupledName); !errors.As(err, &f) || f.Message != "what happened" || !strings.Contains(f.NextStep, want) {
			t.Errorf("%s: %v, next step %q", code, err, f.NextStep)
		}
	}
}
