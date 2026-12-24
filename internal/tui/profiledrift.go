package tui

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/host/profilehost"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// The comparison of the assigned profiles with the host, as the host service makes it without root: a line of the
// Overview while something differs, and on the Profiles page a line per building block with the change that fixes it.

// profileKey is the line of the Overview.
const profileKey = "hint:profile"

// ProfileCompare reads how the host differs from its assigned profiles; refresh compares now. A HostAlerts that
// implements it makes the Overview and the Profiles page show the differences.
type ProfileCompare interface {
	ProfileCompare(ctx context.Context, refresh bool) (control.ProfileCompareResult, error)
}

// ProfileCompare implements ProfileCompare.
func (h *HostChannel) ProfileCompare(ctx context.Context, refresh bool) (res control.ProfileCompareResult, err error) {
	err = client.Do(ctx, h.endpoint, client.CallTimeout, control.ProfileCompareCommand, control.ProfileCompareArgs{Refresh: refresh}, &res)
	return res, err
}

func readDrift(ctx context.Context, src ProfileCompare) (map[string]control.ProfileDrift, string) {
	res, err := src.ProfileCompare(ctx, true)
	if err != nil {
		return nil, err.Error()
	}
	return driftByBlock(res.Blocks), ""
}

func driftByBlock(blocks []control.ProfileDrift) map[string]control.ProfileDrift {
	drift := make(map[string]control.ProfileDrift, len(blocks))
	for _, d := range blocks {
		drift[d.Block] = d
	}
	return drift
}

// driftTexts are the differences the interface knows in both languages; any other is shown as the host service names it.
var driftTexts = map[string]kittui.TextID{
	profile.UpdatesOff: textDriftUpdatesOff, profile.UpdatesOn: textDriftUpdatesOn, profile.UpdatesUnsupported: textDriftUpdatesUnsupported,
}

// driftLines is the line of the comparison below the building block, none where there is no comparison.
func (m *Model) driftLines(block string, width int) []string {
	d, ok := m.set.profilePage.drift[block]
	if !ok {
		return nil
	}
	return m.comparedLines(d, width)
}

// comparedLines say how one building block compares with the host.
func (m *Model) comparedLines(d control.ProfileDrift, width int) []string {
	t, block := m.text, d.Block
	text, style, notes := kittui.Escape(d.Message), kittui.StyleHint, ""
	if block == "firewall" && (d.Status == string(profile.StatusFits) || d.Status == string(profile.StatusDiffers)) {
		text, notes = m.firewallDrift(d.Message)
	}
	switch profile.Status(d.Status) {
	case profile.StatusFits:
		text, style = t.Lookup(textDriftFits), kittui.StyleOK
	case profile.StatusDiffers:
		if block != "firewall" {
			text = m.differs(block, d.Message)
		}
		text, style = t.Lookup(textDriftDiffers, text), kittui.StyleWarn
		if len(d.Steps) == 0 {
			text += " " + t.Lookup(textDriftShownOnly)
		}
	case profile.StatusNeedsRoot:
		text = t.Lookup(textDriftNeedsRoot)
	case profile.StatusUnread:
		text, style = t.Lookup(textDriftUnread, text), kittui.StyleWarn
	}
	lines := m.wrapped(detailIndent+2, style, text, width)
	if notes != "" {
		lines = append(lines, m.wrapped(detailIndent+2, kittui.StyleHint, notes, width)...)
	}
	return lines
}

// differs translates the differences of every building block but the firewall.
func (m *Model) differs(block, message string) string {
	if id, known := driftTexts[message]; known {
		return m.text.Lookup(id)
	}
	switch block {
	case "admin", "recipes", "areas":
		return m.namedDrift(message)
	case "ssh":
		return m.sshDrift(message)
	}
	return kittui.Escape(message)
}

// namedDrift translates the differences that end in a name or key, of admin, recipes and areas; the reason why a recipe has no step
// is left to the Software page.
func (m *Model) namedDrift(message string) string {
	parts := strings.Split(message, "; ")
	for i, p := range parts {
		parts[i] = kittui.Escape(p)
		for prefix, id := range map[string]kittui.TextID{profile.RecipeMissing: textDriftRecipeMissing,
			profile.RecipeForeign: textDriftRecipeForeign, profile.RecipeByHand: textDriftRecipeByHand,
			profile.AreaOff: textDriftAreaOff, profile.AreaNeedsDocker: textDriftAreaDocker,
			profile.AdminUserMissing: textDriftAdminMissing, profile.AdminRightMissing: textDriftAdminRight,
			profile.AdminKeyMissing: textDriftAdminKey, profile.AdminByHand: textDriftAdminByHand} {
			if name, ok := strings.CutPrefix(p, prefix); ok {
				name, _, _ = strings.Cut(name, " (")
				parts[i] = m.text.Lookup(id, kittui.Escape(name))
			}
		}
	}
	return strings.Join(parts, ", ")
}

// driftStep is the next change that brings the host to its profiles, with its building block.
func (m *Model) driftStep() (profile.Source, control.ProfileStep, bool) {
	for _, b := range m.set.profilePage.eff.Blocks {
		if d := m.set.profilePage.drift[b.Block]; len(d.Steps) > 0 {
			return b, d.Steps[0], true
		}
	}
	return profile.Source{}, control.ProfileStep{}, false
}

// askDrift asks for that change with its exact commands. Each change is asked on its own; the page then compares again
// and offers the next one.
func (m *Model) askDrift() tea.Cmd {
	b, step, ok := m.driftStep()
	if !ok {
		return nil
	}
	if len(m.rev.list) > 0 {
		// A change that runs could hold up the take-back of the one that waits.
		text := m.text.Lookup(textDriftOrderOpen)
		if i := slices.IndexFunc(m.rev.list, func(o roothelper.OpenOrder) bool { return o.Unfinished }); i >= 0 {
			text = m.unfinishedText(m.rev.list[i].At)
		}
		m.warn(text)
		return m.readRevert()
	}
	if step.Password {
		m.openDriftPassword(b, step)
		return nil
	}
	var brings []recipe.Recipe
	if step.Action == hostchange.ActionRecipeInstall && len(step.Args) > 0 {
		rec, _ := recipes.Default().Get(step.Args[0])
		brings = append(brings, rec)
	}
	return m.withRecipesOver(brings, func(over []kittui.DialogLine) tea.Cmd {
		m.askDriftStep(b, step, "", nil, over...)
		return nil
	})
}

// askDriftStep asks for one step; password is that of a step that needs one and f the form that took it. more ends what
// the question says first.
func (m *Model) askDriftStep(b profile.Source, step control.ProfileStep, password string, f *settingsForm, more ...kittui.DialogLine) bool {
	t := m.text
	what := textWhatDrift
	if m.set.profilePage.byRoot && m.euid() != 0 {
		what = textWhatDriftRoot
	}
	lead := append([]kittui.DialogLine{{Text: t.Lookup(what), Style: kittui.StyleHint}}, m.stepLead(step)...)
	lead = append(lead, more...)
	if step.Action == hostchange.ActionSSHPort {
		lead = append(lead, kittui.DialogLine{Text: t.Lookup(textAskSSHPort, step.Args[0])})
	}
	secret, err := profilehost.Input(profileStep(step), []byte(password))
	if err != nil {
		m.failure = t.Lookup(kittui.TextError, err.Error())
		return false
	}
	a := hostAsk{id: step.Action, args: step.Args, secret: secret,
		question: t.Lookup(textAskDrift, b.Block, m.layerLabel(b.Layer)),
		lead:     lead,
		then:     func(bool) tea.Cmd { return m.matched() }}
	m.sshStep(step, &a)
	m.firewallStep(step, &a)
	if password != "" {
		a.mask = [][]byte{[]byte(password)}
	}
	if b.Block == "admin" {
		a.note = t.Lookup(textHostPowerNote)
	}
	return m.askHost(a, f)
}

// stepLead is what a person must know of a step beside its commands.
func (m *Model) stepLead(step control.ProfileStep) []kittui.DialogLine {
	var lead []kittui.DialogLine
	if step.Action == hostchange.ActionAreaOn && slices.Contains(step.Args, hostchange.OptionEnableDeploy) {
		lead = append(lead, kittui.DialogLine{Text: m.text.Lookup(textRcpEnableDeploy), Style: kittui.StyleWarn})
	}
	return append(lead, m.stepKeyLines(step)...)
}

// profileHint is the line of the Overview while the host differs from its profiles or they cannot be compared.
func (m *Model) profileHint() []ovLine {
	var names []string
	for _, d := range m.alerts.profile.Blocks {
		if d.Status == string(profile.StatusDiffers) {
			names = append(names, d.Block)
		}
	}
	t := m.text
	word := t.Lookup(textOvProfileWord, kittui.Escape(strings.Join(names, ", ")))
	if m.alerts.profile.Problem != "" {
		word = t.Lookup(textOvProfileProblem)
	} else if len(names) == 0 {
		return nil
	}
	return []ovLine{{key: profileKey, label: t.Lookup(textOvProfileLabel), word: m.styles.Glyph(kittui.GlyphWarning) + " " + word,
		tone: kittui.StyleWarn, area: areaSettings}}
}

const (
	textDriftFits               kittui.TextID = "drift.fits"
	textDriftDiffers            kittui.TextID = "drift.differs"
	textDriftShownOnly          kittui.TextID = "drift.shownonly"
	textDriftNeedsRoot          kittui.TextID = "drift.needsroot"
	textDriftUnread             kittui.TextID = "drift.unread"
	textDriftNoAnswer           kittui.TextID = "drift.noanswer"
	textDriftUpdatesOff         kittui.TextID = "drift.updates.off"
	textDriftUpdatesOn          kittui.TextID = "drift.updates.on"
	textDriftUpdatesUnsupported kittui.TextID = "drift.updates.unsupported"
	textDriftRecipeMissing      kittui.TextID = "drift.recipe.missing"
	textDriftRecipeForeign      kittui.TextID = "drift.recipe.foreign"
	textDriftRecipeByHand       kittui.TextID = "drift.recipe.byhand"
	textDriftAreaOff            kittui.TextID = "drift.area.off"
	textDriftAreaDocker         kittui.TextID = "drift.area.docker"
	textKeyProfileApply         kittui.TextID = "key.profileapply"
	textAskDrift                kittui.TextID = "ask.drift"
	textWhatDrift               kittui.TextID = "what.drift"
	textOvProfileLabel          kittui.TextID = "overview.profilelabel"
	textOvProfileWord           kittui.TextID = "overview.profileword"
	textOvProfileProblem        kittui.TextID = "overview.profileproblem"
)

func profileDriftEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textDriftFits:               "The host matches.",
		textDriftDiffers:            "The host differs: %s.",
		textDriftShownOnly:          "Qatlas Host only shows this and has no change for it.",
		textDriftNeedsRoot:          "Only root can read this. Compare with sudo to see it.",
		textDriftUnread:             "Not compared: %s",
		textDriftNoAnswer:           "The host service did not compare the profiles with the host: %s",
		textDriftUpdatesOff:         "automatic updates are off",
		textDriftUpdatesOn:          "automatic updates are on, the profile wants them off",
		textDriftUpdatesUnsupported: "this host has no package manager with automatic updates that Qatlas Host knows",
		textDriftRecipeMissing:      "recipe %s is missing",
		textDriftRecipeForeign:      "recipe %s is there without Qatlas Host",
		textDriftRecipeByHand:       "recipe %s is set up under Software > Recipes",
		textDriftAreaOff:            "purpose area %s is off",
		textDriftAreaDocker:         "purpose area %s needs Docker first: install the recipe docker under Software > Recipes",
		textKeyProfileApply:         "match host",
		textAskDrift:                "Bring %s on this host to the profile of the layer %s?",
		textWhatDrift:               "This is one change of the host. The page then compares again and offers the next difference.",
		textOvProfileLabel:          "Profile",
		textOvProfileWord:           "the host differs: %s",
		textOvProfileProblem:        "the assigned profiles cannot be merged",
	}
}

func profileDriftGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textDriftFits:               "Der Host stimmt überein.",
		textDriftDiffers:            "Der Host weicht ab: %s.",
		textDriftShownOnly:          "Qatlas Host zeigt das nur an und hat keine Änderung dafür.",
		textDriftNeedsRoot:          "Das kann nur root lesen. Vergleiche mit sudo, um es zu sehen.",
		textDriftUnread:             "Nicht verglichen: %s",
		textDriftNoAnswer:           "Der Host-Dienst hat die Profile nicht mit dem Host verglichen: %s",
		textDriftUpdatesOff:         "automatische Updates sind aus",
		textDriftUpdatesOn:          "automatische Updates sind an, das Profil will sie aus",
		textDriftUpdatesUnsupported: "dieser Host hat keine Paketverwaltung mit automatischen Updates, die Qatlas Host kennt",
		textDriftRecipeMissing:      "Rezept %s fehlt",
		textDriftRecipeForeign:      "Rezept %s ist ohne Qatlas Host vorhanden",
		textDriftRecipeByHand:       "Rezept %s wird unter Software > Rezepte eingerichtet",
		textDriftAreaOff:            "Zweckbereich %s ist aus",
		textDriftAreaDocker:         "Zweckbereich %s braucht zuerst Docker: Rezept docker unter Software > Rezepte installieren",
		textKeyProfileApply:         "Host angleichen",
		textAskDrift:                "%s auf diesem Host an das Profil der Ebene %s angleichen?",
		textWhatDrift:               "Das ist eine einzelne Änderung am Host. Danach vergleicht die Seite neu und bietet die nächste Abweichung an.",
		textOvProfileLabel:          "Profil",
		textOvProfileWord:           "der Host weicht ab: %s",
		textOvProfileProblem:        "die zugewiesenen Profile lassen sich nicht zusammenführen",
	}
}
