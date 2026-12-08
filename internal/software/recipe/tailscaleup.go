package recipe

import (
	"errors"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// TailscaleUp signs the host in to a Tailscale network with `tailscale up` and an auth key. It is a block of its
// own because the key is a secret: the host change hands it to the program on standard input and never as an
// argument. KeySetting names the secret setting that holds the auth key, ServerSetting the setting with the
// address of a control server of one's own; empty means the service of Tailscale. Without a key the step does
// nothing.
type TailscaleUp struct{ KeySetting, ServerSetting string }

func (TailscaleUp) validate() error { return nil }
func (TailscaleUp) files() []string { return nil }
func (TailscaleUp) render(Recipe, string, map[string]string) ([]RenderedFile, error) {
	return nil, nil
}

func (t TailscaleUp) check(r Recipe) error {
	for _, s := range r.Settings {
		switch s.Key {
		case t.KeySetting:
			if !s.Secret() {
				return errors.New("the auth key must be a secret setting")
			}
		case t.ServerSetting:
			if s.Secret() || s.Kind != tui.FieldText || s.Valid == nil {
				return errors.New("the server must be a checked text setting")
			}
		}
	}
	if !hasSetting(r, t.KeySetting) || !hasSetting(r, t.ServerSetting) {
		return errors.New("the auth key and the server need settings of the recipe")
	}
	return nil
}

func hasSetting(r Recipe, key string) bool {
	for _, s := range r.Settings {
		if s.Key == key {
			return true
		}
	}
	return false
}

var hostName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)

// CheckServerURL accepts the address of a control server: https, a host name or an IP address with an optional
// port, no credentials, query or fragment, and at most a plain path. The error never holds the value.
func CheckServerURL(v string) error {
	u, err := url.Parse(v)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		u.ForceQuery || u.Opaque != "" || (u.Path != "" && u.Path != "/") || !plainText(v) || !validHostPort(u) {
		return errors.New("the address must be https://host or https://host:port, without credentials, query or fragment")
	}
	return nil
}

func plainText(v string) bool {
	return strings.IndexFunc(v, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) < 0
}

func validHostPort(u *url.URL) bool {
	if _, err := netip.ParseAddr(u.Hostname()); err != nil && !hostName.MatchString(u.Hostname()) {
		return false
	}
	n, err := strconv.Atoi(u.Port())
	return u.Port() == "" || (err == nil && n >= 1 && n <= 65535)
}
