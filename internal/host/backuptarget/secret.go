package backuptarget

import (
	"bytes"
	"crypto/rand"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Input is the secret input of setting up a target: the key of the backups, the part of it that the person typed
// back to confirm that the key is saved, and the access to the target. Whoever sets up a target, the command line
// or the terminal interface, shows the key, asks for Confirm and only then hands Input to the action.
type Input struct {
	Key     string `json:"key"`
	Confirm string `json:"confirm"`
	Access  Access `json:"access,omitzero"`
}

// Access holds the secrets that reach a target; each kind uses only its own fields.
type Access struct {
	// Password logs in to an SFTP server with auth password or to a REST server with a user.
	Password string `json:"password,omitempty"`
	// PrivateKey is the SSH private key, in OpenSSH or PEM form without passphrase, of an SFTP server with auth key.
	PrivateKey string `json:"private_key,omitempty"`
	// KeyID and SecretKey are the access key of S3.
	KeyID     string `json:"key_id,omitempty"`
	SecretKey string `json:"secret_key,omitempty"`
}

// ErrNotConfirmed is an input whose key was not confirmed; nothing is set up then.
var ErrNotConfirmed = errors.New("the key of the backups was not confirmed as saved, so nothing is set up: type the last group of the key to confirm it")

var keyPattern = regexp.MustCompile(`^[\x21-\x7e]{16,256}$`)

// NewKey makes a key of the backups: 160 random bits as 8 groups of 4 lowercase letters and digits.
func NewKey() (string, error) {
	var b [20]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	text := strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b[:]))
	groups := make([]string, 0, len(text)/4)
	for i := 0; i < len(text); i += 4 {
		groups = append(groups, text[i:i+4])
	}
	return strings.Join(groups, "-"), nil
}

// ConfirmPart is what a person types back to confirm the key: its last group after the last dash, or its last 4
// characters when it has no dash.
func ConfirmPart(key string) string {
	if i := strings.LastIndexByte(key, '-'); i >= 0 && i < len(key)-1 {
		return key[i+1:]
	}
	if len(key) <= 4 {
		return key
	}
	return key[len(key)-4:]
}

// ParseInput reads the secret input and refuses a key that is not confirmed.
func ParseInput(secret []byte) (Input, error) {
	in, err := decodeInput(secret, `the input is JSON {"key": "...", "confirm": "...", "access": {...}}`)
	if err != nil {
		return Input{}, err
	}
	if !keyPattern.MatchString(in.Key) {
		return Input{}, errors.New("the key of the backups must have 16 to 256 printable characters without spaces")
	}
	if in.Confirm == "" || in.Confirm != ConfirmPart(in.Key) {
		return Input{}, ErrNotConfirmed
	}
	return in, nil
}

// ParseExistingInput reads the secret input of taking over a repository that exists: its key is the password restic
// has used so far, which the person types and so need not confirm. restic reads it back from its password file
// without the spaces at either end, so it must have none there; short keys are refused, since the runner would find
// them inside the arguments of the commands.
func ParseExistingInput(secret []byte) (Input, error) {
	in, err := decodeInput(secret, `the input is JSON {"key": "...", "access": {...}}`)
	if err != nil {
		return Input{}, err
	}
	if len(in.Key) < 8 || len(in.Key) > 4096 || strings.ContainsAny(in.Key, "\x00\r\n") || strings.TrimSpace(in.Key) != in.Key {
		return Input{}, errors.New("the key of the repository must have 8 to 4096 characters on one line, without a space at either end")
	}
	return in, nil
}

func decodeInput(secret []byte, form string) (Input, error) {
	var in Input
	dec := json.NewDecoder(bytes.NewReader(secret))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return Input{}, errors.New(form)
	}
	return in, nil
}

// Secrets lists the secret values of the input, the password also as it appears in a URL, for removing them from
// any text.
func (in Input) Secrets() [][]byte {
	escaped := strings.TrimPrefix(url.UserPassword("", in.Access.Password).String(), ":")
	var out [][]byte
	for _, v := range []string{in.Key, in.Access.Password, escaped, in.Access.PrivateKey, in.Access.KeyID, in.Access.SecretKey} {
		if v != "" {
			out = append(out, []byte(v))
		}
	}
	return out
}

// AccessContent is the content of the access credential of the target, nil when the target needs none: the private
// key for SFTP with a key, the password for SFTP with a password (read by sshpass), an AWS credentials file for S3
// and the repository with user and password for a REST server (read by restic as its repository file).
func AccessContent(t Target, a Access) ([]byte, error) {
	if !t.NeedsAccess() {
		return nil, nil
	}
	switch {
	case t.Kind == KindSFTP && t.Auth == AuthKey:
		if a.PrivateKey == "" || strings.ContainsRune(a.PrivateKey, 0) {
			return nil, errors.New("an SFTP target with auth key needs the private key")
		}
		return []byte(strings.TrimRight(a.PrivateKey, "\n") + "\n"), nil
	case t.Kind == KindSFTP:
		if err := oneLine("password", a.Password); err != nil {
			return nil, err
		}
		return []byte(a.Password + "\n"), nil
	case t.Kind == KindS3:
		if err := plainWord("access key ID", a.KeyID); err != nil {
			return nil, err
		}
		if err := plainWord("secret access key", a.SecretKey); err != nil {
			return nil, err
		}
		return fmt.Appendf(nil, "[default]\naws_access_key_id = %s\naws_secret_access_key = %s\n", a.KeyID, a.SecretKey), nil
	}
	if err := oneLine("password", a.Password); err != nil {
		return nil, err
	}
	u, err := url.Parse(t.URL)
	if err != nil {
		return nil, err
	}
	u.User = url.UserPassword(t.User, a.Password)
	return []byte("rest:" + u.String() + "\n"), nil
}

func oneLine(what, v string) error {
	if v == "" || strings.ContainsAny(v, "\x00\r\n") {
		return fmt.Errorf("the %s is missing or has more than one line", what)
	}
	return nil
}

func plainWord(what, v string) error {
	if v == "" || strings.ContainsFunc(v, func(r rune) bool { return r <= ' ' || r == 0x7f }) {
		return fmt.Errorf("the %s is missing or holds a space or control character", what)
	}
	return nil
}
