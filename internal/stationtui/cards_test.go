package stationtui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// click clicks the first cell of text on the screen.
func (u person) click(text string) {
	u.Helper()
	for y, line := range strings.Split(ansi.Strip(u.p.View()), "\n") {
		if before, _, found := strings.Cut(line, text); found {
			u.p.Click(ansi.StringWidth(before), y)
			return
		}
	}
	u.Fatalf("nothing to click %q:\n%s", text, u.p.View())
}

// marked says whether the row of name carries the mark of the list.
func (u person) marked(name string) bool {
	for line := range strings.SplitSeq(ansi.Strip(u.p.View()), "\n") {
		if strings.HasPrefix(strings.TrimSpace(ansi.TruncateLeft(line, room(u), "")), ">") && strings.Contains(line, name) {
			return true
		}
	}
	return false
}

func TestTheCardOfAHostFoldsByKeyAndClickAndItsButtonReads(t *testing.T) {
	st := demoStation()
	env := english
	env.Width += 2*kittui.SidebarDefaultWidth + 1 // the hint of the card is cut where the sidebar and the icons take its columns
	u := person{t, start(t, env, testConfig(t, env, existingDir(t), st))}
	paste(u.p, passphrase)
	u.p.Press("ctrl+s")
	// The mark goes down to the host with the changed key.
	for range 5 {
		if u.marked("db.example.org") {
			break
		}
		u.p.Press("down")
	}
	u.p.Press("enter")
	const title, next = "The host does not answer.", "Next step:"
	u.sees(title, next, "reload (R)")

	u.p.Press("up")
	u.sees("open or close")
	u.p.Press("enter")
	u.sees(title)
	u.misses(next)
	u.click(title)
	u.sees(next)

	st.hosts[1].State, st.hosts[1].Reason = control.HostReachable, ""
	u.click("reload (R)")
	u.misses(title)
}
