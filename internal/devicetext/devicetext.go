// Package devicetext encodes and decodes the two texts that bring a new device to the hosts of a control station: the
// request the new device makes, which a person takes to the control station that is coupled already, and the list of
// hosts that comes back. Neither holds a secret: public keys, addresses, names and states only. Both are input of
// someone else, so each is bounded and checked as a whole before anything of it is used or shown.
package devicetext

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/pairtoken"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
)

// The two texts start with their prefix, so that a pasted text is recognised, and end with End, so that one that was cut
// off is not mistaken for a whole one.
const (
	RequestPrefix = "qhost-device-"
	ListPrefix    = "qhost-hosts-"
	End           = "."
)

// Format is the number of the form of both texts; a text of another number is refused.
const Format = 1

const (
	// MaxSize bounds a text without white space, so that it fits into one request to the host service.
	MaxSize = 56 << 10
	// MaxHosts bounds the hosts of one list.
	MaxHosts = 200
	// maxRaw bounds a text with the line ends of Wrap and what a paste adds.
	maxRaw = 2 * MaxSize
	// lineLength is short enough for a terminal, whose input line is bounded.
	lineLength = 76
)

// Request is what a new device says of itself.
type Request struct {
	Format int `json:"v"`
	// Name becomes the id of the device on each host, in the form of control.ValidStationID.
	Name string `json:"name"`
	// Key is the base64 blob of the ssh-ed25519 public key of the device.
	Key string `json:"key"`
	// Escrow is the public key the hosts encrypt their backup keys to.
	Escrow string `json:"escrow"`
}

// Fingerprint is the SHA256 fingerprint of the key of a checked request.
func (r Request) Fingerprint() string { return stationkeys.Key{Key: r.Key}.Fingerprint() }

// List are the hosts for the device whose key has the SHA256 fingerprint Device.
type List struct {
	Format int    `json:"v"`
	Device string `json:"device"`
	Hosts  []Host `json:"hosts"`
}

// Host is one host of a List: how it is reached and proves itself, and how the device stands there. A host has no name of
// its own: a control station calls it by its way.
type Host struct {
	Address            string          `json:"address,omitempty"`
	Port               int             `json:"port,omitempty"`
	Relay              *pairings.Relay `json:"relay,omitempty"`
	HostKeyType        string          `json:"host_key_type"`
	HostKeyFingerprint string          `json:"host_key_fingerprint"`
	Group              string          `json:"group,omitempty"`
	// ID and Role are what the host admits the device as.
	ID   string `json:"id"`
	Role string `json:"role"`
	// State is that of control.ValidDeviceState, as the host answered the control station that made the list.
	State string `json:"state"`
}

// Pairing is h as a pairing of the device whose key has the fingerprint key.
func (h Host) Pairing(key string) pairings.Pairing {
	return pairings.Pairing{Address: h.Address, Port: h.Port, Relay: h.Relay, HostKeyType: h.HostKeyType, HostKeyFingerprint: h.HostKeyFingerprint,
		ID: h.ID, Role: h.Role, Group: h.Group, KeyFingerprint: key, Admission: h.State}
}

// EncodeRequest returns the text of r. It refuses what DecodeRequest would refuse.
func EncodeRequest(r Request) (string, error) {
	r.Format = Format
	if err := r.check(); err != nil {
		return "", err
	}
	return encode(RequestPrefix, r)
}

// DecodeRequest reads the text of a new device. White space is ignored.
func DecodeRequest(s string) (Request, error) {
	var r Request
	if err := decode(RequestPrefix, s, &r); err != nil {
		return Request{}, err
	}
	if err := r.check(); err != nil {
		return Request{}, err
	}
	return r, nil
}

// EncodeList returns the text of l. It refuses what DecodeList would refuse.
func EncodeList(l List) (string, error) {
	l.Format = Format
	if err := l.check(); err != nil {
		return "", err
	}
	return encode(ListPrefix, l)
}

// DecodeList reads the list of hosts. White space is ignored.
func DecodeList(s string) (List, error) {
	var l List
	if err := decode(ListPrefix, s, &l); err != nil {
		return List{}, err
	}
	if err := l.check(); err != nil {
		return List{}, err
	}
	return l, nil
}

// Wrap breaks a text into lines that fit a terminal, also as input.
func Wrap(text string) string {
	var b strings.Builder
	for len(text) > lineLength {
		b.WriteString(text[:lineLength] + "\n")
		text = text[lineLength:]
	}
	return b.String() + text
}

// Compact takes the white space out of a text.
func Compact(s string) string { return strings.Join(strings.Fields(s), "") }

// Read reads one text from r up to its End, the end of r or an empty line after its first one, and no more than a text may
// hold.
func Read(r io.ByteReader) (string, error) {
	var b, line []byte
	for len(b) <= maxRaw {
		c, err := r.ReadByte()
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		if err == nil && c != '\n' {
			line = append(line, c)
			b = append(b, c)
			continue
		}
		done := len(bytes.TrimSpace(line)) == 0 || bytes.HasSuffix(bytes.TrimSpace(line), []byte(End))
		if err != nil || done && len(bytes.TrimSpace(b)) > 0 {
			break
		}
		line, b = nil, append(b, '\n')
	}
	return Compact(string(b)), nil
}

func encode(prefix string, v any) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	s := prefix + base64.RawURLEncoding.EncodeToString(raw) + End
	if len(s) > MaxSize {
		return "", errTooLarge
	}
	return s, nil
}

var (
	errTooLarge = errors.New("the text is too large")
	errDamaged  = errors.New("the text is damaged")
)

// decode reads the form of a text with prefix; no error repeats anything of it.
func decode(prefix, s string, into any) error {
	if len(s) > maxRaw {
		return errTooLarge
	}
	s = Compact(s)
	body, ok := strings.CutPrefix(s, prefix)
	switch {
	case len(s) > MaxSize:
		return errTooLarge
	case !ok:
		return wrongKind(s)
	}
	if body, ok = strings.CutSuffix(body, End); !ok {
		return errors.New("the text is not complete: it ends with a point")
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return errDamaged
	}
	var probe struct {
		Format *int `json:"v"`
	}
	if json.Unmarshal(raw, &probe) != nil || probe.Format == nil {
		return errDamaged
	}
	if *probe.Format != Format {
		return fmt.Errorf("the text has the format number %d, and this version of qhost reads %d; use the same version of qhost on both devices", *probe.Format, Format)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		if strings.Contains(err.Error(), "unknown field") {
			return errors.New("the text holds a field this version of qhost does not know")
		}
		return errDamaged
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errDamaged
	}
	return nil
}

func wrongKind(s string) error {
	switch {
	case strings.HasPrefix(s, RequestPrefix):
		return errors.New("this is the text of a new device, not a list of hosts")
	case strings.HasPrefix(s, ListPrefix):
		return errors.New("this is a list of hosts, not the text of a new device")
	case strings.HasPrefix(s, pairtoken.Prefix):
		return errors.New("this is a pairing token, a secret for 'qhost control redeem' only")
	}
	return errors.New("this is no text of qhost for a new device")
}

func (r Request) check() error {
	switch {
	case !control.ValidStationID(r.Name):
		return errors.New("the name of a device has 1 to 32 lowercase letters, digits and dashes and starts with a letter or digit")
	case !stationkeys.ValidEd25519(r.Key):
		return errors.New("the text holds no ssh-ed25519 public key")
	case !keyescrow.ValidRecipient(r.Escrow):
		return errors.New("the text holds no public key for the backup keys")
	}
	return nil
}

var fingerprintPattern = regexp.MustCompile(`^SHA256:[A-Za-z0-9+/]{43}$`)

// hostKeyTypes are the plain key types a host presents; stationdial accepts no other.
var hostKeyTypes = map[string]bool{ssh.KeyAlgoED25519: true, ssh.KeyAlgoRSA: true, ssh.KeyAlgoECDSA256: true, ssh.KeyAlgoECDSA384: true, ssh.KeyAlgoECDSA521: true}

func (l List) check() error {
	switch {
	case !fingerprintPattern.MatchString(l.Device):
		return errors.New("the list does not name the key of the device it is for")
	case len(l.Hosts) == 0:
		return errors.New("the list holds no host")
	case len(l.Hosts) > MaxHosts:
		return fmt.Errorf("the list holds more than %d hosts", MaxHosts)
	}
	keys := map[string]bool{}
	for i, h := range l.Hosts {
		if err := h.check(); err != nil {
			return fmt.Errorf("host %d of the list: %w", i+1, err)
		}
		if keys[h.HostKeyFingerprint] {
			return fmt.Errorf("host %d of the list has the host key of another one", i+1)
		}
		keys[h.HostKeyFingerprint] = true
	}
	return nil
}

func (h Host) check() error {
	_, role := control.StationAccountOf(h.Role)
	switch {
	case !hostKeyTypes[h.HostKeyType] || !fingerprintPattern.MatchString(h.HostKeyFingerprint):
		return errors.New("the host key is not valid")
	case h.Address != "" && !control.ValidHostAddress(h.Address):
		return errors.New("the address is no IP address and no host name")
	case !control.ValidStationID(h.ID):
		return errors.New("the id of the device is not valid")
	case !role:
		return errors.New("the role of the device is not valid")
	case !control.ValidDeviceState(h.State):
		return errors.New("the state of the admission is not known")
	}
	if h.Group != "" {
		if name, err := pairings.CleanGroupName(h.Group); err != nil || name != h.Group {
			return errors.New("the name of the group is not valid")
		}
	}
	return h.Pairing("").CheckRoute()
}
