package tui

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// overCases are the questions that name the limit a confirmed action goes over, each up to its open question.
func overCases(t *testing.T) map[string]func(b func(*fakeBackend)) *Model {
	files := func(prepare func(*fakeBackend), b *fakeBackend, ks ...string) *Model {
		prepare(b)
		m := newSettingsModel(t, b)
		send(m, ks...)
		return m
	}
	return map[string]func(func(*fakeBackend)) *Model{
		"add a clone as it is": func(p func(*fakeBackend)) *Model {
			return files(p, cloneBackend(), seq(addKeys(adoptDir), keys("y", "y"))...)
		},
		"add a folder of files": func(p func(*fakeBackend)) *Model {
			return files(p, foldersBackend(), addKeys(filesDir)...)
		},
		"take a foreign project over": func(p func(*fakeBackend)) *Model {
			return files(p, adoptBackend(localResult(foreignStack())), "go:containers", "n", "ctrl+s")
		},
		"move one project": func(p func(*fakeBackend)) *Model {
			b := moveBackend()
			p(b)
			m, _ := moveModel(t, i18n.English, b, false, wideWidth, 60, jsonOf(t, movePreview(nil)), "")
			toMoveChoice(m)
			send(m, "pick:next", "ctrl+s")
			return m
		},
		"move several projects": func(p func(*fakeBackend)) *Model {
			b := multiBackend()
			p(b)
			m := newTestModel(t, i18n.English, b, wideWidth, 60)
			personHost(m)
			m.root = (&fakeRoot{report: jsonOf(t, map[string]any{"into": moveSource, "projects": defaultPreviews()})}).hook()
			send(m, "go:containers", "M", "x", "Z")
			return m
		},
		"import a stack": func(p func(*fakeBackend)) *Model {
			b := importBackend(importPreviewOK(), nil)()
			p(b)
			m := newTestModel(t, i18n.English, b, wideWidth, 80)
			personHost(m)
			m.root = (&fakeRoot{report: appliedReport(hostchange.ActionStackImport)}).hook()
			send(m, "go:stacks", "Q")
			fillImportForm(m, "")
			send(m, "y")
			return m
		},
	}
}

// cloneBackend knows the deploy key of the clone, so adding it reaches the last question.
func cloneBackend() *fakeBackend {
	b := foldersBackend()
	b.dirKeys = map[string]control.KeyResult{adoptDir: {Fingerprint: fingerprint}}
	return b
}

func limitsAt(known, total, atOnce int) func(*fakeBackend) {
	return func(b *fakeBackend) {
		b.limitsBy = map[string]control.StackLimitsResult{"": {StackLimits: control.StackLimits{MaxStacks: total, MaxNew: atOnce},
			Defaults: demoLimits.Defaults, Highest: demoLimits.Highest, Known: known}}
	}
}

func TestAConfirmedActionNamesTheLimitItGoesOver(t *testing.T) {
	cases := overCases(t)
	maps.Copy(cases, overRecipeCases(t))
	for name, open := range cases {
		t.Run(name, func(t *testing.T) {
			m := open(limitsAt(20, 20, 10))
			screen := flat(m.render())
			if m.modal == nil {
				t.Fatalf("no question:\n%s", m.render())
			}
			if !strings.Contains(screen, "This goes over the limit of stacks in total (2") || !strings.Contains(screen, "at most 20). You can confirm it anyway.") {
				t.Fatalf("the question does not name the limit:\n%s", m.render())
			}
			if m := open(limitsAt(3, 20, 10)); m.modal == nil || strings.Contains(flat(m.render()), "goes over") {
				t.Fatalf("a question within the limits names one:\n%s", m.render())
			}
			old := open(func(b *fakeBackend) {
				if b.errs == nil {
					b.errs = map[string]error{}
				}
				b.errs["limits:"] = control.NewError(control.CodeUnknownCommand, "unknown command")
			})
			if old.modal == nil || toldFailure(old) != "" || strings.Contains(flat(old.render()), "goes over") {
				t.Fatalf("an older service changes the question:\n%s", old.render())
			}
		})
	}
}

func TestAnActionOverBothLimitsNamesBoth(t *testing.T) {
	m := newTestModel(t, i18n.English, foldersBackend(), wideWidth, heldRows)
	got := m.overText([]control.StackLimitOver{{Limit: control.StackLimitStacks, Max: 20, Count: 32}, {Limit: control.StackLimitNew, Max: 10, Count: 12}})
	want := "This goes over the limit of stacks in total (32, at most 20) and the limit of new stacks at once (12, at most 10). You can confirm it anyway."
	if got != want {
		t.Fatalf("%q, want %q", got, want)
	}
}

// The stacks of a repository that is not cloned yet are unknown, so its question names no limit.
func TestACloneAsksWithoutTheLimits(t *testing.T) {
	b := foldersBackend()
	b.dirKeys = map[string]control.KeyResult{cloneDir: {Fingerprint: fingerprint}}
	limitsAt(20, 20, 10)(b)
	m := newSettingsModel(t, b)
	send(m, seq(addKeys(cloneDir), keys("y"), typed(repoURL), keys("ctrl+s", "y"))...)
	if m.modal == nil || strings.Contains(flat(m.render()), "goes over") || b.called("limits") != 0 {
		t.Fatalf("the question of a clone asks for the limits:\n%s", m.render())
	}
}

func TestGoldenAddOverTheLimit(t *testing.T) {
	goldenScreens(t, "stacks.add.over", 30, func() *fakeBackend {
		b := cloneBackend()
		limitsAt(20, 20, 10)(b)
		return b
	}, seq(addKeys(adoptDir), keys("y", "y"))...)
}

func TestTheYesOverTheLimitStillAdds(t *testing.T) {
	b := foldersBackend()
	limitsAt(20, 20, 10)(b)
	m := newSettingsModel(t, b)
	send(m, seq(addKeys(filesDir), keys("y"))...)
	if !slices.ContainsFunc(b.sourceAdds, func(a control.SourceAddArgs) bool { return a.Path == filesDir }) {
		t.Fatalf("adds %+v:\n%s", b.sourceAdds, m.render())
	}
}
