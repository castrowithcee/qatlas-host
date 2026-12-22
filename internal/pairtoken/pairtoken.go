// Package pairtoken encodes and decodes the token that couples a control station to a host: one line a person
// copies from the host to the station. It holds where to connect, which host key to expect, the id and role the
// station gets, when the invitation ends and the private key of the single-use login. Host and station share
// this package, so both read exactly the same form. The token is a secret: it is shown once and kept nowhere.
package pairtoken

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
)

// Prefix starts every token, so that a pasted token is recognised and a pasted something else is not mistaken.
const Prefix = "qhost-pair-"

// The numbers of the forms of the token; a token of another number is refused.
const (
	Format = 1
	// FormatOwnServer is the form of a token with OwnServer. An earlier release, which knows neither that nor a voucher,
	// refuses it by its number before it connects.
	FormatOwnServer = 2
)

// MaxSize bounds an encoded token, the prefix included.
const MaxSize = 4 << 10

// The roles of a control station.
const (
	RoleRead    = "read"
	RolePropose = "propose"
)

// Token is the content of a token.
type Token struct {
	Format  int    `json:"v"`
	Address string `json:"address"`
	Port    int    `json:"port"`
	// HostKeyType and HostKeyFingerprint (SHA256, as ssh-keygen shows it) name the one host key the station
	// accepts, so that it asks for exactly this algorithm.
	HostKeyType        string    `json:"host_key_type"`
	HostKeyFingerprint string    `json:"host_key_fingerprint"`
	ID                 string    `json:"id"`
	Role               string    `json:"role"`
	Expires            time.Time `json:"expires"`
	// Key is the private key of the single-use login, in OpenSSH PEM form.
	Key string `json:"key"`
	// OwnServer says that the invitation allows the station actions without an approval, so the host takes a voucher of
	// Key for the permanent key of the station. The token itself allows nothing.
	OwnServer bool `json:"own_server,omitempty"`
}

// Expired reports whether the invitation has ended at now. The caller passes the clock.
func (t Token) Expired(now time.Time) bool { return !now.Before(t.Expires) }

// Encode returns the token as one line. It refuses a token that Decode would refuse.
func Encode(t Token) (string, error) {
	t.Format = formatOf(t)
	if err := t.check(); err != nil {
		return "", err
	}
	raw, err := json.Marshal(t)
	if err != nil {
		return "", err
	}
	s := Prefix + base64.RawURLEncoding.EncodeToString(raw)
	if len(s) > MaxSize {
		return "", errors.New("the token is too large")
	}
	return s, nil
}

// Decode reads a token, ignoring white space around it. It refuses a missing prefix, another form number, an
// unknown field, data after the token and a token over MaxSize. It does not look at the expiry; see Expired.
func Decode(s string) (Token, error) {
	s = strings.TrimSpace(s)
	if len(s) > MaxSize {
		return Token{}, errors.New("the token is too large")
	}
	body, ok := strings.CutPrefix(s, Prefix)
	if !ok {
		return Token{}, errors.New("this is not a pairing token")
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return Token{}, errors.New("the token is damaged")
	}
	var probe struct {
		Format int `json:"v"`
	}
	if json.Unmarshal(raw, &probe) == nil && probe.Format != Format && probe.Format != FormatOwnServer {
		return Token{}, errors.New("the token has another format number than this program reads")
	}
	var t Token
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&t); err != nil {
		return Token{}, errors.New("the token is damaged")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Token{}, errors.New("the token is damaged")
	}
	if err := t.check(); err != nil {
		return Token{}, err
	}
	return t, nil
}

func formatOf(t Token) int {
	if t.OwnServer {
		return FormatOwnServer
	}
	return Format
}

func (t Token) check() error {
	switch {
	case t.Format != formatOf(t):
		return errors.New("the token has another format number than this program reads")
	case t.Address == "" || t.Port < 1 || t.Port > 65535:
		return errors.New("the token has no usable address or port")
	case t.HostKeyType == "" || !strings.HasPrefix(t.HostKeyFingerprint, "SHA256:"):
		return errors.New("the token has no usable host key")
	case t.ID == "" || (t.Role != RoleRead && t.Role != RolePropose) || t.Key == "" || t.Expires.IsZero():
		return errors.New("the token is incomplete")
	case t.OwnServer && t.Role != RolePropose:
		return errors.New("the token allows actions without an approval to a role that has none")
	}
	return nil
}
