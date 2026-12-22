package cli

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/controlcli"
	"github.com/castrowithcee/qatlas-host/internal/helptopics"
)

// TestTheProgramForMacOSNamesEveryCommandItLacks keeps the lists of controlcli in step with the tree of qhost: a command
// that is added there must be named for macOS, or it answers as unknown.
func TestTheProgramForMacOSNamesEveryCommandItLacks(t *testing.T) {
	root, program, _, err := newRoot()
	if err != nil {
		t.Fatal(err)
	}
	topics := map[string]bool{}
	for _, topic := range helptopics.All() {
		topics[topic.Name] = true
	}
	var top, control []string
	for _, c := range root.Commands() {
		switch {
		case topics[c.Name()] || c.Name() == "version" || c.Name() == "help" || c.Name() == "completion" || c.Name() == "tui":
		case c.Name() == "control":
			for _, sub := range c.Commands() {
				control = append(control, sub.Name())
			}
		default:
			top = append(top, c.Name())
		}
	}
	var own []string
	for _, c := range controlcli.Commands(program, controlcli.Env{}) {
		own = append(own, c.Name())
	}
	slices.Sort(top)
	slices.Sort(control)
	if want := slices.Sorted(slices.Values(controlcli.HostCommands)); !slices.Equal(top, want) {
		t.Errorf("top level commands of a host: %v\nthe program for macOS lacks: %v", top, want)
	}
	if want := slices.Sorted(slices.Values(append(own, controlcli.HostControlCommands...))); !slices.Equal(control, want) {
		t.Errorf("commands of control: %v\nthe program for macOS has: %v", control, want)
	}
}
