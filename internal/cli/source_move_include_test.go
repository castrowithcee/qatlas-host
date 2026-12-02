package cli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestSourceMovePassesTheChoiceToThePreviewAndMarksChoosableFiles(t *testing.T) {
	useFolderHost(t)
	res := movePreview()
	res.Excluded = append(res.Excluded, control.SourceExcluded{Path: "README.md", Reason: control.SourceExcludedNotReferenced, Selectable: true})
	var got control.SourceMoveArgs
	var mu sync.Mutex
	handlers := moveHandlers(res)
	handlers[control.SourceMoveCommand] = func(raw json.RawMessage) any {
		mu.Lock()
		defer mu.Unlock()
		_ = json.Unmarshal(raw, &got)
		out := res
		out.Path, out.Into = got.Path, got.Into
		if len(got.Include) > 0 {
			out.Excluded = out.Excluded[:1]
			out.PlannedFiles = append(slices.Clone(out.PlannedFiles), "README.md")
			out.Included = []control.SourceExcluded{{Path: "README.md", Reason: control.SourceExcludedNotReferenced}}
		}
		return out
	}
	startFakeService(t, handlers)

	_, stdout, _ := run(t, "source", "move", moveProject, "--into", moveInto)
	if !strings.Contains(stdout, "README.md: not-referenced (can be chosen with --include)") {
		t.Fatalf("the choosable file is not marked:\n%s", stdout)
	}
	_, stdout, _ = run(t, "source", "move", moveProject, "--into", moveInto, "--include", "README.md")
	if !slices.Equal(got.Include, []string{"README.md"}) || !strings.Contains(stdout, "INCLUDED        README.md: not-referenced (chosen)") {
		t.Fatalf("include = %v, output:\n%s", got.Include, stdout)
	}
}

func TestAskUnclearOffersAnUnusedFileThatMayBeChosen(t *testing.T) {
	res := control.SourceInspectResult{Excluded: []control.SourceExcluded{
		{Path: "README.md", Reason: control.SourceExcludedNotReferenced, Selectable: true},
		{Path: "notes/", Reason: control.SourceExcludedNotReferenced},
	}}
	useStdin(t, strings.NewReader("y\ny\n"))
	cmd := &cobra.Command{}
	cmd.SetErr(io.Discard)
	got, err := askUnclear(cmd, res)
	if err != nil || !slices.Equal(got, []string{"README.md"}) {
		t.Fatalf("chosen %v, %v", got, err)
	}
}

// shaped gives the preview of a move its bind mount and, when the test chose a file, that file as planned and chosen.
func (f *moveFake) shaped(p control.SourceMoveResult) control.SourceMoveResult {
	p.BindMounts = []string{"data"}
	if f.chosen != "" {
		p.PlannedFiles = append(slices.Clone(p.PlannedFiles), f.chosen)
		p.Included = []control.SourceExcluded{{Path: f.chosen, Reason: control.SourceExcludedNotReferenced}}
	}
	return p
}

func TestSourceMoveHandsTheChoiceToTheCommitOfTheFolder(t *testing.T) {
	f := startMove(t, func(f *moveFake) { f.chosen = "README.md" }, true)
	if err := os.WriteFile(filepath.Join(f.path, "README.md"), []byte("# demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, "source", "move", f.path, "--into", f.into, "--include", "README.md", "--yes", "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if !slices.Contains(f.recorded(), "commitREADME.md") {
		t.Fatalf("events = %v, the commit did not get the choice", f.recorded())
	}
}
