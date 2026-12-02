package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/cli"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// TestEveryUnreachableMessageNamesTheDoctor reads the sources: each diagnostic of an unreachable service names
// 'qhost doctor' in its next step, which follows within a few lines.
func TestEveryUnreachableMessageNamesTheDoctor(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(src), "\n")
		for i, line := range lines {
			if !strings.Contains(line, "Code: output.CodeUnreachable") {
				continue
			}
			found++
			if !strings.Contains(strings.Join(lines[i:min(i+7, len(lines))], "\n"), "qhost doctor") {
				t.Errorf("%s:%d: the message does not name 'qhost doctor'", name, i+1)
			}
		}
	}
	if found < 10 {
		t.Fatalf("found only %d messages; the search is broken", found)
	}
}

func TestMessagesOfAServiceThatDoesNotRunNameTheDoctor(t *testing.T) {
	useDeploySetupDone(t)
	for name, err := range map[string]error{
		"deploy service": failureOf(client.ErrNotRunning),
		"host service":   hostFailure(client.ErrNotRunning),
		"remote":         failureOf(control.NewError(control.CodeRemote, "no route")),
	} {
		var f *cli.Failure
		if !errors.As(err, &f) || !strings.Contains(f.NextStep, "qhost doctor") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
