package tui

import (
	"context"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// TestMain makes every test model run as root unless the test says otherwise, so the actions call the service
// directly whoever runs the tests; a test of the way without root sets its own user. The changes as root are planned
// on a host without firewall, never on the firewall of the machine.
func TestMain(m *testing.M) {
	defaultEuid = func() int { return 0 }
	defaultHostRegistry = func() *hostchange.Registry {
		return hostchange.DefaultWithFirewall(hostchange.FirewallHost{Env: hostfirewall.Env{FS: fstest.MapFS{}}})
	}
	os.Exit(m.Run())
}

// The sizes of the goldens.
const (
	narrowWidth = 56
	wideWidth   = 120
	// pageWidth leaves a page beside the sidebar the width of a whole wide screen.
	pageWidth = wideWidth + kittui.SidebarDefaultWidth + 1
	// footerWidth holds every hint of the busiest footers in the one line the footer has.
	footerWidth = 240
	goldenRows  = 14
)

// newTestModel builds a model on b with Unicode symbols and without colour, sized and loaded once.
func newTestModel(t *testing.T, lang i18n.Lang, b Backend, width, height int) *Model {
	t.Helper()
	return newTestModelIn(t, lang, b, width, height, kittui.CharsetUnicode)
}

// testConfig is the configuration of a test model on b: Unicode symbols unless charset says otherwise, no colour.
func testConfig(lang i18n.Lang, b Backend, charset kittui.CharsetMode) config {
	var host Folders
	if fb, ok := b.(*fakeBackend); ok && fb.host != nil {
		host = fb.host
	}
	return config{ctx: context.Background(), backend: b, folders: host, lang: lang, theme: kittui.ThemeTerminal,
		profile: kittui.ProfileNone, charset: charset, start: areaDeployment, loc: time.UTC, rel: releaseState{version: "v1.2.3"},
		prefs: uiprefs.Prefs{Theme: kittui.ThemeTerminal, Start: string(areaDeployment), Icons: uiprefs.IconsUnicode,
			Language: uiprefs.LanguageEnglish, StatusBar: true, MouseEnabled: true, RightClick: true},
		// The System area reads the invented account files and has no way to run anything as root.
		accounts: testAccounts(false), hostStorage: hostStorageOf(b)}
}

// newTestModelIn is newTestModel with the character set of the terminal.
func newTestModelIn(t *testing.T, lang i18n.Lang, b Backend, width, height int, charset kittui.CharsetMode) *Model {
	t.Helper()
	m, err := newModel(testConfig(lang, b, charset))
	if err != nil {
		t.Fatal(err)
	}
	// The System area reads the processes of an empty table, not those of the machine.
	m.sys.proc = t.TempDir()
	useDemoSystem(m)
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	fixTimers(t, m)
	load(t, m)
	// The model starts on the sidebar; most tests act on the content.
	m.setZone(kittui.ZoneRows)
	return m
}

// testNow is the clock of a test model: 42 seconds into the active run of the demo backend.
var testNow = time.Date(2026, 10, 30, 15, 0, 42, 0, time.UTC)

// useDemoSystem lets the System area read the invented updates and services, not the package manager and systemd of
// the machine, which take seconds.
func useDemoSystem(m *Model) {
	m.updatesSrc = func(context.Context) (pkgmgr.Overview, error) { return demoUpdates(), nil }
	m.autoSrc = autoSource(demoAutoForeign(), nil)
	m.sys.svc.reader = hostservices.Reader{Exec: (&fakeServices{}).exec}
}

// fixTimers makes the model record its timers and read the fixed clock testNow.
func fixTimers(t *testing.T, m *Model) {
	t.Helper()
	timersOf[m] = &timers{}
	// The map would keep every model of the run alive.
	t.Cleanup(func() { delete(timersOf, m) })
	useTimers(m, timersOf[m])
}

// useTimers makes m record its timers in r and read the fixed clock testNow. It touches no global state, so models
// of tests that run at the same time can use it.
func useTimers(m *Model, r *timers) {
	m.after, m.pulse, m.edge.after = r.start, r.startPulse, r.startEdge
	m.msgs.After = func(time.Duration, func(time.Time) tea.Msg) tea.Cmd { return nil }
	m.now = func() time.Time { return testNow }
}

// timers records the timers a model asks for instead of starting them, so a test fires them itself. The pulse
// of the running work is kept apart, so it never stands before the timer a test fires.
type timers struct {
	waits  []time.Duration
	fns    []func(time.Time) tea.Msg
	pulses int
	// edges are the waits of the window edge timer; fire never takes them.
	edges []time.Duration
}

func (r *timers) startEdge(d time.Duration, _ func(time.Time) tea.Msg) tea.Cmd {
	r.edges = append(r.edges, d)
	return nil
}

func (r *timers) startPulse(time.Duration, func(time.Time) tea.Msg) tea.Cmd {
	r.pulses++
	return nil
}

func (r *timers) start(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
	r.waits, r.fns = append(r.waits, d), append(r.fns, fn)
	return nil
}

// fire takes the oldest timer and delivers its message.
func (r *timers) fire(t *testing.T, m *Model) {
	t.Helper()
	if len(r.fns) == 0 {
		t.Fatal("no timer is running")
	}
	fn := r.fns[0]
	r.waits, r.fns = r.waits[1:], r.fns[1:]
	drain(m, func() tea.Msg { return fn(time.Time{}) })
}

var timersOf = map[*Model]*timers{}

// drain runs a command and every command its messages lead to, to the end.
func drain(m *Model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			drain(m, c)
		}
	default:
		_, next := m.Update(msg)
		drain(m, next)
	}
}

// load runs one refresh synchronously.
func load(t *testing.T, m *Model) {
	t.Helper()
	cmd := m.reload()
	if cmd == nil {
		t.Fatal("no refresh started")
	}
	m.Update(cmd())
}

func press(m *Model, keys ...string) tea.Cmd {
	var last tea.Cmd
	for _, k := range keys {
		last = pressKey(m, k)
	}
	return last
}

// pressKey presses one key. "go:<area>" stands for the choice of that area from the menu: it shows the area as
// the menu does, without the keys that lead there.
func pressKey(m *Model, k string) tea.Cmd {
	m.msgs.Drop() // the clock stands still, so a toast would stand over every later screen
	if area, ok := strings.CutPrefix(k, "go:"); ok {
		cmd := m.enter(kittui.AreaID(area))
		_, after := m.Update(nil) // what every key press does after it: the syncs of the screen
		return tea.Batch(cmd, after)
	}
	// "tab:<area>/<tab>" opens a page as a click on its entry does.
	if place, ok := strings.CutPrefix(k, "tab:"); ok {
		area, tab, _ := strings.Cut(place, "/")
		cmd := m.openTab(kittui.AreaID(area), kittui.TabID(tab))
		_, after := m.Update(nil)
		return tea.Batch(cmd, after)
	}
	// "next" and "prev" open the entry of the sidebar below and above the marked one, which is that of the page shown.
	// On the strip of a narrow terminal the pages of the area stand in a list, which enter opens.
	if step, ok := map[string]string{"next": "down", "prev": "up"}[k]; ok {
		if m.width < kittui.SidebarMinWidth && !m.sidebarOpen() {
			m.Update(keyMsg("enter"))
		}
		m.Update(keyMsg(step))
		k = "enter"
	}
	// "pick:next" and "pick:prev" take the next or the previous value from the list of a choice field.
	if step, ok := strings.CutPrefix(k, "pick:"); ok {
		m.Update(keyMsg("space"))
		m.Update(keyMsg(map[string]string{"next": "down", "prev": "up"}[step]))
		_, cmd := m.Update(keyMsg("enter"))
		return cmd
	}
	// A question that comes after the key of yes takes that key only after a pause. Every test that answers one this way
	// also proves that the press before the pause answers nothing.
	if md := m.modal; k == "y" && md != nil {
		guarded := m.yesPressed
		_, cmd := m.Update(keyMsg(k))
		if cmd != nil || m.modal != md {
			if guarded {
				panic("a double y answered the question " + md.screen)
			}
			return cmd
		}
		clock := m.now
		pause(m)
		defer func() { m.now = clock }()
	}
	_, cmd := m.Update(keyMsg(k))
	return cmd
}

// pause lets the clock of m run on for a second.
func pause(m *Model) {
	now := m.now
	m.now = func() time.Time { return now().Add(time.Second) }
}

// send presses keys and runs every command they lead to.
func send(m *Model, keys ...string) {
	for _, k := range keys {
		_, lazy := undrawn.Load(m)
		inForm := m.set.form != nil && (len(k) == 1 || k == "backspace" || k == "down")
		drain(m, pressKey(m, k))
		if !lazy || !inForm {
			m.render() // a key such as page down reads the size of the last drawing
		}
	}
}

// undrawn holds the models that send does not draw after typing in a form or moving down it: the screens of
// TestScreens open thousands of times, and drawing each of these steps took half of the run.
var undrawn sync.Map

// testKeyNames are the keys of the tests that have no text.
var testKeyNames = map[string]tea.KeyPressMsg{
	"enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape}, "down": {Code: tea.KeyDown}, "up": {Code: tea.KeyUp},
	"pgup": {Code: tea.KeyPgUp}, "pgdown": {Code: tea.KeyPgDown}, "home": {Code: tea.KeyHome}, "end": {Code: tea.KeyEnd},
	"ctrl+c": {Code: 'c', Mod: tea.ModCtrl}, "ctrl+space": {Code: tea.KeySpace, Mod: tea.ModCtrl}, "left": {Code: tea.KeyLeft}, "right": {Code: tea.KeyRight},
	"tab": {Code: tea.KeyTab}, "shift+tab": {Code: tea.KeyTab, Mod: tea.ModShift}, "backspace": {Code: tea.KeyBackspace},
	"ctrl+s": {Code: 's', Mod: tea.ModCtrl}, "ctrl+a": {Code: 'a', Mod: tea.ModCtrl}, "f3": {Code: tea.KeyF3}, "f9": {Code: tea.KeyF9},
}

func keyMsg(k string) tea.KeyPressMsg {
	if msg, ok := testKeyNames[k]; ok {
		return msg
	}
	r := []rune(k)[0]
	return tea.KeyPressMsg{Code: r, Text: k}
}

func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	golden := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(golden, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("screen differs from %s:\ngot:\n%s\nwant:\n%s", golden, got, want)
	}
}

// checkScreen holds a screen to the size of the terminal: every line exactly as wide, no line more.
func checkScreen(t *testing.T, screen string, width, height int) {
	t.Helper()
	lines := strings.Split(screen, "\n")
	if len(lines) != height {
		t.Errorf("%d lines, want %d", len(lines), height)
	}
	for i, l := range lines {
		if w := ansi.StringWidth(l); w != width {
			t.Errorf("line %d is %d cells, want %d: %q", i, w, width, l)
		}
	}
}

var goldenLangs = map[string]i18n.Lang{"en": i18n.English, "de": i18n.German}

// The goldens fix what a person sees, byte for byte. Run with -update to rewrite them.
func TestGoldenStacks(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, width := range map[string]int{"narrow": narrowWidth, "wide": wideWidth} {
			t.Run(name+"."+size, func(t *testing.T) {
				m := newTestModel(t, lang, demoBackend(), width, goldenRows)
				screen := m.render()
				checkScreen(t, screen, width, goldenRows)
				checkGolden(t, "stacks."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}

func TestGoldenWithoutRepository(t *testing.T) {
	b := &fakeBackend{status: demoBackend().status}
	b.status.Engine.Stacks = nil
	b.stacksErr = noRepoError()
	for name, lang := range goldenLangs {
		t.Run(name, func(t *testing.T) {
			m := newTestModel(t, lang, b, narrowWidth, goldenRows)
			screen := m.render()
			checkScreen(t, screen, narrowWidth, goldenRows)
			checkGolden(t, "empty."+name+".golden", screen+"\n")
		})
	}
}
