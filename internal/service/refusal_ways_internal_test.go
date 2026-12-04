package service

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
)

func wantWords(t *testing.T, name string, err error, words ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: no refusal", name)
	}
	for _, w := range words {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("%s: %q does not name %q", name, err, w)
		}
	}
}

func TestRefusalsNameTheirWay(t *testing.T) {
	_, _, noRepo := (&sourceSet{}).ownedStacks()
	wantWords(t, "no repository", noRepo, "qhost repo set", "qhost source add")
	wantWords(t, "no repository by engine", runsAnswer(engine.ErrNoRepo), "qhost repo set", "qhost source add")
	wantWords(t, "run active", runsAnswer(engine.ErrRunActive), "qhost stack runs")
	wantWords(t, "stack unreadable", runsAnswer(engine.ErrUnreadable), "qhost stack check")
	wantWords(t, "never deployed", engine.ErrNotDeployed, "qhost stack deploy")
	wantWords(t, "git unsafe", gitUnsafeAnswer(&gitrepo.UnsafeError{Reason: "example"}), "sudo qhost source secure")
	refused := &gitrepo.RemoteRejectedError{Reason: "(hook declined)"}
	wantWords(t, "commit refused", commitAnswer(refused), "qhost source remote")
	wantWords(t, "revert refused", revertAnswer(refused), "qhost source remote")
}

func TestOverlappingSourceNamesItsWay(t *testing.T) {
	set := &sourceSet{}
	conf := sourcesConfig{Sources: []sourceConfig{{ID: sourceID("/srv/example/stacks"), Path: "/srv/example/stacks"}}}
	_, err := set.newSourceConfig(conf, "", "/srv/example/stacks/inner")
	wantWords(t, "overlap", err, "qhost source remove")
}
