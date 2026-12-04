package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

func TestHostApplyNamesTheOptionThatLiftsARefusal(t *testing.T) {
	f := newChangeFixture(t, 0)
	err := changeEnv.registry().Register(hostchange.Definition{
		ID: "demo.inexact",
		Plan: func([]string, []byte) (hostchange.Plan, error) {
			return hostchange.Plan{
				Sentence: "Inexact change.", NotReversible: "demo", Commands: []hostchange.Command{{Argv: []string{"demo-set", "inexact", "x"}}},
				Capture: func(context.Context) (json.RawMessage, error) {
					return nil, hostchange.RefusePermanentf("demo-user could not be undone exactly")
				},
			}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	code, out, errOut := run(t, "host", "apply", "demo.inexact", "--confirm", "--output", "json")
	m := decode(t, out)
	if code != 1 || m["result"] != "refused" || m["override"] != "permanent" || len(f.w.calls) != 0 {
		t.Fatalf("code %d %v", code, m)
	}
	if !strings.Contains(errOut, "option permanent") {
		t.Errorf("the next step does not name the option: %q", errOut)
	}
	_, out, _ = run(t, "host", "apply", "demo.guard", "--confirm", "--output", "json")
	if m := decode(t, out); m["override"] != "" {
		t.Errorf("a protection names an override: %v", m)
	}
}
