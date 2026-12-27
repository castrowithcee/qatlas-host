package cli

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestStackStartAsksBeforeItCreatesContainersAnew(t *testing.T) {
	var got []bool
	startFakeService(t, fakeHandlers{
		control.StatusCommand: func(json.RawMessage) any { return control.StatusResult{} },
		control.StacksListCommand: func(json.RawMessage) any {
			return control.StacksResult{Stacks: []control.StackInfo{{Name: "web"}}}
		},
		control.StackStartCommand: func(raw json.RawMessage) any {
			var a control.StackActionArgs
			_ = json.Unmarshal(raw, &a)
			got = append(got, a.Recreate)
			if !a.Recreate {
				return control.NewError(control.CodeStartRecreates, "a network of the stack is gone")
			}
			return control.StackActionResult{Stack: "web", Action: "start"}
		},
	})
	for name, tc := range map[string]struct {
		args     []string
		terminal bool
		calls    []bool
		ok       bool
		stderr   string
	}{
		"--yes alone":          {args: []string{"--yes"}, calls: []bool{false}, stderr: "--recreate"},
		"--yes at a terminal":  {args: []string{"--yes"}, terminal: true, calls: []bool{false}, stderr: "--recreate"},
		"--yes and --recreate": {args: []string{"--yes", "--recreate"}, calls: []bool{true}, ok: true},
		"--recreate, no --yes": {args: []string{"--recreate"}, stderr: "--yes"},
	} {
		t.Run(name, func(t *testing.T) {
			got = nil
			if tc.terminal {
				useTerminalStdin(t, "y\n")
			}
			code, _, stderr := run(t, append([]string{"stack", "start", "web"}, tc.args...)...)
			if (code == 0) != tc.ok || len(got) != len(tc.calls) || len(got) > 0 && got[0] != tc.calls[0] || !strings.Contains(stderr, tc.stderr) {
				t.Fatalf("code %d, calls %v, stderr %q", code, got, stderr)
			}
		})
	}
}

func TestCreatingContainersAnewNeedsItsOwnAnswer(t *testing.T) {
	refusal := control.NewError(control.CodeStartRecreates, "a network of the stack is gone")
	declined := errors.New("declined")
	for name, tc := range map[string]struct {
		first, answer, want error
		calls               []bool
	}{
		"agreed":        {refusal, nil, nil, []bool{false, true}},
		"declined":      {refusal, declined, declined, []bool{false}},
		"nobody asked":  {refusal, errNotAsked, refusal, []bool{false}},
		"another cause": {declined, nil, declined, []bool{false}},
		"not needed":    {nil, declined, nil, []bool{false}},
	} {
		var calls []bool
		err := askedToRecreate(func(recreate bool) error {
			calls = append(calls, recreate)
			if recreate {
				return nil
			}
			return tc.first
		}, false, func() error { return tc.answer })
		if !errors.Is(err, tc.want) || !slices.Equal(calls, tc.calls) {
			t.Errorf("%s: %v, calls %v", name, err, calls)
		}
	}
}
