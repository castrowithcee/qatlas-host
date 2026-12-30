package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// glyphSet holds the glyphs the screens of one value of the preference show.
type glyphSet struct {
	logo  string
	areas map[kittui.AreaID]string
}

func glyphsOf(value string) glyphSet {
	set := glyphSet{logo: logoFor(value), areas: map[kittui.AreaID]string{}}
	for _, icon := range icons.General() {
		for id, name := range areaIcons {
			if icon.Name == name && value == uiprefs.IconsNerdFont {
				set.areas[id] = icon.NerdFont
			} else if icon.Name == name {
				set.areas[id] = icon.Symbol
			}
		}
	}
	return set
}

// allIcons are the glyphs of every set; none has none.
func allIcons() map[string]glyphSet {
	return map[string]glyphSet{uiprefs.IconsUnicode: glyphsOf(uiprefs.IconsUnicode), uiprefs.IconsNerdFont: glyphsOf(uiprefs.IconsNerdFont)}
}

func TestIconSetsPassTheKitChecks(t *testing.T) {
	for name, set := range allIcons() {
		if set.logo == "" || len(set.areas) != len(areas()) {
			t.Fatalf("%s: logo %q and %d area icons, want a logo and %d", name, set.logo, len(set.areas), len(areas()))
		}
		spec := kittui.FrameSpec{Product: tuiparts.ProductName, Icon: set.logo, Areas: areas()}
		if err := kittui.CheckFrame(spec); err != nil {
			t.Errorf("%s: CheckFrame: %v", name, err)
		}
		if err := kittui.CheckAreas(areas()); err != nil {
			t.Errorf("%s: CheckAreas: %v", name, err)
		}
		for id, glyph := range set.areas {
			if err := kittui.CheckIcon(glyph); err != nil {
				t.Errorf("%s: area %s: %v", name, id, err)
			}
		}
	}
}

func TestIconSetsAreDistinct(t *testing.T) {
	for name, set := range allIcons() {
		seen := map[string]bool{set.logo: true}
		for id, glyph := range set.areas {
			if seen[glyph] {
				t.Errorf("%s: the icon of %s is used twice", name, id)
			}
			seen[glyph] = true
		}
	}
}

// iconsOn reports whether the screen shows a glyph of any set.
func iconsOn(screen string) bool {
	for _, set := range allIcons() {
		if strings.Contains(screen, set.logo) {
			return true
		}
		for _, g := range set.areas {
			if strings.Contains(screen, g) {
				return true
			}
		}
	}
	return false
}

func TestIconsShowBeforeTheNamesInUnicode(t *testing.T) {
	for name, set := range allIcons() {
		m := newTestModel(t, i18n.English, demoBackend(), wideWidth, detailRows)
		m.prefs.Icons = name
		screen := m.render()
		for _, want := range []string{set.logo + " " + tuiparts.ProductName, set.areas[areaOverview] + " Overview", set.areas[areaHost] + " Host",
			set.areas[areaDeployment] + " Deployment", set.areas[areaPlatform] + " Settings"} {
			if !strings.Contains(screen, want) {
				t.Errorf("%s: the screen lacks %q:\n%s", name, want, screen)
			}
		}
		checkScreen(t, screen, wideWidth, detailRows)
	}
}

func TestNoIconsWithNoneOrWithoutUnicode(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	m.prefs.Icons = uiprefs.IconsNone
	if screen := m.render(); iconsOn(screen) || !strings.Contains(screen, "Stacks") {
		t.Fatalf("none shows icons or loses the names:\n%s", screen)
	}
	for _, name := range []string{uiprefs.IconsUnicode, uiprefs.IconsNerdFont} {
		m := newTestModelIn(t, i18n.English, demoBackend(), wideWidth, goldenRows, kittui.CharsetASCII)
		m.prefs.Icons = name
		if screen := m.render(); iconsOn(screen) || !strings.Contains(screen, "Stacks") {
			t.Fatalf("ASCII with %s shows icons or loses the names:\n%s", name, screen)
		}
	}
}

func TestGeneralIconsFieldSavesAndTakesEffectAtOnce(t *testing.T) {
	s := &savedPrefs{}
	m := generalModel(t, s)
	m.prefs.Icons = uiprefs.IconsUnicode
	send(m, toLook...)
	contains(t, m, "icons", "Unicode")
	if !strings.Contains(m.render(), glyphsOf(uiprefs.IconsUnicode).areas[areaDeployment]+" Deployment") {
		t.Fatalf("the unicode icons are not shown before the change:\n%s", m.render())
	}
	toGeneralField(t, m, uiprefs.FieldIcons)
	send(m, "pick:next") // nerd font
	if len(s.calls) != 1 || s.calls[0].Icons != uiprefs.IconsNerdFont {
		t.Fatalf("saved %+v", s.calls)
	}
	if m.prefs.Icons != uiprefs.IconsNerdFont || !strings.Contains(m.render(), glyphsOf(uiprefs.IconsNerdFont).areas[areaDeployment]+" Deployment") {
		t.Fatalf("the nerd font icons are not shown at once:\n%s", m.render())
	}
	toGeneralField(t, m, uiprefs.FieldIcons)
	send(m, "pick:next") // none
	if len(s.calls) != 2 || s.calls[1].Icons != uiprefs.IconsNone || iconsOn(m.render()) {
		t.Fatalf("none is not saved or shown: %+v\n%s", s.calls, m.render())
	}
}

func TestGeneralIconsFieldInGerman(t *testing.T) {
	m := newTestModel(t, i18n.German, settingsBackend(), wideWidth, 40)
	send(m, toLook...)
	contains(t, m, "Symbole", "Unicode")
}

// goldenWith renders the screens of one language and size with the preference and the character set.
func goldenWith(t *testing.T, name, icons string, charset kittui.CharsetMode) {
	t.Helper()
	for size, width := range goldenSizes {
		t.Run(size, func(t *testing.T) {
			m := newTestModelIn(t, i18n.English, demoBackend(), width, goldenRows, charset)
			m.prefs.Icons = icons
			screen := m.render()
			checkScreen(t, screen, width, goldenRows)
			checkGolden(t, name+"."+size+".golden", screen+"\n")
			if (icons == uiprefs.IconsNone || charset == kittui.CharsetASCII) && iconsOn(screen) {
				t.Errorf("the screen shows icons:\n%s", screen)
			}
		})
	}
}

func TestGoldenStacksIconsNone(t *testing.T) {
	goldenWith(t, "stacks.en.icons-none", uiprefs.IconsNone, kittui.CharsetUnicode)
}

func TestGoldenStacksASCII(t *testing.T) {
	goldenWith(t, "stacks.en.ascii", uiprefs.IconsUnicode, kittui.CharsetASCII)
}

func TestGoldenStacksNerdFont(t *testing.T) {
	goldenWith(t, "stacks.en.icons-nerdfont", uiprefs.IconsNerdFont, kittui.CharsetUnicode)
}

func TestGoldenDetailASCII(t *testing.T) {
	for size, width := range goldenSizes {
		t.Run(size, func(t *testing.T) {
			m := newTestModelIn(t, i18n.English, demoBackend(), width, goldenRows, kittui.CharsetASCII)
			send(m, "enter")
			screen := m.render()
			checkScreen(t, screen, width, goldenRows)
			checkGolden(t, "detail.en.ascii."+size+".golden", screen+"\n")
			if !strings.Contains(screen, "+- Image versions -") || strings.ContainsAny(screen, "╭╮╰╯│─") {
				t.Errorf("the panels are not ASCII:\n%s", screen)
			}
		})
	}
}

func TestActionIconsAreOfTheKitSet(t *testing.T) {
	set := tuiparts.NewIcons()
	listed := tuiparts.ActionIcons()
	// The actions only the interface of the control station has.
	known := map[kittui.ActionID]bool{"stationrekey": true, "passphrase": true, "managehost": true}
	for _, a := range keyTable() {
		known[a.ID] = true
		if a.IconName != "" {
			if err := set.Check(a.IconName); err != nil {
				t.Errorf("%s: %v", a.ID, err)
			}
		}
	}
	for id, name := range listed {
		if err := set.Check(name); err != nil {
			t.Errorf("%s: %v", id, err)
		}
		if !known[id] {
			t.Errorf("%s has an icon and is no action", id)
		}
	}
}

func TestActionIconsFollowTheSymbolsPreference(t *testing.T) {
	nerdGlyphs := func(screen string) (n int) {
		for _, icon := range icons.General() {
			if icon.NerdFont != "" && icon.Name != icons.Server && strings.Contains(screen, icon.NerdFont+" Add") {
				n++
			}
		}
		return n
	}
	for value, want := range map[string]bool{uiprefs.IconsUnicode: false, uiprefs.IconsNerdFont: true, uiprefs.IconsNone: false} {
		m := newTestModel(t, i18n.English, demoBackend(), footerWidth, goldenRows)
		m.prefs.Icons = value
		screen := m.render()
		if got := nerdGlyphs(screen) > 0; got != want {
			t.Errorf("%s: Nerd Font icon before add = %v:\n%s", value, got, screen)
		}
		if unicode := strings.Contains(screen, "+ Add"); unicode != (value == uiprefs.IconsUnicode) {
			t.Errorf("%s: Unicode icon before add = %v:\n%s", value, unicode, screen)
		}
		if strings.ContainsFunc(screen, func(r rune) bool { return r >= 0x3E000 && r < 0x40000 || r >= 0x10E000 }) {
			t.Errorf("%s: a placeholder of an icon is left:\n%s", value, screen)
		}
	}
}
