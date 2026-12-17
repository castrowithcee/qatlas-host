package tools

import (
	"regexp"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/jsonschema"
)

var entryName = regexp.MustCompile(`^[a-z][a-z0-9]*(\.[a-z][a-z0-9-]*)*$`)

func TestEveryEntryIsWellFormed(t *testing.T) {
	seen := map[string]bool{}
	commands := map[string]bool{}
	for _, e := range All() {
		if !entryName.MatchString(e.Name) {
			t.Errorf("name %q is not a command name", e.Name)
		}
		if seen[e.Name] {
			t.Errorf("name %q is twice in the table", e.Name)
		}
		seen[e.Name] = true
		if e.Description == "" {
			t.Errorf("%s has no description", e.Name)
		}
		switch e.Class {
		case ClassRead, ClassPropose, ClassChange, ClassRoot:
		default:
			t.Errorf("%s has class %q", e.Name, e.Class)
		}
		switch e.Scope {
		case ScopeHost, ScopeDeploy, ScopeStack:
		default:
			t.Errorf("%s has scope %q", e.Name, e.Scope)
		}
		switch e.Exec {
		case ExecLocal:
			if e.Command != "" {
				t.Errorf("%s is local and names the command %q", e.Name, e.Command)
			}
			if e.Class == ClassPropose || e.Class == ClassChange {
				t.Errorf("%s is local with class %s: a local function is read or root", e.Name, e.Class)
			}
		case ExecHostService, ExecDeployService:
			if e.Command == "" {
				t.Errorf("%s runs in a service and names no command", e.Name)
			}
			if e.Class == ClassRoot {
				t.Errorf("%s is a service command with class root", e.Name)
			}
			key := string(e.Exec) + "/" + e.Command
			if commands[key] {
				t.Errorf("command %s is twice in the table", key)
			}
			commands[key] = true
		default:
			t.Errorf("%s has execution %q", e.Name, e.Exec)
		}
		if e.Call != nil && (e.Exec != ExecLocal || e.Class != ClassRead) {
			t.Errorf("%s carries a call but is not a local read function", e.Name)
		}
		if len(e.Schema) == 0 {
			t.Errorf("%s has no schema", e.Name)
		}
	}
}

func TestEverySchemaIsValid(t *testing.T) {
	for _, e := range All() {
		if err := jsonschema.CheckSchema(e.Schema); err != nil {
			t.Errorf("%s: %v", e.Name, err)
		}
	}
}

func TestSchemasAcceptAndRefuseArguments(t *testing.T) {
	e, ok := Lookup("stack.start")
	if !ok {
		t.Fatal("stack.start is not in the table")
	}
	if err := jsonschema.ValidateJSON(e.Schema, []byte(`{"stack":"demo"}`)); err != nil {
		t.Errorf("valid arguments refused: %v", err)
	}
	for _, bad := range []string{`{}`, `{"stack":1}`, `{"stack":"demo","extra":true}`} {
		if err := jsonschema.ValidateJSON(e.Schema, []byte(bad)); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

// The reveal argument of container.get is for the TUI; the schema must refuse it so MCP cannot ask for the
// unmasked health check.
func TestContainerGetRefusesRevealArgument(t *testing.T) {
	e, ok := Lookup("container.get")
	if !ok {
		t.Fatal("container.get is not in the table")
	}
	if err := jsonschema.ValidateJSON(e.Schema, []byte(`{"name":"demo"}`)); err != nil {
		t.Errorf("valid arguments refused: %v", err)
	}
	if err := jsonschema.ValidateJSON(e.Schema, []byte(`{"name":"demo","reveal":true}`)); err == nil {
		t.Error("reveal accepted")
	}
}

// The force argument of source.commit overrides a lock and is for root in the CLI and TUI only; the schema must
// refuse it so MCP cannot ask for it.
func TestSourceCommitRefusesForceArgument(t *testing.T) {
	e, ok := Lookup("source.commit")
	if !ok {
		t.Fatal("source.commit is not in the table")
	}
	args := `{"path":"/srv/stacks","files":["web/.env"],"head":"` + strings.Repeat("a", 40) + `"`
	if err := jsonschema.ValidateJSON(e.Schema, []byte(args+`}`)); err != nil {
		t.Errorf("valid arguments refused: %v", err)
	}
	if err := jsonschema.ValidateJSON(e.Schema, []byte(args+`,"force":true}`)); err == nil {
		t.Error("force accepted")
	}
}

// Only a person removes a stack: the schema must refuse what the service needs to do it, so MCP cannot ask for it.
func TestStackRemoveRefusesTheConfirmation(t *testing.T) {
	e, ok := Lookup("stack.remove")
	if !ok {
		t.Fatal("stack.remove is not in the table")
	}
	for _, bad := range []string{`{"stack":"demo","confirm":"demo"}`, `{"stack":"demo","fingerprint":"x"}`} {
		if err := jsonschema.ValidateJSON(e.Schema, []byte(bad)); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

// The history of the container metrics is readable over MCP, in the scope of its stack.
func TestContainerStatsIsAReadOfTheStack(t *testing.T) {
	e, ok := Lookup("container.stats")
	if !ok || e.Class != ClassRead || e.Scope != ScopeStack || e.Description == "" || len(e.CLI) != 1 || e.CLI[0] != "container stats" {
		t.Fatalf("entry = %+v, %v", e, ok)
	}
	if err := jsonschema.ValidateJSON(e.Schema, []byte(`{"stack":"demo","seconds":604800}`)); err != nil {
		t.Errorf("valid arguments refused: %v", err)
	}
	for _, bad := range []string{`{}`, `{"stack":"demo"}`, `{"stack":"demo","seconds":"7d"}`, `{"stack":"demo","seconds":3600,"x":1}`} {
		if err := jsonschema.ValidateJSON(e.Schema, []byte(bad)); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}
