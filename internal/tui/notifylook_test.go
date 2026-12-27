package tui

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// logoInDir writes a small PNG made at run time as logo.png into a new directory that becomes the working
// directory, so the form can name it with a short path, and returns its content.
func logoInDir(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if err := os.WriteFile("logo.png", buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// toSMTPLook opens the detail form of an smtp channel and fills the required fields; the cursor ends on Sender name.
func toSMTPLook(m *Model, to ...string) {
	send(m, to...)
	send(m, "n")
	send(m, typed("alerts")...)
	send(m, "down", "pick:next", "pick:next", "pick:next", "ctrl+s")
	send(m, typed("mail.example.test")...)
	send(m, "down", "down", "down", "down", "down") // port, security, user, password, from
	send(m, typed("qhost@example.test")...)
	send(m, "down")
	send(m, typed("ops@example.test")...)
	send(m, "down")
}

func fillLook(m *Model, path string) {
	send(m, typed("Example Ops")...)
	send(m, "down")
	send(m, typed("#336699")...)
	send(m, "down")
	send(m, typed(path)...)
	send(m, "down")
	send(m, typed("Example footer")...)
}

func TestLookFieldsAreOnlyForSMTPChannels(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, toNotify...)
	send(m, "n")
	send(m, typed("chat")...)
	send(m, "down", "pick:next", "ctrl+s") // slack
	for _, s := range []string{"Sender name", "Accent color", "Logo", "Footer"} {
		if strings.Contains(m.render(), s) {
			t.Fatalf("a slack channel shows %q:\n%s", s, m.render())
		}
	}
	m = newSettingsModel(t, settingsBackend())
	toSMTPLook(m, toNotify...)
	contains(t, m, "Sender name", "Accent color", "Logo", "Footer")
}

func TestSMTPChannelLookGoesToTheServiceOnBothPages(t *testing.T) {
	for name, page := range map[string][]string{"deploy": toNotify, "host": toHostNotify} {
		t.Run(name, func(t *testing.T) {
			logo := logoInDir(t)
			b := hostChannelBackend()
			m := newSettingsModel(t, b)
			toSMTPLook(m, page...)
			fillLook(m, "logo.png")
			send(m, "ctrl+s", "y")
			if len(b.adds) != 1 {
				t.Fatalf("adds = %+v", b.adds)
			}
			got := b.adds[0]
			if got.SenderName != "Example Ops" || got.AccentColor != "#336699" || got.Footer != "Example footer" || !bytes.Equal(got.Logo, logo) {
				t.Fatalf("add = %+v", got)
			}
		})
	}
}

func TestBrokenLogoShowsAnErrorAndAddsNothing(t *testing.T) {
	logoInDir(t)
	if err := os.WriteFile("bad.png", []byte("not an image, secret-looking-content"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"bad.png", "missing.png"} {
		b := settingsBackend()
		m := newSettingsModel(t, b)
		toSMTPLook(m, toNotify...)
		send(m, "down", "down")
		send(m, typed(path)...)
		send(m, "ctrl+s")
		if m.modal != nil || len(b.adds) != 0 {
			t.Fatalf("%s: a channel with a broken logo went on", path)
		}
		contains(t, m, "Logo")
		if strings.Contains(m.render(), "secret-looking-content") {
			t.Fatalf("the form shows the content of the file:\n%s", m.render())
		}
	}
}

func TestSMTPChannelLookWithoutRootPassesTheLogoAsAPath(t *testing.T) {
	logoInDir(t)
	m, f := sudoDetailModel(t, i18n.English, settingsBackend(), wideWidth, 40)
	f.report = `{"name":"alerts","type":"smtp","events":""}`
	toSMTPLook(m, toNotify...)
	fillLook(m, "logo.png")
	send(m, "ctrl+s")
	showsCommand(t, m, []string{"notify", "add", "--type", "smtp", "--host", "mail.example.test", "--from", "qhost@example.test",
		"--to", "ops@example.test", "--sender-name", "Example Ops", "--accent-color", "#336699", "--footer", "Example footer",
		"--logo", "logo.png", "--output", "json", "--", "alerts"})
}

func lookChannelBackend() *fakeBackend {
	b := settingsBackend()
	b.notify[1].SenderName, b.notify[1].AccentColor, b.notify[1].Footer, b.notify[1].HasLogo = "Example Ops", "#336699", "Example footer", true
	return b
}

func TestEditShowsTheLookAndKeepsItWhenUntouched(t *testing.T) {
	b := lookChannelBackend()
	m := newSettingsModel(t, b)
	send(m, toNotify...)
	send(m, "down", "e")
	contains(t, m, "Sender name", "Example Ops")
	send(m, slices.Repeat([]string{"down"}, 9)...) // to the logo
	contains(t, m, "#336699", "Logo", "set", "Footer")
	send(m, "ctrl+s", "y")
	if len(b.sets) != 1 {
		t.Fatalf("sets = %+v", b.sets)
	}
	got := b.sets[0]
	if got.SenderName != nil || got.AccentColor != nil || got.Footer != nil || got.Logo != nil || got.ClearLogo {
		t.Fatalf("set = %+v", got)
	}
}

func TestEmptiedLookFieldsRemoveTheirValues(t *testing.T) {
	b := lookChannelBackend()
	m := newSettingsModel(t, b)
	send(m, toNotify...)
	send(m, "down", "e")
	send(m, slices.Repeat([]string{"down"}, 7)...) // to the sender name
	for _, field := range []int{len("Example Ops"), len("#336699"), len("set"), len("Example footer")} {
		for range field {
			send(m, "backspace")
		}
		send(m, "down")
	}
	send(m, "ctrl+s", "y")
	if len(b.sets) != 1 {
		t.Fatalf("sets = %+v", b.sets)
	}
	got := b.sets[0]
	empty := func(p *string) bool { return p != nil && *p == "" }
	if !empty(got.SenderName) || !empty(got.AccentColor) || !empty(got.Footer) || !got.ClearLogo || got.Logo != nil {
		t.Fatalf("set = %+v", got)
	}
}

func TestNotifySetCommandCarriesTheLook(t *testing.T) {
	empty, name := "", "Example Ops"
	got := notifySetCommand(control.NotifySetArgs{Name: "x", SenderName: &name, Footer: &empty}, "logo.png")
	want := []string{"notify", "set", "--sender-name", "Example Ops", "--footer", "", "--logo", "logo.png", "--output", "json", "--", "x"}
	if !slices.Equal(got, want) {
		t.Fatalf("argv = %q, want %q", got, want)
	}
	got = notifySetCommand(control.NotifySetArgs{Name: "x", ClearLogo: true}, "")
	if want = []string{"notify", "set", "--logo", "", "--output", "json", "--", "x"}; !slices.Equal(got, want) {
		t.Fatalf("argv = %q, want %q", got, want)
	}
}
