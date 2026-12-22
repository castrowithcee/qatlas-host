// Package stationorder signs and checks the order of a control station: one action it wants a host to run without an
// approval. The station signs with the key the host holds of it, so the order proves who gave it, no matter who hands
// it over. An order names the one host it is for, ends after a short time and carries a number of its own, so that
// whoever runs it can refuse a second use. Whether the action is allowed is not decided here. The package also makes
// and checks the voucher by which an invitation passes what it allows on to the key of the station; see Vouch.
package stationorder

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/ssh"
)

const (
	// Format is the number of the form of an order; an order of another number is refused.
	Format = 1
	// MaxSize bounds a signed order.
	MaxSize = 8 << 10
	// Lifetime is how long an order may be run after it was made.
	Lifetime = 2 * time.Minute
	// maxAhead is how far the clock of a station may run ahead of that of the host.
	maxAhead = time.Minute

	maxArgs = 32

	// purpose stands before the signed bytes and is never sent. It keeps a signature of the same key for anything else
	// from counting as an order: what SSH signs starts with a length, whose first byte is 0, or with SSHSIG.
	purpose = "qhost control station order\x00"
)

// The reasons an order is refused.
var (
	ErrDamaged   = errors.New("the order is not one this program reads")
	ErrStation   = errors.New("the order names no control station with a key that may sign orders")
	ErrSignature = errors.New("the order is not signed with the key of the control station it names")
	ErrHost      = errors.New("the order is for another host")
	ErrExpired   = errors.New("the order has expired")
	ErrTooFar    = errors.New("the order ends too far in the future; the clock of the control station may be wrong")
)

// Order is what a control station signs.
type Order struct {
	Format int `json:"v"`
	// Host is the SHA256 fingerprint of the host key of the host the order is for, as the pairing holds it.
	Host string `json:"host"`
	// Station is the id of the station on that host.
	Station string   `json:"station"`
	Action  string   `json:"action"`
	Args    []string `json:"args"`
	// Number is random and belongs to this order alone. Who runs orders keeps it until Expires and refuses it then.
	Number string `json:"number"`
	// Expires is the end of the order in seconds of Unix time.
	Expires int64 `json:"expires"`
}

// signed is the form an order travels in: the signature covers purpose and the bytes of Order as they are here.
type signed struct {
	Order     []byte `json:"order"`
	Signature []byte `json:"signature"`
}

var (
	hostPattern    = regexp.MustCompile(`^SHA256:[A-Za-z0-9+/]{43}$`)
	stationPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	actionPattern  = regexp.MustCompile(`^[a-z][a-z0-9-]*\.[a-z][a-z0-9-]*$`)
	numberPattern  = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

func (o Order) valid() bool {
	for _, a := range o.Args {
		if !utf8.ValidString(a) || strings.ContainsFunc(a, unicode.IsControl) {
			return false
		}
	}
	return o.Format == Format && hostPattern.MatchString(o.Host) && stationPattern.MatchString(o.Station) &&
		actionPattern.MatchString(o.Action) && o.Args != nil && len(o.Args) <= maxArgs && numberPattern.MatchString(o.Number)
}

// New returns the order of station for host to run action with args, made at now, with a number of its own.
func New(host, station, action string, args []string, now time.Time) Order {
	var number [16]byte
	_, _ = rand.Read(number[:]) // never fails
	return Order{Format: Format, Host: host, Station: station, Action: action, Args: append([]string{}, args...),
		Number: hex.EncodeToString(number[:]), Expires: now.Add(Lifetime).Unix()}
}

// Sign returns o signed with key, the ssh-ed25519 key the host holds of the station.
func Sign(key ssh.Signer, o Order) ([]byte, error) {
	if key == nil || key.PublicKey().Type() != ssh.KeyAlgoED25519 {
		return nil, errors.New("an order is signed with an ssh-ed25519 key")
	}
	if !o.valid() {
		return nil, errors.New("the order is incomplete or holds a value that no order may hold")
	}
	raw, err := json.Marshal(o)
	if err != nil {
		return nil, err
	}
	sig, err := key.Sign(rand.Reader, message(raw))
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(signed{Order: raw, Signature: sig.Blob})
	if err == nil && len(data) > MaxSize {
		err = errors.New("the order is too large")
	}
	if err != nil {
		return nil, err
	}
	return data, nil
}

// ActionOf returns the action the signed order in data names, unchecked and empty when there is none. It only helps to
// choose who gets the order; Verifier.Open decides what it is worth.
func ActionOf(data []byte) string {
	action, _ := TargetOf(data)
	return action
}

// TargetOf is ActionOf with the arguments of the order, for a log that tells what was asked for.
func TargetOf(data []byte) (action string, args []string) {
	var s signed
	var o Order
	if len(data) > MaxSize || decode(data, &s) != nil || decode(s.Order, &o) != nil {
		return "", nil
	}
	return o.Action, o.Args
}

func message(order []byte) []byte { return append([]byte(purpose), order...) }

// Verifier is what a host knows itself, from files only root writes, to check an order.
type Verifier struct {
	// Key returns the key the station may sign orders with, nil for none.
	Key func(station string) ssh.PublicKey
	// Host reports whether fingerprint is that of a host key of this host. It is asked for a signed order only.
	Host func(fingerprint string) (bool, error)
	Now  func() time.Time
}

// Open returns the order in data if the station it names signed it for this host and it has not ended. It does not
// know whether the order was used before and whether its action is allowed.
func (v Verifier) Open(data []byte) (Order, error) {
	var s signed
	var o Order
	if len(data) > MaxSize || decode(data, &s) != nil || decode(s.Order, &o) != nil || !o.valid() {
		return Order{}, ErrDamaged
	}
	key := v.Key(o.Station)
	if key == nil || key.Type() != ssh.KeyAlgoED25519 {
		return Order{}, ErrStation
	}
	if key.Verify(message(s.Order), &ssh.Signature{Format: ssh.KeyAlgoED25519, Blob: s.Signature}) != nil {
		return Order{}, ErrSignature
	}
	if own, err := v.Host(o.Host); err != nil {
		return Order{}, err
	} else if !own {
		return Order{}, ErrHost
	}
	now, end := v.Now(), time.Unix(o.Expires, 0)
	switch {
	case !now.Before(end):
		return Order{}, ErrExpired
	case end.After(now.Add(Lifetime + maxAhead)):
		return Order{}, ErrTooFar
	}
	return o, nil
}

// decode reads data into v only if it is exactly what this package writes for v, so that a repeated, unknown or
// otherwise spelled member, white space and anything after the end are refused.
func decode(data []byte, v any) error {
	if err := json.Unmarshal(data, v); err != nil {
		return err
	}
	again, err := json.Marshal(v)
	if err == nil && !bytes.Equal(again, data) {
		err = ErrDamaged
	}
	return err
}
