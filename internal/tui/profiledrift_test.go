package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

type fakeCompare struct {
	res   control.ProfileCompareResult
	err   error
	fresh int
}

func (f *fakeCompare) ProfileCompare(_ context.Context, refresh bool) (control.ProfileCompareResult, error) {
	if refresh {
		f.fresh++
	}
	return f.res, f.err
}

func drift(block string, status profile.Status, message string, steps ...control.ProfileStep) control.ProfileDrift {
	return control.ProfileDrift{Block: block, Layer: "base", Status: string(status), Message: message, Steps: steps}
}

// driftModel is the Profiles page over a host that differs from the base profile as blocks say. The change it offers
// removes the profile of the base.
func driftModel(t *testing.T, lang i18n.Lang, src *fakeCompare) (*Model, *fakeRoot) {
	t.Helper()
	m, f, _ := profileModel(t, lang, map[profile.Layer]string{profile.LayerBase: profileBaseText})
	m.alerts.compare = src
	send(m, "R")
	return m, f
}

func TestProfilesPageNamesWhereTheHostDiffersAndWhatIsOnlyShown(t *testing.T) {
	step := control.ProfileStep{Action: hostchange.ActionProfileUnassign, Args: []string{"base"}}
	for _, tt := range []struct {
		lang i18n.Lang
		want []string
	}{
		{i18n.English, []string{"The host differs: automatic updates are off.", "Not compared: demo", "match host"}},
		{i18n.German, []string{"Der Host weicht ab: automatische Updates sind aus.", "Nicht verglichen: demo", "Host angleichen"}},
	} {
		src := &fakeCompare{res: control.ProfileCompareResult{Blocks: []control.ProfileDrift{
			drift("updates", profile.StatusDiffers, profile.UpdatesOff, step), drift("recipes", profile.StatusUnread, "demo")}}}
		m, _ := driftModel(t, tt.lang, src)
		contains(t, m, tt.want...)
		if src.fresh == 0 {
			t.Error("the page did not ask for a new comparison")
		}
	}
	m, _ := driftModel(t, i18n.English, &fakeCompare{res: control.ProfileCompareResult{Blocks: []control.ProfileDrift{
		drift("updates", profile.StatusDiffers, profile.UpdatesOn), drift("recipes", profile.StatusFits, "fits")}}})
	contains(t, m, "only shows this", "The host matches.")
	if strings.Contains(shown(m), "match host") {
		t.Errorf("a change is offered for a difference without one:\n%s", m.render())
	}
	m, _ = driftModel(t, i18n.English, &fakeCompare{err: errors.New("demo failure")})
	contains(t, m, "The profiles are not compared with the host.", "demo failure", "updates, from the layer Base")
}

func TestProfilesPageAsksBeforeItBringsTheHostToTheProfileAndComparesAgain(t *testing.T) {
	src := &fakeCompare{res: control.ProfileCompareResult{Blocks: []control.ProfileDrift{
		drift("updates", profile.StatusDiffers, profile.UpdatesOff, control.ProfileStep{Action: hostchange.ActionProfileUnassign, Args: []string{"base"}})}}}
	m, f := driftModel(t, i18n.English, src)
	f.report = appliedReport(hostchange.ActionProfileUnassign)
	send(m, "e")
	if m.modal == nil || !strings.Contains(flat(m.render()), "Bring updates on this host to the profile of the layer") || len(f.reqs) != 0 {
		t.Fatalf("no question, or something ran before it:\n%s", m.render())
	}
	before := src.fresh
	send(m, "y")
	args := f.lastArgs(t)
	if want := []string{hostchange.ActionProfileUnassign, "base"}; !slices.Equal(args[len(args)-2:], want) {
		t.Fatalf("arguments %q", args)
	}
	if src.fresh == before {
		t.Error("the page did not compare again after the change")
	}
}

func TestOverviewNamesADifferenceFromTheProfilesAndOpensThePage(t *testing.T) {
	m := overviewModel(t, i18n.English, wideWidth, overviewRows)
	alertsMsg{alertsRead{profileRead: true, profile: control.ProfileCompareResult{Blocks: []control.ProfileDrift{
		drift("updates", profile.StatusFits, "fits"), drift("recipes", profile.StatusUnread, "demo")}}}}.applyTo(m)
	if h := m.hostHints(); len(h) != 0 {
		t.Fatalf("a host that matches is named: %+v", h)
	}
	alertsMsg{alertsRead{profileRead: true, profile: control.ProfileCompareResult{Blocks: []control.ProfileDrift{
		drift("updates", profile.StatusDiffers, profile.UpdatesOff)}}}}.applyTo(m)
	if h := m.hostHints(); len(h) != 1 || !strings.Contains(h[0].word, "the host differs: updates") {
		t.Fatalf("hints %+v", h)
	}
	if !strings.Contains(flat(m.render()), "the host differs: updates") {
		t.Fatalf("the Overview does not show it:\n%s", m.render())
	}
	i := slices.IndexFunc(m.ov.items, func(it ovItem) bool { return it.key == profileKey })
	m.ov.pick(i)
	m.overviewOpen()
	if m.area != areaSettings || m.tabArea() != areaHost || m.set.page != pageProfiles {
		t.Fatalf("opened %s/%s", m.area, m.set.page)
	}
}

func TestProfilesPageNamesTheRecipesThatDifferAndWhereToSetThemUp(t *testing.T) {
	message := profile.RecipeMissing + "docker; " + profile.RecipeForeign + "tmux; " + profile.RecipeByHand + "netbird (demo reason)"
	for _, tt := range []struct {
		lang i18n.Lang
		want []string
	}{
		{i18n.English, []string{"recipe docker is missing", "recipe tmux is there without Qatlas Host", "recipe netbird is set up under Software > Recipes"}},
		{i18n.German, []string{"Rezept docker fehlt", "Rezept tmux ist ohne Qatlas Host vorhanden", "Rezept netbird wird unter Software > Rezepte eingerichtet"}},
	} {
		m, _ := driftModel(t, tt.lang, &fakeCompare{res: control.ProfileCompareResult{Blocks: []control.ProfileDrift{
			drift("recipes", profile.StatusDiffers, message)}}})
		m.set.profilePage.eff.Blocks = []profile.Source{{Block: "recipes", Layer: profile.LayerBase}}
		text := strings.Join(m.driftLines("recipes", 400), " ")
		for _, w := range tt.want {
			if !strings.Contains(text, w) {
				t.Errorf("%q is missing in %q", w, text)
			}
		}
	}
}

func TestProfilesPageNamesAnAreaThatIsOffInBothLanguages(t *testing.T) {
	for lang, want := range map[i18n.Lang]string{i18n.English: "purpose area deploy is off", i18n.German: "Zweckbereich deploy ist aus"} {
		m, _ := driftModel(t, lang, &fakeCompare{res: control.ProfileCompareResult{Blocks: []control.ProfileDrift{
			drift("areas", profile.StatusDiffers, profile.AreaOff+"deploy")}}})
		m.set.profilePage.eff.Blocks = []profile.Source{{Block: "areas", Layer: profile.LayerBase}}
		if text := strings.Join(m.driftLines("areas", 400), " "); !strings.Contains(text, want) {
			t.Errorf("%q is missing in %q", want, text)
		}
	}
}
