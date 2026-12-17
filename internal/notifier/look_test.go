package notifier_test

import (
	"bytes"
	"crypto/rand"
	"image"
	"image/color"
	"image/png"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	kitnotify "github.com/castrowithcee/qatlas-kit/notify"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

// testLogo is a small PNG made for the test.
func testLogo(t *testing.T, side int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, side, side))
	for x := 0; x < side; x++ {
		img.Set(x, x, color.RGBA{R: 200, A: 255})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func lookChannel(name string) notifier.Channel {
	c := smtpChannel(name, notifier.EventFailed)
	c.SenderName, c.AccentColor, c.Footer, c.Logo = "Example Ops", "#1a73e8", "Example Corp, Sample Street 1", true
	return c
}

func failedEvent() notifier.Event {
	return notifier.Event{Type: notifier.EventFailed, Stack: "web", Run: "r1", Commit: "0123456789abcdef", Error: nasty}
}

func logosWith(t *testing.T, channel string, data []byte) *notifier.Logos {
	t.Helper()
	logos := notifier.OpenLogos(t.TempDir())
	if data != nil {
		if err := logos.Save(channel, data); err != nil {
			t.Fatal(err)
		}
	}
	return &logos
}

func TestEmailWithAnOwnLookCarriesItAndTheLogoAsAnImage(t *testing.T) {
	ch := lookChannel("mail")
	r := newCollectRigLogos(t, &chatSender{}, logosWith(t, "mail", testLogo(t, 16)), ch)
	if !r.d.Submit(failedEvent()) {
		t.Fatal("event not taken")
	}
	m := mailMessages(r, 1)[0]
	if len(m.Images) != 1 || m.Images[0].ID != notifier.LogoID || !strings.Contains(m.HTML, `src="cid:logo"`) {
		t.Fatalf("images %d, html:\n%s", len(m.Images), m.HTML)
	}
	for _, want := range []string{"#1a73e8", "Example Corp, Sample Street 1", "Example Ops"} {
		if !strings.Contains(m.HTML, want) {
			t.Errorf("html lacks %q", want)
		}
	}
	if strings.Contains(m.HTML, "http://") || strings.Contains(m.HTML, "https://") {
		t.Errorf("html names an address:\n%s", m.HTML)
	}
	checkGolden(t, "event_email_look.golden.html", m.HTML)
}

func TestEmailWithSpecialCharactersInEveryFieldIsEscaped(t *testing.T) {
	ch := lookChannel("mail")
	ch.SenderName, ch.Footer = nasty, nasty
	r := newCollectRigLogos(t, &chatSender{}, logosWith(t, "mail", testLogo(t, 16)), ch)
	if !r.d.Submit(failedEvent()) {
		t.Fatal("event not taken")
	}
	m := mailMessages(r, 1)[0]
	if strings.Contains(m.HTML, "<script>") || strings.Count(m.HTML, "&lt;script&gt;") < 3 {
		t.Fatalf("a value is not escaped:\n%s", m.HTML)
	}
	checkGolden(t, "event_email_look_special.golden.html", m.HTML)
}

func TestDigestAndReportCarryTheLookToo(t *testing.T) {
	ch := lookChannel("mail")
	r := newCollectRigLogos(t, &chatSender{}, logosWith(t, "mail", testLogo(t, 16)), ch)
	r.collect(notifier.Event{Type: notifier.EventUpdateAvailable, Subject: notifier.Subject{Area: "stack", Name: "web"}})
	r.clock.Advance(time.Minute)
	r.collect(notifier.Event{Type: notifier.EventContainerFailed, Stack: "web", Kind: "exited", Container: "web-app-1"})
	r.clock.Advance(4 * time.Minute)
	m := mailMessages(r, 1)[0]
	if len(m.Images) != 1 || !strings.Contains(m.HTML, "#1a73e8") || !strings.Contains(m.HTML, "Example Corp") {
		t.Fatalf("digest lacks the look:\n%s", m.HTML)
	}
}

func TestTestMessageCarriesTheLookOnlyForAnEmailWithOne(t *testing.T) {
	logo := testLogo(t, 16)
	m := notifier.TestMessageFor(lookChannel("mail"), logo)
	if len(m.Images) != 1 || !strings.Contains(m.HTML, "#1a73e8") || !strings.Contains(m.HTML, "qhost test message") {
		t.Fatalf("test message: %+v", m)
	}
	plain := smtpChannel("mail")
	if m := notifier.TestMessageFor(plain, nil); m.HTML != "" || len(m.Images) != 0 {
		t.Fatalf("a channel without a look got HTML: %q", m.HTML)
	}
}

func TestBrokenLogoNeverLosesTheNotification(t *testing.T) {
	for _, name := range []string{"missing", "damaged"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			logos := notifier.OpenLogos(dir)
			if name == "damaged" {
				if err := os.MkdirAll(filepath.Join(dir, "notify-logos"), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "notify-logos", "mail.img"), []byte("not an image"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			r := newCollectRigLogos(t, &chatSender{}, &logos, lookChannel("mail"))
			if !r.d.Submit(failedEvent()) {
				t.Fatal("event not taken")
			}
			m := mailMessages(r, 1)[0]
			if len(m.Images) != 0 || strings.Contains(m.HTML, "cid:") || !strings.Contains(m.HTML, "#1a73e8") || !strings.Contains(m.Text, "Run r1 failed") {
				t.Fatalf("images %d, html:\n%s", len(m.Images), m.HTML)
			}
		})
	}
}

func TestChannelWithoutALookSendsAsBefore(t *testing.T) {
	r := newCollectRigLogos(t, &chatSender{}, logosWith(t, "mail", testLogo(t, 16)), smtpChannel("mail", notifier.EventFailed))
	if !r.d.Submit(failedEvent()) {
		t.Fatal("event not taken")
	}
	if m := mailMessages(r, 1)[0]; len(m.Images) != 0 {
		t.Fatalf("images %d", len(m.Images))
	}
}

func TestOwnLookIsCheckedWhenAChannelIsValidated(t *testing.T) {
	bad := map[string]func(c *notifier.Channel){
		"color":        func(c *notifier.Channel) { c.AccentColor = "red; background:url(//x.test/a)" },
		"short color":  func(c *notifier.Channel) { c.AccentColor = "#fff" },
		"name newline": func(c *notifier.Channel) { c.SenderName = "Ops\r\nBcc: x" },
		"name long":    func(c *notifier.Channel) { c.SenderName = strings.Repeat("a", 65) },
		"name bidi":    func(c *notifier.Channel) { c.SenderName = "Ops\u202eevil" },
		"footer break": func(c *notifier.Channel) { c.Footer = "one\ntwo" },
		"footer long":  func(c *notifier.Channel) { c.Footer = strings.Repeat("a", 301) },
	}
	for name, change := range bad {
		t.Run(name, func(t *testing.T) {
			c := smtpChannel("mail")
			change(&c)
			if _, err := notifier.Validate(c, nil); err == nil {
				t.Fatal("accepted")
			}
		})
	}
	c := smtpChannel("mail")
	c.AccentColor = "#ABCDEF"
	if got, err := notifier.Validate(c, nil); err != nil || got.AccentColor != "#abcdef" {
		t.Fatalf("color %q, %v", got.AccentColor, err)
	}
	hook := "https://hooks.example.test/" + rand.Text()
	secrets := &notifier.Secrets{Secret: hook, Key: rand.Text()}
	for _, typ := range []string{notifier.TypeWebhook, notifier.TypeSlack, notifier.TypeTelegram} {
		o := notifier.Channel{Name: "x", Type: typ, Footer: "f"}
		if _, err := notifier.Validate(o, secrets); err == nil {
			t.Fatalf("%s accepted a footer", typ)
		}
	}
}

func TestSenderNameIsOnlyTheDisplayNameOfTheFromHeader(t *testing.T) {
	c := smtpChannel("mail")
	c.SenderName = `Ops "Team" <evil@example.test>, x`
	c, err := notifier.Validate(c, nil)
	if err != nil {
		t.Fatal(err)
	}
	ch, err := notifier.Kit(c, nil)
	if err != nil {
		t.Fatal(err)
	}
	from := ch.(kitnotify.SMTP).From
	a, err := mail.ParseAddress(from)
	if err != nil || a.Address != c.From || a.Name != c.SenderName {
		t.Fatalf("from %q parses to %+v, %v", from, a, err)
	}
}

func TestLogoIsCheckedAndKeptPrivate(t *testing.T) {
	logos := notifier.OpenLogos(t.TempDir())
	for name, data := range map[string][]byte{
		"empty": nil, "text": []byte("hello"), "too large": append(testLogo(t, 8), make([]byte, notifier.MaxLogo)...),
		"gif":  []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;"),
		"huge": testLogo(t, 1025),
	} {
		if err := logos.Save("mail", data); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if err := logos.Save("mail", testLogo(t, 64)); err != nil {
		t.Fatal(err)
	}
	c := notifier.Channel{Name: "mail", Logo: true}
	if data, err := logos.For(c); err != nil || len(data) == 0 {
		t.Fatalf("load: %v", err)
	}
	if err := logos.Remove("mail"); err != nil {
		t.Fatal(err)
	}
	if err := logos.Remove("mail"); err != nil {
		t.Fatalf("removing twice: %v", err)
	}
	if _, err := logos.For(c); err == nil {
		t.Fatal("a removed logo loaded")
	}
}

func TestChannelOfAnEarlierFormatStaysReadable(t *testing.T) {
	dir := t.TempDir()
	old := `{"schema":7,"channels":[{"name":"mail","type":"smtp","events":["failed"],"immediate_events":["failed"],"host":"mail.example.test","from":"qhost@example.test","to":["ops@example.test"]}]}`
	if err := os.WriteFile(filepath.Join(dir, "notify.json"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := notifier.OpenSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.Get("mail")
	if err != nil || c.SenderName != "" || c.AccentColor != "" || c.Footer != "" || c.Logo {
		t.Fatalf("channel %+v, %v", c, err)
	}
	r := newCollectRigLogos(t, &chatSender{}, nil, c)
	if !r.d.Submit(failedEvent()) {
		t.Fatal("event not taken")
	}
	m := mailMessages(r, 1)[0]
	if len(m.Images) != 0 || strings.Contains(m.HTML, "border-top:4px") {
		t.Fatalf("a channel without a look changed:\n%s", m.HTML)
	}
}
