// Package keyescrow encrypts the key of a backup target to one control station, so that a host can hand it over and
// only that station reads it. It knows no file and no protocol.
package keyescrow

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"filippo.io/age"
)

// sealedFormat is the format number of the text inside a sealed key.
const sealedFormat = 1

const (
	// maxKey is the longest key of a backup target, that of a repository qhost took over.
	maxKey = 4096
	// maxPlain leaves room for a key of which JSON escapes every byte.
	maxPlain = 32 << 10
	// MaxSealed bounds a sealed key as text.
	MaxSealed = 48 << 10
)

// Key is the private key a control station reads sealed keys with. It is apart from its SSH key, so a swap of that
// one leaves everything sealed before readable.
type Key struct{ id *age.X25519Identity }

// NewKey makes a key.
func NewKey() (Key, error) {
	id, err := age.GenerateX25519Identity()
	return Key{id}, err
}

// ParseKey reads the form of Text. The error never holds the text.
func ParseKey(text string) (Key, error) {
	id, err := age.ParseX25519Identity(text)
	if err != nil {
		return Key{}, errors.New("no usable age X25519 key")
	}
	return Key{id}, nil
}

// Text is the private key as it is stored, a secret.
func (k Key) Text() string { return k.id.String() }

// Recipient is the public half of k, which a host seals to.
func (k Key) Recipient() string { return k.id.Recipient().String() }

// ValidRecipient reports whether s is the public half of a Key in its one canonical form.
func ValidRecipient(s string) bool {
	_, err := parseRecipient(s)
	return err == nil
}

func parseRecipient(s string) (*age.X25519Recipient, error) {
	r, err := age.ParseX25519Recipient(s)
	if err != nil || r.String() != s {
		return nil, errors.New("no age X25519 recipient")
	}
	// Nothing can be encrypted to a point of low order, which only this shows.
	if _, err := r.Wrap(make([]byte, 16)); err != nil {
		return nil, errors.New("no usable age X25519 recipient")
	}
	return r, nil
}

// sealed is the text inside a sealed key. It names the target, so that a sealed key of another target is not taken
// for this one.
type sealed struct {
	Format int    `json:"format"`
	Target string `json:"target"`
	Key    string `json:"key"`
}

// validKey keeps out what no backup key holds and what could act on the terminal that shows it.
func validKey(key string) bool {
	return key != "" && len(key) <= maxKey && utf8.ValidString(key) &&
		!strings.ContainsFunc(key, func(r rune) bool { return r != '\t' && unicode.IsControl(r) })
}

// Seal encrypts key, the key of the backups of target, to recipient alone and returns it as base64 text.
func Seal(recipient, target, key string) (string, error) {
	to, err := parseRecipient(recipient)
	if err != nil {
		return "", err
	}
	if target == "" || !validKey(key) {
		return "", errors.New("no target, or a key in a form that cannot be kept")
	}
	plain, err := json.Marshal(sealed{Format: sealedFormat, Target: target, Key: key})
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	w, err := age.Encrypt(&out, to)
	if err != nil {
		return "", err
	}
	if _, err := w.Write(plain); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(out.Bytes()), nil
}

// Open returns the key in text, which Seal made for k and target. text comes from another host: its size is bounded
// and no error holds a part of what is inside.
func (k Key) Open(text, target string) (string, error) {
	if len(text) > MaxSealed {
		return "", errors.New("the sealed key is too large")
	}
	raw, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		return "", errors.New("the sealed key is damaged")
	}
	r, err := age.Decrypt(bytes.NewReader(raw), k.id)
	if err != nil {
		return "", errors.New("the sealed key is damaged or not made for this control station")
	}
	plain, err := io.ReadAll(io.LimitReader(r, maxPlain+1))
	if err != nil || len(plain) > maxPlain {
		return "", errors.New("the sealed key is damaged or too large")
	}
	var number struct {
		Format int `json:"format"`
	}
	if json.Unmarshal(plain, &number) == nil && number.Format > sealedFormat {
		return "", fmt.Errorf("the sealed key has format %d, newer than the %d this version reads", number.Format, sealedFormat)
	}
	var s sealed
	dec := json.NewDecoder(bytes.NewReader(plain))
	dec.DisallowUnknownFields()
	if dec.Decode(&s) != nil || !atEnd(dec) || s.Format != sealedFormat || !validKey(s.Key) {
		return "", errors.New("the sealed key holds no key of a backup target")
	}
	if s.Target != target {
		return "", errors.New("the sealed key belongs to another backup target")
	}
	return s.Key, nil
}

func atEnd(dec *json.Decoder) bool {
	_, err := dec.Token()
	return errors.Is(err, io.EOF)
}
