package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func heldSourceOf(id string, names ...string) control.HeldSource {
	src := control.HeldSource{Source: id, Path: "/opt/" + id, Starts: len(names), Digest: "digest-" + id,
		HeldInfo: control.HeldInfo{ID: "i", Since: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC), Count: len(names), Names: names,
			Limits: []string{control.StackLimitNew}}}
	for _, n := range names {
		src.Stacks = append(src.Stacks, control.HeldStack{Name: n, Folder: n})
	}
	return src
}

// heldHandlers answers as a deploy service that holds two stacks back.
func heldHandlers() fakeHandlers {
	src := heldSourceOf("stacks", "x", "y")
	limits := &control.StackLimits{MaxStacks: 256, MaxNew: 1}
	return fakeHandlers{
		control.StatusCommand: func(json.RawMessage) any {
			return control.StatusResult{Engine: control.EngineStatus{Limits: limits,
				Sources: []control.SourceStatus{{ID: "stacks", Path: "/opt/stacks", Held: &src.HeldInfo}}}}
		},
		control.HeldStacksCommand: func(json.RawMessage) any {
			return control.HeldStacksResult{Sources: []control.HeldSource{src}}
		},
		control.AdmitStacksCommand: func(raw json.RawMessage) any {
			var a control.AdmitStacksArgs
			if _ = json.Unmarshal(raw, &a); a.Digest == "older" {
				return control.NewError(control.CodeHeldChanged, "changed")
			}
			return control.AdmitStacksResult{Source: "stacks", Admitted: 2, Starts: 2}
		},
		control.StackLimitsShowCommand: func(raw json.RawMessage) any {
			var a control.StackLimitsShowArgs
			_ = json.Unmarshal(raw, &a)
			res := control.StackLimitsResult{StackLimits: *limits, Held: 2, Starts: 2}
			if a.Adding > 0 {
				res.Over = []control.StackLimitOver{{Limit: control.StackLimitNew, Max: 1, Count: a.Adding}}
			}
			return res
		},
		control.StackLimitsSetCommand: func(json.RawMessage) any { return control.StackLimitsResult{StackLimits: *limits} },
		control.DeployCommand:         func(json.RawMessage) any { return control.DeployResult{ID: "r", Stack: "x"} },
	}
}

func TestStatusAndStackListNameTheHeldStacks(t *testing.T) {
	h := heldHandlers()
	h[control.StacksListCommand] = func(json.RawMessage) any { return control.StacksResult{} }
	startFakeService(t, h)
	const want = "2 new stacks held back since 2030-01-02T03:04:05Z by the limit of new stacks at once (max-new 1)"
	if _, out, _ := run(t, "status"); !strings.Contains(out, want) || !strings.Contains(out, "qhost stack admit") {
		t.Errorf("status = %s", out)
	}
	if code, _, stderr := run(t, "stack", "list"); code != 0 || !strings.Contains(stderr, want) {
		t.Errorf("stack list: %d %s", code, stderr)
	}
}

func TestQuestionsNameHowManyStacksStart(t *testing.T) {
	replies := []engineReply[control.HeldStacksResult]{{value: control.HeldStacksResult{
		Sources: []control.HeldSource{heldSourceOf("a", "x", "y"), heldSourceOf("b", "y", "z")}}}}
	for _, tc := range []struct {
		source string
		names  []string
		want   string
	}{
		{"", nil, "Let 4 new stacks in past the limits? A run starts for 4 of them."},
		{"", []string{"x", "z"}, "Let 2 new stacks in past the limits? A run starts for 2 of them."},
		{"/opt/b", []string{"y"}, "Let 1 new stack in past the limits? A run starts for 1 of them."},
	} {
		list, err := admissions(replies, tc.source, tc.names)
		if err != nil || admitQuestion(list) != tc.want {
			t.Errorf("%s %v: %v, %v", tc.source, tc.names, list, err)
		}
	}
	for _, names := range [][]string{{"y"}, {"nope"}} {
		if _, err := admissions(replies, "", names); err == nil {
			t.Errorf("%v was admitted", names)
		}
	}
	got := limitsQuestion(control.StackLimitsResult{StackLimits: control.StackLimits{MaxStacks: 300, MaxNew: 20}, Held: 12, Starts: 12})
	if !strings.Contains(got, "Of the 12 new stacks held back, 12 start afterwards") {
		t.Errorf("question = %q", got)
	}
}

func TestChangesAboutHeldStacksNeedAnAnswer(t *testing.T) {
	f := startFakeService(t, heldHandlers())
	for _, args := range []string{"stack admit --all", "stack admit y", "stack limits set --max-new 5", "stack deploy x"} {
		code, _, stderr := run(t, strings.Fields(args)...)
		if code == 0 || !strings.Contains(stderr, "confirmation-required") {
			t.Errorf("%s: %d %q", args, code, stderr)
		}
	}
	if n := f.count(control.AdmitStacksCommand) + f.count(control.StackLimitsSetCommand) + f.count(control.DeployCommand); n != 0 {
		t.Fatalf("%d changes without --yes", n)
	}
	if code, out, stderr := run(t, "stack", "admit", "--all", "--yes", "--output", "json"); code != 0 || !strings.Contains(out, `"admitted"`) {
		t.Fatalf("admit: %d %s %s", code, out, stderr)
	}
	for _, args := range []string{"stack admit x --yes --expect-digest other", "stack admit --all --yes --source nope --expect-digest other"} {
		if code, _, stderr := run(t, strings.Fields(args)...); code == 0 {
			t.Errorf("%s was taken: %s", args, stderr)
		}
	}
	if code, _, stderr := run(t, strings.Fields("stack admit --all --source stacks --yes --expect-digest older")...); code == 0 || !strings.Contains(stderr, "held-changed: ") {
		t.Errorf("another list was let in: %d %s", code, stderr)
	}
	const over = "This goes over the limit of new stacks at once (1, at most 1)"
	if code, _, stderr := run(t, "stack", "deploy", "x", "--yes"); code != 0 || !strings.Contains(stderr, over) {
		t.Fatalf("deploy: %d %s", code, stderr)
	}
	if code, out, stderr := run(t, "stack", "held"); code != 0 || !strings.Contains(out, "max-new") {
		t.Fatalf("held: %d %s %s", code, out, stderr)
	}
}

// An older service knows neither the limits nor held back stacks: the actions that may go over a limit stay as they were.
func TestAnOlderServiceGivesNoNoteAboutLimits(t *testing.T) {
	unknown := func(json.RawMessage) any { return control.NewError(control.CodeUnknownCommand, "unknown command") }
	f := startFakeService(t, fakeHandlers{control.HeldStacksCommand: unknown, control.StackLimitsShowCommand: unknown,
		control.DeployCommand: func(json.RawMessage) any { return control.DeployResult{ID: "r", Stack: "x"} }})
	if code, _, stderr := run(t, "stack", "deploy", "x"); code != 0 || strings.Contains(stderr, "limit") {
		t.Fatalf("deploy: %d %s", code, stderr)
	}
	if got := overNote(t.Context(), 3); got != "" || f.count(control.StackLimitsShowCommand) != 1 {
		t.Fatalf("note = %q", got)
	}
}
