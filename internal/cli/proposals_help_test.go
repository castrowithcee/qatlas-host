package cli

import (
	"regexp"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/helptopics"
	"github.com/castrowithcee/qatlas-host/internal/host/hostproposal"
)

// The help on proposals tells an agent which actions it cannot propose; it must name every action the check refuses.
func TestProposalsHelpNamesEveryActionThatCannotBeProposed(t *testing.T) {
	var full string
	for _, topic := range helptopics.All() {
		if topic.Name == "proposals" {
			full = topic.Full
		}
	}
	if full == "" {
		t.Fatal("no help topic proposals")
	}
	for _, action := range hostproposal.NotProposable() {
		if !regexp.MustCompile(`[ ,]` + regexp.QuoteMeta(action) + `[ ,.]`).MatchString(full) {
			t.Errorf("qhost help proposals does not name %s among the actions that cannot be proposed", action)
		}
	}
}
