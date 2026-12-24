package tui

import (
	"errors"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

// The own look of the emails of an smtp channel: all fields are optional.
const (
	textFieldSenderName  kittui.TextID = "field.sendername"
	textHintSenderName   kittui.TextID = "hint.sendername"
	textFieldAccent      kittui.TextID = "field.accentcolor"
	textHintAccent       kittui.TextID = "hint.accentcolor"
	textFieldLogo        kittui.TextID = "field.logo"
	textHintLogoAdd      kittui.TextID = "hint.logoadd"
	textHintLogoEdit     kittui.TextID = "hint.logoedit"
	textFieldMailFooter  kittui.TextID = "field.mailfooter"
	textHintMailFooter   kittui.TextID = "hint.mailfooter"
	textLogoSet          kittui.TextID = "value.logoset"
	textProblemLogoRead  kittui.TextID = "problem.logoread"
	textProblemLogoCheck kittui.TextID = "problem.logocheck"
)

func notifyLookEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldSenderName:  "Sender name",
		textHintSenderName:   "optional: the display name of the sender in the emails",
		textFieldAccent:      "Accent color",
		textHintAccent:       "optional: a color as #rrggbb for the accents of the emails",
		textFieldLogo:        "Logo",
		textHintLogoAdd:      "optional: path of a PNG or JPEG file on this host, at most 32 KiB and 1024 by 1024 pixels. The service keeps a copy",
		textHintLogoEdit:     "path of a PNG or JPEG file on this host, at most 32 KiB and 1024 by 1024 pixels, and set shows a stored logo: keep it to leave it, empty removes it",
		textFieldMailFooter:  "Footer",
		textHintMailFooter:   "optional: one line at the end of the emails",
		textLogoSet:          "set",
		textProblemLogoRead:  "The logo file cannot be read: %s",
		textProblemLogoCheck: "%s",
	}
}

func notifyLookGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldSenderName:  "Absendername",
		textHintSenderName:   "optional: der Anzeigename des Absenders in den E-Mails",
		textFieldAccent:      "Akzentfarbe",
		textHintAccent:       "optional: eine Farbe als #rrggbb für die Akzente der E-Mails",
		textFieldLogo:        "Logo",
		textHintLogoAdd:      "optional: Pfad einer PNG- oder JPEG-Datei auf diesem Host, höchstens 32 KiB und 1024 mal 1024 Pixel. Der Dienst behält eine Kopie",
		textHintLogoEdit:     "Pfad einer PNG- oder JPEG-Datei auf diesem Host, höchstens 32 KiB und 1024 mal 1024 Pixel, und gesetzt zeigt ein gespeichertes Logo: so lassen behält es, leer entfernt es",
		textFieldMailFooter:  "Fußzeile",
		textHintMailFooter:   "optional: eine Zeile am Ende der E-Mails",
		textLogoSet:          "gesetzt",
		textProblemLogoRead:  "Die Logodatei lässt sich nicht lesen: %s",
		textProblemLogoCheck: "%s",
	}
}

// lookFields are the fields of the own look of an smtp channel; c holds the stored values, empty on adding.
func lookFields(m *Model, c control.NotifyChannelInfo, edit bool) []kittui.FormField {
	logo, hint := "", textHintLogoAdd
	if edit {
		hint = textHintLogoEdit
		if c.HasLogo {
			logo = m.text.Lookup(textLogoSet)
		}
	}
	return []kittui.FormField{textField("sender_name", textFieldSenderName, textHintSenderName, c.SenderName),
		textField("accent_color", textFieldAccent, textHintAccent, c.AccentColor),
		textField("logo", textFieldLogo, hint, logo),
		textField("footer", textFieldMailFooter, textHintMailFooter, c.Footer)}
}

// readLogo reads the logo path of a form and checks the file like the service does. The path is empty when the
// field is empty; the bytes go to the service, the path to the command that runs under sudo.
func (m *Model) readLogo(path string) ([]byte, []kittui.FormProblem) {
	data, err := notifier.ReadLogoFile(path)
	var ie *notifier.InvalidError
	switch {
	case errors.As(err, &ie):
		return nil, []kittui.FormProblem{m.bad("logo", textProblemLogoCheck, ie.Text)}
	case err != nil:
		// The text of an error of the file system names the path, never the content.
		return nil, []kittui.FormProblem{m.bad("logo", textProblemLogoRead, err.Error())}
	}
	return data, nil
}

// addLook reads the look fields of the add form into the arguments and returns the logo path for the command.
func (m *Model) addLook(a *control.NotifyAddArgs, text func(string) string) (string, []kittui.FormProblem) {
	a.SenderName, a.AccentColor, a.Footer = text("sender_name"), text("accent_color"), text("footer")
	path := text("logo")
	if path == "" {
		return "", nil
	}
	var ps []kittui.FormProblem
	a.Logo, ps = m.readLogo(path)
	return path, ps
}

// setLook reads the look fields of the edit form into the arguments, as far as they differ from the stored
// channel, and returns the logo path for the command. A field emptied removes its value.
func (m *Model) setLook(a *control.NotifySetArgs, c control.NotifyChannelInfo, text func(string) string) (string, []kittui.FormProblem) {
	changed := func(id, stored string) *string {
		if v := text(id); v != stored {
			return &v
		}
		return nil
	}
	a.SenderName, a.AccentColor, a.Footer = changed("sender_name", c.SenderName), changed("accent_color", c.AccentColor), changed("footer", c.Footer)
	path := text("logo")
	if path == "" {
		a.ClearLogo = c.HasLogo
		return "", nil
	}
	if c.HasLogo && path == m.text.Lookup(textLogoSet) {
		return "", nil
	}
	var ps []kittui.FormProblem
	a.Logo, ps = m.readLogo(path)
	return path, ps
}

// setLookFlags are the flags of the own look of notify set; the logo goes as a path that the command reads itself.
func setLookFlags(a control.NotifySetArgs, logoPath string) []string {
	var argv []string
	for _, f := range []struct {
		name  string
		value *string
	}{{"--sender-name", a.SenderName}, {"--accent-color", a.AccentColor}, {"--footer", a.Footer}} {
		if f.value != nil {
			argv = append(argv, f.name, *f.value)
		}
	}
	if a.ClearLogo || logoPath != "" {
		argv = append(argv, "--logo", logoPath)
	}
	return argv
}

// addLookFlags are the flags of the own look of notify add.
func addLookFlags(a control.NotifyAddArgs, logoPath string) []string {
	var argv []string
	for _, f := range []struct{ name, value string }{{"--sender-name", a.SenderName}, {"--accent-color", a.AccentColor},
		{"--footer", a.Footer}, {"--logo", logoPath}} {
		if f.value != "" {
			argv = append(argv, f.name, f.value)
		}
	}
	return argv
}
