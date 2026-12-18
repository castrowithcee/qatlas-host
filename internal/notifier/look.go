package notifier

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // registers the JPEG decoder for image.DecodeConfig
	_ "image/png"  // registers the PNG decoder for image.DecodeConfig
	"io"
	"net/http"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"
)

// The limits of the own look of an email. A logo is limited by the size of one control request, which carries it
// as base64; that is far below the limit of the kit.
const (
	MaxLogo       = 32 << 10
	maxLogoSide   = 1024
	maxSenderName = 64
	maxFooter     = 300
	// LogoID is the content ID the HTML refers to the logo with.
	LogoID = "logo"
	// logosDir is the folder of the logos in the state directory; a logo is <channel>.img inside it.
	logosDir = "notify-logos"
)

var accentRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// hasLook tells whether the channel carries any setting of its own look.
func (c Channel) hasLook() bool {
	return c.SenderName != "" || c.AccentColor != "" || c.Footer != "" || c.Logo
}

// cleanText reports whether s is valid text of at most max characters without control or format characters.
func cleanText(s string, max int) bool {
	return plain(s) && utf8.RuneCountInString(s) <= max && strings.IndexFunc(s, func(r rune) bool { return unicode.Is(unicode.Cf, r) }) < 0
}

// checkLook checks the settings of the own look, which only an smtp channel has, and normalizes the color to lower case.
func checkLook(c Channel) (Channel, error) {
	if c.Type != TypeSMTP {
		if c.hasLook() {
			return c, invalid("the sender name, accent color, logo and footer settings belong to an smtp channel only")
		}
		return c, nil
	}
	switch {
	case c.SenderName != "" && (!cleanText(c.SenderName, maxSenderName) || strings.TrimSpace(c.SenderName) != c.SenderName):
		return c, invalid("the sender name must be at most 64 characters of text without control characters")
	case c.AccentColor != "" && !accentRe.MatchString(c.AccentColor):
		return c, invalid("the accent color must be a color like #1a73e8")
	case c.Footer != "" && !cleanText(c.Footer, maxFooter):
		return c, invalid("the footer must be at most 300 characters of text on one line without control characters")
	}
	c.AccentColor = strings.ToLower(c.AccentColor)
	return c, nil
}

// kitFrom is the sender of the email: the address, with the sender name as its display name when there is one. The
// kit encodes the name for the header; a name that would not parse falls back to the bare address.
func kitFrom(c Channel) string {
	if c.SenderName == "" {
		return c.From
	}
	from := (&mail.Address{Name: c.SenderName, Address: c.From}).String()
	if a, err := mail.ParseAddress(from); err != nil || a.Address != c.From {
		return c.From
	}
	return from
}

// CheckLogo checks the content of a logo: a PNG or JPEG file of at most MaxLogo bytes whose image is at most
// 1024 pixels on each side. What passes is accepted by the kit as an image of an email.
func CheckLogo(data []byte) error {
	if len(data) == 0 || len(data) > MaxLogo {
		return invalid("the logo must be a file of 1 byte to 32 KiB")
	}
	if t := http.DetectContentType(data); t != "image/png" && t != "image/jpeg" {
		return invalid("the logo must be a PNG or JPEG file")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > maxLogoSide || cfg.Height > maxLogoSide {
		return invalid("the logo is not a valid image of at most 1024 by 1024 pixels")
	}
	return nil
}

// Logos is the folder of the logos of the channels in a state directory. A logo is a copy of the file the operator
// named, kept private to the service like the other state files.
type Logos struct{ dir string }

// OpenLogos returns the logos in stateDir; nothing is created before the first Save.
func OpenLogos(stateDir string) Logos { return Logos{dir: filepath.Join(stateDir, logosDir)} }

func (l Logos) path(channel string) string { return filepath.Join(l.dir, channel+".img") }

// Save checks the logo and stores it for the channel, replacing an earlier one.
func (l Logos) Save(channel string, data []byte) error {
	if l.dir == "" || !ValidName(channel) {
		return invalid("the channel name is not valid")
	}
	if err := CheckLogo(data); err != nil {
		return err
	}
	if err := os.MkdirAll(l.dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(l.dir, ".logo-*")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	err = errors.Join(err, f.Chmod(0o600), f.Sync(), f.Close())
	if err == nil {
		err = os.Rename(f.Name(), l.path(channel))
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

// Load returns the logo of the channel, checked again: a file that is gone, swapped for something else or damaged is
// an error, and the email then goes out without it.
func (l Logos) Load(channel string) ([]byte, error) {
	if l.dir == "" || !ValidName(channel) {
		return nil, errors.New("invalid channel name")
	}
	f, err := os.OpenFile(l.path(channel), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("the logo is not a regular file")
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxLogo+1))
	if err != nil {
		return nil, err
	}
	if err := CheckLogo(data); err != nil {
		return nil, fmt.Errorf("the logo of the channel is not usable: %w", err)
	}
	return data, nil
}

// Remove deletes the logo of the channel; a logo that is not there is no failure.
func (l Logos) Remove(channel string) error {
	if !ValidName(channel) {
		return nil
	}
	if err := os.Remove(l.path(channel)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// For returns the logo of the channel: nil when the channel has none, and an error, with nil, when it has one that
// cannot be read or is not usable. A nil Logos has none.
func (l *Logos) For(c Channel) ([]byte, error) {
	if l == nil || l.dir == "" || !c.Logo {
		return nil, nil
	}
	data, err := l.Load(c.Name)
	if err != nil {
		return nil, err
	}
	return data, nil
}

// WithLook returns c with its own look changed: a nil string leaves a setting as it is and an empty one clears it, a
// logo marks the channel as having one (the caller stores it with Logos.Save) and clearLogo marks it as having none.
func (c Channel) WithLook(sender, accent, footer *string, logo []byte, clearLogo bool) Channel {
	for _, p := range []struct{ dst, v *string }{{&c.SenderName, sender}, {&c.AccentColor, accent}, {&c.Footer, footer}} {
		if p.v != nil {
			*p.dst = *p.v
		}
	}
	c.Logo = len(logo) > 0 || (c.Logo && !clearLogo)
	return c
}

// ReadLogoFile reads the logo file at path for a command that hands it to the service, and checks it like the
// service does, so a bad file is refused before anything is sent. The command and the terminal interface read the
// file the same way.
func ReadLogoFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, invalid("the logo must be a regular file")
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxLogo+1))
	if err != nil {
		return nil, err
	}
	if err := CheckLogo(data); err != nil {
		return nil, err
	}
	return data, nil
}
