package cli

import (
	"errors"
	"strconv"

	"github.com/spf13/pflag"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

// The part of the help of notify add and notify set about the own look of the emails of an smtp channel.
const (
	notifyAddLookHelp = " An smtp channel can also give its emails an own look, all of it optional: --sender-name (the display name of the\n" +
		"sender), --accent-color (#rrggbb), --logo (a PNG or JPEG file of at most 32 KiB and 1024 by 1024 pixels, copied into the\n" +
		"state of the service) and --footer (one line at the end). The test message shows the look. Without these the emails\n" +
		"look as before."
	notifySetLookHelp = " The exception is the own look of an smtp channel (see 'qhost notify add --help'): --sender-name, --accent-color,\n" +
		"--footer and --logo with an empty value remove the setting."
)

// addLookFlags registers the flags of the own look of an email of notify add.
func addLookFlags(f *pflag.FlagSet, a *control.NotifyAddArgs) {
	f.StringVar(&a.SenderName, "sender-name", "", "smtp: display name of the sender in the emails")
	f.StringVar(&a.AccentColor, "accent-color", "", "smtp: accent color of the emails as #rrggbb")
	f.StringVar(&a.Footer, "footer", "", "smtp: one line at the end of the emails")
	f.Var(logoFile{data: &a.Logo}, "logo", "smtp: PNG or JPEG file of the logo, at most 32 KiB, shown in the emails")
}

// setLookFlags registers the flags of the own look of an email of notify set: a flag given empty removes the setting.
func setLookFlags(f *pflag.FlagSet, a *control.NotifySetArgs) {
	f.Var(optionalString{&a.SenderName}, "sender-name", "smtp: display name of the sender in the emails; empty removes it")
	f.Var(optionalString{&a.AccentColor}, "accent-color", "smtp: accent color of the emails as #rrggbb; empty removes it")
	f.Var(optionalString{&a.Footer}, "footer", "smtp: one line at the end of the emails; empty removes it")
	f.Var(logoFile{data: &a.Logo, clear: &a.ClearLogo}, "logo", "smtp: PNG or JPEG file of the logo, at most 32 KiB; empty removes it")
}

// optionalString is a flag that leaves its pointer nil until it is given, so an empty value can be told from none.
type optionalString struct{ p **string }

func (o optionalString) String() string {
	if o.p == nil || *o.p == nil {
		return ""
	}
	return **o.p
}

func (o optionalString) Set(s string) error { *o.p = &s; return nil }

func (optionalString) Type() string { return "string" }

// logoFile is the flag that takes the path of the logo and keeps the checked content of the file. An empty path
// removes the logo when clear is set and is nothing otherwise. The terminal interface reads the file the same way,
// with notifier.ReadLogoFile.
type logoFile struct {
	data  *[]byte
	clear *bool
}

func (l logoFile) String() string { return "" }

func (l logoFile) Set(path string) error {
	if path == "" {
		if l.clear != nil {
			*l.clear, *l.data = true, nil
		}
		return nil
	}
	data, err := notifier.ReadLogoFile(path)
	var ie *notifier.InvalidError
	switch {
	case errors.As(err, &ie):
		return errors.New(ie.Text)
	case err != nil:
		return errors.New("the logo file cannot be read: " + err.Error())
	}
	*l.data = data
	return nil
}

func (logoFile) Type() string { return "file" }

// lookSettings describes the own look of a channel for the settings column of the list.
func lookSettings(ch control.NotifyChannelInfo, add func(name, value string)) {
	if ch.SenderName != "" {
		add("sender_name", strconv.Quote(ch.SenderName))
	}
	add("accent_color", ch.AccentColor)
	if ch.Footer != "" {
		add("footer", strconv.Quote(ch.Footer))
	}
	if ch.HasLogo {
		add("logo", "yes")
	}
}
