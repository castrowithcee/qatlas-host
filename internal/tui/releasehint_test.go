package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// releaseKnows lets the interface of version v1.2.3 look up releases, which answers st and err.
func releaseKnows(m *Model, st SelfUpdateStatus, err error) {
	m.prefs.ReleaseCheck = true
	m.selfCheck = func(context.Context) (SelfUpdateStatus, error) { return st, err }
}

var newerRelease = SelfUpdateStatus{Installed: "v1.2.3", Latest: "v1.3.0", Available: true}

// confirmInstall confirms the installation of the test recipe.
func confirmInstall(t *testing.T, m *Model) {
	t.Helper()
	markRecipe(t, m, recipes.TestRecipeName)
	send(m, "I", "ctrl+s", "y")
}

func TestInstallAsksAboutANewerReleaseAndInstallAnywayRunsIt(t *testing.T) {
	for lang, want := range map[i18n.Lang][]string{
		i18n.English: {"Qatlas Host v1.3.0 is available", "Update first", "Install anyway", "cancel"},
		i18n.German:  {"Qatlas Host v1.3.0 ist verfügbar", "Zuerst aktualisieren", "Trotzdem installieren"},
	} {
		m, f := softwareModel(t, lang, wideWidth, 40)
		releaseKnows(m, newerRelease, nil)
		confirmInstall(t, m)
		contains(t, m, want...)
		if len(f.reqs) != 0 {
			t.Fatalf("installed before the answer: %v", f.reqs)
		}
		send(m, "i")
		if len(applyActions(f)) != 1 {
			t.Fatalf("install anyway did not install: %v", f.reqs)
		}
	}
}

func TestCancelAndUpdateFirstDoNotInstall(t *testing.T) {
	m, f := softwareModel(t, i18n.English, wideWidth, 40)
	releaseKnows(m, newerRelease, nil)
	confirmInstall(t, m)
	send(m, "n")
	if m.modal != nil || len(f.reqs) != 0 {
		t.Fatalf("cancel: %v\n%s", f.reqs, m.render())
	}
	confirmInstall(t, m)
	send(m, "y")
	contains(t, m, "Update Qatlas Host from v1.2.3 to v1.3.0?")
	if len(applyActions(f)) != 0 {
		t.Fatalf("update first installed: %v", f.reqs)
	}
}

func TestInstallAsksNothingWithoutANewerRelease(t *testing.T) {
	for name, c := range map[string]struct {
		st  SelfUpdateStatus
		err error
		off bool
	}{
		"same":     {st: SelfUpdateStatus{Installed: "v1.2.3", Latest: "v1.2.3"}},
		"error":    {st: newerRelease, err: errors.New("no network")},
		"switched": {st: newerRelease, off: true},
	} {
		m, f := softwareModel(t, i18n.English, wideWidth, 40)
		releaseKnows(m, c.st, c.err)
		m.rel.off = c.off
		confirmInstall(t, m)
		if len(applyActions(f)) != 1 || strings.Contains(m.render(), "Install anyway") {
			t.Errorf("%s: %v\n%s", name, f.reqs, m.render())
		}
	}
}

func TestTheLookupBeforeAnInstallationRunsOnceAndOffTheLoop(t *testing.T) {
	m, _ := softwareModel(t, i18n.English, wideWidth, 40)
	calls := 0
	m.prefs.ReleaseCheck = true
	m.selfCheck = func(context.Context) (SelfUpdateStatus, error) { calls++; return newerRelease, nil }
	ran := func() tea.Cmd { return nil }
	cmd := m.beforeInstall(ran, nil)
	if cmd == nil || calls != 0 || m.modal != nil {
		t.Fatalf("the lookup blocked the interface: %d calls", calls)
	}
	drain(m, cmd)
	send(m, "n")
	m.beforeInstall(ran, nil)
	if calls != 1 || m.modal == nil {
		t.Fatalf("calls %d, dialog %v", calls, m.modal != nil)
	}
}

func TestCollectionAndSetupFileAskAboutANewerReleaseBeforeTheyInstall(t *testing.T) {
	m, f := collectionModel(t, i18n.English, wideWidth, 50, fakePackages{}, recipe.NewState())
	releaseKnows(m, newerRelease, nil)
	markRecipe(t, m, collectionPrefix+recipes.WebHostName)
	send(m, "I", "pick:next", "ctrl+s", "y")
	contains(t, m, "Qatlas Host v1.3.0 is available")
	if len(f.reqs) != 0 {
		t.Fatalf("the collection ran before the answer: %v", f.reqs)
	}
	send(m, "i")
	if !slices.ContainsFunc(f.reqs, func(r HostRequest) bool { return slices.Contains(r.Args, recipes.WebHostName) }) {
		t.Fatalf("requests %v", f.reqs)
	}

	st := openBasics(securedHost(24680))
	st.UFW, st.NoDeploy, st.Backend = true, true, "apt"
	m, f = setupModel(t, i18n.English, wideWidth, 120, 1001, &fakeSetup{st: st, login: 24680})
	releaseKnows(m, newerRelease, nil)
	pasteFile(t, m, setupFile(t, "recipes: [docker]"))
	send(m, "y")
	contains(t, m, "Qatlas Host v1.3.0 is available")
	if len(applyActions(f)) != 0 {
		t.Fatalf("the file ran before the answer: %v", f.reqs)
	}
	send(m, "i")
	if got := applyActions(f); !slices.Equal(got, []string{"recipe.install docker"}) {
		t.Fatalf("ran %q", got)
	}
}
