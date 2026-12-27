package stationtui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/helppages"
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tuitest"

	"github.com/castrowithcee/qatlas-host/internal/ownstation"
	"github.com/castrowithcee/qatlas-host/tuidocs/own"
)

// existingDir is the folder of a station that was made, for a program that only looks whether there is one.
func existingDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	made, err := ownstation.New(t.Context(), ownstation.Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer made.Close()
	if _, err := made.Create(passphrase); err != nil {
		t.Fatal(err)
	}
	return dir
}

// at opens dir, unlocks the station in it and presses keys; "paste:" fills a field. window is the title the screen then shows.
func at(window, dir string, unlock bool, keys ...string) func(testing.TB, tuitest.Env) *tuitest.Program {
	return func(t testing.TB, env tuitest.Env) *tuitest.Program {
		p := start(t, env, testConfig(t, env, dir, demoStation()))
		if unlock {
			paste(p, passphrase)
			p.Press("ctrl+s")
		}
		for _, k := range keys {
			if text, is := strings.CutPrefix(k, "paste:"); is {
				paste(p, text)
				continue
			}
			if k == "new" {
				paste(p, passphrase, passphrase)
				k = "ctrl+s"
			}
			p.Press(k)
		}
		if m := p.Model().(*model); window != "" && (!m.windows.Active() || env.Width >= 200 && env.Height >= 60 && !strings.Contains(m.screen, m.text.Lookup(kittui.TextID(window)))) {
			t.Fatalf("%s: the window is not open:\n%s", env, m.screen)
		}
		return p
	}
}

// screens are every page of the interface and every window that opens over them, by the screen ID of its help page.
func screens(t *testing.T) []tuitest.Screen {
	existing := existingDir(t)
	// permitted is the form key opens for a host that permits what fakeStation.permits says.
	permitted := func(id, key string) tuitest.Screen {
		return tuitest.Screen{ID: "title:title." + id, Window: true, Open: func(t testing.TB, env tuitest.Env) *tuitest.Program {
			st := demoStation()
			st.permits = true
			p := start(t, env, testConfig(t, env, existing, st))
			paste(p, passphrase)
			for _, k := range []string{"ctrl+s", "enter", key} {
				p.Press(k)
			}
			return p
		}}
	}
	request, list := deviceTexts(t)
	absent := t.TempDir()
	page := func(id, dir string, unlock bool, keys ...string) tuitest.Screen {
		return tuitest.Screen{ID: id, Open: at("", dir, unlock, keys...)}
	}
	window := func(id, dir string, unlock bool, keys ...string) tuitest.Screen {
		return tuitest.Screen{ID: "title:title." + id, Open: at("title."+id, dir, unlock, keys...), Window: true}
	}
	// whole is a message in the whole workspace, which shows its heading in place of its title.
	whole := func(id string, unlock bool, keys ...string) tuitest.Screen {
		return tuitest.Screen{ID: "title:title." + id, Open: at("", existing, unlock, keys...), Window: true}
	}
	newer := tuitest.Screen{ID: "title:title.selfupdate", Window: true, Open: func(t testing.TB, env tuitest.Env) *tuitest.Program {
		var runs []string
		p := start(t, env, updatable(t, env, absent, "v1.3.0", &runs, nil))
		p.Press("U")
		return p
	}}
	return append([]tuitest.Screen{newer,
		page("start", absent, false), page("start/locked", existing, false, "esc"),
		page("control", existing, true), page("control/host", existing, true, "enter"), page("control/group", existing, true, "home"),
		{ID: "platform", Open: at("", absent, false, "up", "right", "down"), Settings: true},
		{ID: "messages", Window: true, Open: at("", existing, true, "!")},
		window("discard", absent, false, "up", "right", "down", "enter", "down", "enter", "esc"),
		window("stationsetup", absent, false, "enter"), window("stationunlock", existing, false),
		window("stationreset", existing, false, "esc", "down", "enter"), window("stationrecovery", absent, false, "enter", "new"),
		window("stationpassphrase", existing, true, "P"), window("stationpair", existing, true, "n"),
		window("hostchange", existing, true, "K"), window("hostresult", existing, true, "K", "y"),
		window("ctlgroup", existing, true, "g"), window("ctlgrouprename", existing, true, "r"), window("ctlroute", existing, true, "o"),
		window("ctldevice", existing, true, "A"), window("ctldevicename", existing, true, "A", "enter", "up", "enter", "ctrl+s"),
		whole("ctldeviceshown", true, "A", "enter", "up", "enter", "ctrl+s", "paste:laptop", "ctrl+s", "y"),
		window("ctldevicetext", existing, true, "A", "ctrl+s"), window("ctldevicerole", existing, true, "A", "ctrl+s", "paste:"+request, "ctrl+s"),
		window("ctldeviceask", existing, true, "A", "ctrl+s", "paste:"+request, "ctrl+s", "enter", "down", "enter", "ctrl+s"),
		whole("ctldevicelist", true, "A", "ctrl+s", "paste:"+request, "ctrl+s", "enter", "down", "enter", "ctrl+s", "y"),
		window("ctldeviceimport", existing, true, "A", "enter", "down", "enter", "ctrl+s"), window("ctldevicetake", existing, true, "A", "enter", "down", "enter", "ctrl+s", "paste:"+list, "ctrl+s"),
		window("ctlshowkeys", existing, true, "enter", "s"), window("ctlkeysshown", existing, true, "enter", "s", "y"),
		window("ctlupdates", existing, true, "enter", "I"), window("ctlrecipe", existing, true, "enter", "p"),
		window("ctlservice", existing, true, "enter", "S"), permitted("ctldirectservice", "S"), permitted("ctldirectupdates", "I"),
		window("ctlrecipeset", existing, true, "enter", "p", "enter", "down", "down", "down", "enter", "down", "enter", "down", "enter", "ctrl+s"), window("ctlwithdraw", existing, true, "enter", "x"),
		window("ctlstrestart", existing, true, "enter", "ctrl+r"), window("ctlstupdate", existing, true, "enter", "u"),
		window("ctlstdeploy", existing, true, "enter", "a"),
	}, append(moveScreens(page, window, existing), permitted("ctlstrunrestart", "ctrl+r"), permitted("ctlstrunupdate", "u"), permitted("ctlstcontainer", "t"), permitted("ctlstcheck", "G"))...)
}

// moveScreens are the pages and questions of a move of stacks and of a profile to send.
func moveScreens(page, window func(id, dir string, unlock bool, keys ...string) tuitest.Screen, dir string) []tuitest.Screen {
	return []tuitest.Screen{
		page("control/moves", dir, true, "V"), page("control/moveselect", dir, true, "enter", "v"),
		page("control/movetarget", dir, true, "enter", "v", "space", "enter"),
		page("control/movepreview", dir, true, "enter", "v", "space", "enter", "enter"),
		page("control/moveprogress", dir, true, "V", "enter"),
		window("ctlmovestart", dir, true, "enter", "v", "space", "enter", "enter", "enter"),
		window("ctlmovecancel", dir, true, "V", "enter", "X"),
		page("control/profilehosts", dir, true, "F"), page("control/profilepick", dir, true, "F", "enter"),
		window("ctlprofile", dir, true, "F", "enter", "enter"), page("control/profilepreview", dir, true, "F", "enter", "enter", "ctrl+s"),
		window("ctlprofilesend", dir, true, "F", "enter", "enter", "ctrl+s", "enter"),
		page("control/profileresult", dir, true, "F", "enter", "enter", "ctrl+s", "enter", "y"),
	}
}

func TestScreens(t *testing.T) {
	tuitest.Check(t, tuitest.App{Screens: screens(t), Width: minWidth, Height: minHeight, Catalogs: catalog(), Languages: []i18n.Lang{i18n.English, i18n.German}})
}

// TestHelpCoverage holds the pages of the help to the screens, in both languages and with only known key placeholders.
func TestHelpCoverage(t *testing.T) {
	known := map[string]bool{}
	for _, a := range keyTable(false) {
		known[string(a.ID)] = true
	}
	ids := []string{"start", string(areaControl), string(areaPlatform), "control/moveselect", "control/movetarget", "control/movepreview",
		"control/moveprogress", "control/moves", "control/profilehosts", "control/profilepick", "control/profilepreview", "control/profileresult", "messages"}
	checked := screens(t)
	for id := range catalog()[i18n.English] {
		if name, is := strings.CutPrefix(string(id), "title."); is {
			ids = append(ids, "title:"+string(id))
			if !slices.ContainsFunc(checked, func(s tuitest.Screen) bool { return s.ID == "title:title."+name }) {
				t.Errorf("the window %s is on no screen of TestScreens", id)
			}
		}
	}
	if err := helppages.CheckCoverage(helppages.Coverage{Pages: own.FS, Screens: ids, Languages: []i18n.Lang{i18n.English, i18n.German},
		Placeholder: func(name string) bool { return known[name] }}); err != nil {
		t.Fatalf("the help pages do not cover the screens:\n%v", err)
	}
}

// TestAnOpenedStationGoesOnWithItsOpenMoves asks for the next step of a move left open without any key of the person.
func TestAnOpenedStationGoesOnWithItsOpenMoves(t *testing.T) {
	st := demoStation()
	c := testConfig(t, english, existingDir(t), st)
	var due []func(time.Time) tea.Msg
	c.after = func(_ time.Duration, fn func(time.Time) tea.Msg) tea.Cmd { due = append(due, fn); return nil }
	p := start(t, english, c)
	paste(p, passphrase)
	p.Press("ctrl+s")
	if len(due) != 1 {
		t.Fatalf("%d steps timed after the unlock, want one", len(due))
	}
	p.Send(due[0](clock))
	if st.continued != 1 || len(due) != 2 {
		t.Fatalf("%d steps asked, %d timed", st.continued, len(due))
	}
}
