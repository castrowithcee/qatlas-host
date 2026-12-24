package cli

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

func asEuid(t *testing.T, uid int) {
	t.Helper()
	old := agentRootEuid
	agentRootEuid = func() int { return uid }
	t.Cleanup(func() { agentRootEuid = old })
}

func TestAgentAsRootRefusesChangeWithProposalKind(t *testing.T) {
	asEuid(t, 0)
	code, _, stderr := run(t, "stack", "settings", "remove", "web", "--agent", "--yes")
	if code != 1 || !strings.Contains(stderr, "agent-as-root") || !strings.Contains(stderr, "--kind stack-settings") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

func TestAgentAsRootRefusesStackSettingsSet(t *testing.T) {
	asEuid(t, 0)
	code, _, stderr := run(t, "stack", "settings", "set", "web", "--file", "settings.yaml", "--agent", "--yes")
	if code != 1 || !strings.Contains(stderr, "agent-as-root") || !strings.Contains(stderr, "--kind stack-settings") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

func TestAgentAsRootRefusesChangeWithoutKindAndNamesAPerson(t *testing.T) {
	asEuid(t, 0)
	code, _, stderr := run(t, "stack", "backup", "restore", "web", "20300101T000000Z-0000000a", "--agent", "--yes")
	if code != 1 || !strings.Contains(stderr, "agent-as-root") || !strings.Contains(stderr, "Ask a person") ||
		strings.Contains(stderr, "--kind") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

func TestAgentAsRootAllowsReadAndPropose(t *testing.T) {
	asEuid(t, 0)
	for _, args := range [][]string{
		{"stack", "list", "--agent"},
		{"proposal", "submit", "--kind", "window", "--agent"},
	} {
		_, _, stderr := run(t, args...)
		if strings.Contains(stderr, "agent-as-root") {
			t.Errorf("%v refused: %q", args, stderr)
		}
	}
}

func TestChangeWithoutAgentOrWithoutRootIsNotRefused(t *testing.T) {
	for _, tc := range []struct {
		uid  int
		args []string
	}{
		{0, []string{"stack", "restart", "web", "--yes"}},
		{1000, []string{"stack", "restart", "web", "--agent", "--yes"}},
	} {
		asEuid(t, tc.uid)
		_, _, stderr := run(t, tc.args...)
		if strings.Contains(stderr, "agent-as-root") {
			t.Errorf("%v refused: %q", tc.args, stderr)
		}
	}
}

// effectivePreRun returns the persistent pre-run that cobra runs for c: the nearest one of its parent chain.
func effectivePreRun(c *cobra.Command) func(*cobra.Command, []string) error {
	for p := c; p != nil; p = p.Parent() {
		if p.PersistentPreRunE != nil {
			return p.PersistentPreRunE
		}
	}
	return nil
}

// Every changing or root entry of the tool table is refused, so that an entry added later is covered.
func TestAgentAsRootCoversEveryChangingEntry(t *testing.T) {
	asEuid(t, 0)
	guarded := rootGuarded()
	for _, e := range tools.All() {
		if e.Class != tools.ClassChange && e.Class != tools.ClassRoot {
			continue
		}
		for _, line := range e.CLI {
			if !guarded[line] {
				t.Errorf("%q of %s is not guarded", line, e.Name)
			}
		}
	}
	root, _, _, err := newRoot()
	if err != nil {
		t.Fatal(err)
	}
	if err := root.PersistentFlags().Set("agent", "true"); err != nil {
		t.Fatal(err)
	}
	for line := range guarded {
		c, _, err := root.Find(strings.Fields(line))
		if err != nil || c == root || c.CommandPath() != "qhost "+line {
			t.Errorf("%q is no command of the tree", line)
			continue
		}
		pre := effectivePreRun(c)
		if pre == nil {
			t.Errorf("%q has no persistent pre-run", line)
			continue
		}
		var f *cli.Failure
		if err := pre(c, nil); !errors.As(err, &f) || f.Code != codeAgentAsRoot {
			t.Errorf("%q not refused: %v", line, err)
		}
	}
}

// proposalKinds reads the values of the ProposalKind constants from the source of the control package.
func proposalKinds(t *testing.T) []string {
	t.Helper()
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, "../control", func(fi fs.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, pkg := range pkgs {
		for _, f := range pkg.Files {
			for _, d := range f.Decls {
				g, ok := d.(*ast.GenDecl)
				if !ok || g.Tok != token.CONST {
					continue
				}
				for _, sp := range g.Specs {
					v := sp.(*ast.ValueSpec)
					for i, n := range v.Names {
						if !strings.HasPrefix(n.Name, "ProposalKind") || i >= len(v.Values) {
							continue
						}
						if lit, ok := v.Values[i].(*ast.BasicLit); ok {
							kinds = append(kinds, strings.Trim(lit.Value, `"`))
						}
					}
				}
			}
		}
	}
	if len(kinds) < 7 {
		t.Fatalf("found only %v", kinds)
	}
	return kinds
}

func TestProposalKindMappingCoversEveryKind(t *testing.T) {
	guarded := rootGuarded()
	var mapped []string
	for line, kinds := range proposalKindOf {
		if !guarded[line] {
			t.Errorf("%q maps to %v but is no changing line", line, kinds)
		}
		mapped = append(mapped, kinds...)
	}
	for _, k := range proposalKinds(t) {
		// The kind command has no changing command line: it only ever runs through proposal run. The kinds of a handover
		// and those of a device and a profile come from control stations alone, so no command line may send an agent to them.
		station := k == control.ProposalKindStationDevice || k == control.ProposalKindStationProfile || slices.Contains(control.HandoverProposalKinds(), k)
		if k != control.ProposalKindCommand && slices.Contains(mapped, k) == station {
			t.Errorf("kind %s: only from a control station %v, with a command line in proposalKindOf %v", k, station, !station)
		}
	}
}

// The terminal interface and the update call qhost without --agent, so the guard never meets them.
func TestInternalCallersDoNotPassAgent(t *testing.T) {
	for _, f := range []string{"tui.go", "selfupdate.go"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), `"--agent"`) {
			t.Errorf("%s passes --agent", f)
		}
	}
}
