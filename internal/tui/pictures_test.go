package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// pictureModel is a model in an invented terminal that may or may not report that it draws pictures.
func pictureModel(t *testing.T, pictures, reports bool) *Model {
	t.Helper()
	cfg := testConfig(i18n.English, demoBackend(), kittui.CharsetUnicode)
	cfg.environ, cfg.prefs.Pictures = []string{"TERM=xterm-kitty"}, pictures
	m, err := newModel(cfg)
	if err != nil {
		t.Fatal(err)
	}
	m.sys.proc = t.TempDir()
	useDemoSystem(m)
	m.Update(tea.WindowSizeMsg{Width: wideWidth, Height: detailRows})
	fixTimers(t, m)
	load(t, m)
	m.setZone(kittui.ZoneRows)
	if reports {
		m.Update(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty, CellWidth: 10, CellHeight: 20})
	}
	return m
}

// checkPictures fails where a picture lies over text, which the terminal would cover with it.
func checkPictures(t *testing.T, v tea.View) {
	t.Helper()
	lines := strings.Split(ansi.Strip(v.Content), "\n")
	for _, p := range v.Images {
		if under := ansi.Cut(lines[p.Y], p.X, p.X+p.Width); under != "  " {
			t.Errorf("the picture at %d,%d covers %q", p.X, p.Y, under)
		}
	}
}

func TestIconsShowAsPicturesWhereTheTerminalDrawsThem(t *testing.T) {
	m := pictureModel(t, true, true)
	v := m.View()
	checkPictures(t, v)
	// The sidebar alone has one for each shown area, and the action bar more.
	if len(v.Images) <= len(m.frameSpec().Areas) || iconsOn(strings.ReplaceAll(v.Content, logoFor(uiprefs.IconsUnicode), "")) {
		t.Fatalf("%d pictures, or a glyph is left:\n%s", len(v.Images), v.Content)
	}
}

func TestIconsStayCharactersWithoutPictures(t *testing.T) {
	text := newTestModel(t, i18n.English, demoBackend(), wideWidth, detailRows)
	for name, m := range map[string]*Model{"silent terminal": pictureModel(t, true, false), "switched off": pictureModel(t, false, true)} {
		v := m.View()
		if len(v.Images) != 0 || v.Content != text.View().Content {
			t.Errorf("%s: %d pictures or another screen:\n%s", name, len(v.Images), v.Content)
		}
	}
}

func TestPicturesAreNotOverWindowsAndTooltips(t *testing.T) {
	m := pictureModel(t, true, true)
	m.profile, m.mouseOn = kittui.ProfileTrueColor, true
	m.restyle()
	m.ptr.Tip.Delay = time.Nanosecond
	m.View()
	covered := false
	// A tooltip opens beside its target, so one of a button next to a picture lies over other pictures.
	for _, p := range m.View().Images {
		cmd := move(m, p.X, p.Y)
		if cmd == nil {
			continue
		}
		m.Update(cmd())
		v := m.View()
		checkPictures(t, v)
		covered = covered || len(v.Images) < len(m.shown)
	}
	if !covered {
		t.Error("no tooltip covered a picture, so nothing was checked")
	}
	move(m, 0, m.height-1)
	open := len(m.View().Images)
	send(m, "?")
	v := m.View()
	checkPictures(t, v)
	if len(v.Images) == 0 || len(v.Images) == open {
		t.Errorf("the window leaves %d of %d pictures:\n%s", len(v.Images), open, v.Content)
	}
}

// A file of an earlier version has no key for the pictures, which are on then; one with the key loads for a version
// that does not offer the setting.
func TestPicturesKeyOfThePreferences(t *testing.T) {
	schema, err := PrefsSchema()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "tui.yaml")
	if err := os.WriteFile(path, []byte("language: english\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	p, warnings := uiprefs.Load(path, schema)
	if !p.Pictures || len(warnings) != 0 {
		t.Fatalf("pictures %t, warnings %v", p.Pictures, warnings)
	}
	p.Pictures = false
	if err := uiprefs.Save(path, p, schema); err != nil {
		t.Fatal(err)
	}
	if p, _ := uiprefs.Load(path, schema); p.Pictures {
		t.Fatal("switching off is not kept")
	}
	older := schema
	older.Pictures = false
	if p, _ := uiprefs.Load(path, older); p.Language != uiprefs.LanguageEnglish {
		t.Fatalf("an older version loads %+v", p)
	}
}
