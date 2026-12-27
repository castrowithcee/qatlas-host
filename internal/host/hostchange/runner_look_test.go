package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// lookFixture adds an action whose commands depend on the state of the host and on the run, and one whose text depends
// on its secret input.
func lookFixture(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t, false)
	found := ""
	id := ""
	for _, d := range []Definition{
		{ID: "demo.follow", Plan: func(args []string, _ []byte) (Plan, error) {
			return Plan{Sentence: "Follow.", NotReversible: "demo", Commands: []Command{{Argv: []string{"demo-set", "beta", "<value>"}}},
				Capture: func(ctx context.Context) (json.RawMessage, error) {
					found, id = f.w.values["alpha"], EntryID(ctx)
					if found == "locked" {
						return nil, Refusef("alpha is locked")
					}
					return nil, nil
				},
				Resolve: func(context.Context) ([]Command, error) {
					return []Command{{Argv: []string{"demo-set", "beta", found}}, {Argv: []string{"demo-note", "/var/kept/" + id}}}, nil
				}}, nil
		}},
		{ID: "demo.key", WantsSecret: true, Plan: func(_ []string, secret []byte) (Plan, error) {
			return Plan{Sentence: "Add the key " + string(secret[:1]) + ".", NotReversible: "demo", Commands: []Command{{Argv: []string{"demo-login", "user1"}, Secret: secret}}}, nil
		}},
	} {
		if err := f.runner.Registry.Register(d); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func (f *fixture) entries(t *testing.T) int {
	t.Helper()
	list, err := f.journal.List()
	if err != nil {
		t.Fatal(err)
	}
	return len(list)
}

func TestLookShowsTheCommandsOfTheHostAsItIsAndRunsNothing(t *testing.T) {
	f, ctx := lookFixture(t), context.Background()
	shown, err := f.runner.Look(ctx, "demo.follow", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(displays(shown.Commands), ";"); got != "demo-set beta old;demo-note '/var/kept/<journal id>'" {
		t.Errorf("shown %q", got)
	}
	if len(f.w.calls) != 0 || f.entries(t) != 0 || shown.Capture != nil || shown.Resolve != nil {
		t.Errorf("ran %v, %d entries", f.w.calls, f.entries(t))
	}
	res, err := f.runner.ApplyShown(ctx, "demo.follow", nil, nil, shown)
	if err != nil || res.Entry.Result != ResultApplied || f.w.values["beta"] != "old" {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	f.w.values["alpha"] = "locked"
	var refused *RefusedError
	if _, err := f.runner.Look(ctx, "demo.follow", nil, nil); !errors.As(err, &refused) {
		t.Errorf("a refusal is found before the question: %v", err)
	}
}

func TestApplyShownRunsNothingWhenThePlanIsAnotherOne(t *testing.T) {
	f, ctx := lookFixture(t), context.Background()
	f.runner.OrderRevert = nil
	shown, err := f.runner.Look(ctx, "demo.follow", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.w.values["alpha"] = "newer"
	if _, err := f.runner.ApplyShown(ctx, "demo.follow", nil, nil, shown); !errors.Is(err, ErrPlanChanged) || len(f.w.calls) != 0 || f.entries(t) != 0 || len(f.audited) != 0 {
		t.Fatalf("error %v, ran %v, %d entries", err, f.w.calls, f.entries(t))
	}
	plan, err := f.runner.Look(ctx, "demo.set", []string{"alpha", "x"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, other := range map[string]func(*Plan){
		"sentence": func(p *Plan) { p.Sentence = "Set alpha." },
		"commands": func(p *Plan) { p.Commands = p.Commands[:1] },
		"deadline": func(p *Plan) { p.RevertAfter = MinRevertAfter },
	} {
		p := plan
		other(&p)
		if _, err := f.runner.ApplyShown(ctx, "demo.set", []string{"alpha", "x"}, nil, p); !errors.Is(err, ErrPlanChanged) || len(f.w.calls) != 0 {
			t.Errorf("another %s: error %v, ran %v", name, err, f.w.calls)
		}
	}
	// The lock is free again.
	if _, err := f.runner.ApplyShown(ctx, "demo.set", []string{"alpha", "x"}, nil, plan); err != nil {
		t.Error(err)
	}
}

func TestLookComparesASecretOnlyByItsPlaceholder(t *testing.T) {
	f, ctx := lookFixture(t), context.Background()
	secret := "x" + invented(t)
	shown, err := f.runner.Look(ctx, "demo.login", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res, err := f.runner.ApplyShown(ctx, "demo.login", nil, []byte(secret), shown); err != nil || res.Entry.Result != ResultApplied || f.w.secret != secret {
		t.Fatalf("%v", err)
	}
	if shown, err = f.runner.Look(ctx, "demo.key", nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := f.runner.ApplyShown(ctx, "demo.key", nil, []byte(secret), shown); !errors.Is(err, ErrPlanChanged) || strings.Contains(err.Error(), secret) {
		t.Fatalf("a text that the input decides was not shown yet: %v", err)
	}
	if shown, err = f.runner.Look(ctx, "demo.key", nil, []byte(secret)); err != nil {
		t.Fatal(err)
	}
	if string(shown.Commands[0].Secret) == secret {
		t.Error("the shown plan holds the secret")
	}
	if _, err := f.runner.ApplyShown(ctx, "demo.key", nil, []byte(secret), shown); err != nil {
		t.Error(err)
	}
}

func TestUndoShownRunsOnlyTheShownPlan(t *testing.T) {
	f, ctx := lookFixture(t), context.Background()
	res, err := f.runner.Apply(ctx, "demo.set", []string{"alpha", "new"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	calls := len(f.w.calls)
	shown, err := f.runner.LookUndo(ctx, res.Entry.ID)
	if err != nil || shown.Sentence != "Put alpha back." || len(f.w.calls) != calls {
		t.Fatalf("%+v %v", shown, err)
	}
	other := shown
	other.Commands = nil
	if _, err := f.runner.UndoShown(ctx, res.Entry.ID, other); !errors.Is(err, ErrPlanChanged) || len(f.w.calls) != calls {
		t.Fatalf("another plan: %v, ran %v", err, f.w.calls[calls:])
	}
	if undone, err := f.runner.UndoShown(ctx, res.Entry.ID, shown); err != nil || undone.Entry.Result != ResultApplied || f.w.values["alpha"] != "old" {
		t.Fatalf("%+v %v", undone.Entry, err)
	}
	if _, err := f.runner.LookUndo(ctx, res.Entry.ID); err == nil {
		t.Error("an undone change is offered again")
	}
}

func TestLookMakesNoKeyForTheMarkOfAContent(t *testing.T) {
	f := newFixture(t, false)
	dir := t.TempDir()
	if err := f.runner.Registry.Register(Definition{ID: "demo.write", WantsSecret: true, LooksWithoutSecret: true, Inverse: inverseFileWrite, Plan: planFileWrite}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.runner.Look(context.Background(), "demo.write", FileArgs(filepath.Join(dir, "a.txt")), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(f.journal.contentKeyPath()); !os.IsNotExist(err) {
		t.Errorf("the look made the key of the host: %v", err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("the look wrote %v", left)
	}
}
