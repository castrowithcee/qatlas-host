package pairings

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxGroupName is the longest name of a group, in characters.
const MaxGroupName = 40

var (
	// ErrGroupName is the base of every refused group name.
	ErrGroupName = errors.New("the name of a group is not valid")
	// ErrNoGroup is a group that no host belongs to.
	ErrNoGroup = errors.New("no host belongs to this group")
	// ErrGroupTaken is a rename onto the name of another group.
	ErrGroupTaken = errors.New("another group has this name")
	// ErrUnknownHost is a host name that no pairing has.
	ErrUnknownHost = errors.New("no coupled host has this name")
)

// CleanGroupName returns name without space at its ends, or an error wrapping ErrGroupName when it is empty, longer
// than MaxGroupName characters or holds a character that does not print.
func CleanGroupName(name string) (string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return "", fmt.Errorf("%w: it is empty", ErrGroupName)
	case utf8.RuneCountInString(name) > MaxGroupName:
		return "", fmt.Errorf("%w: it is longer than %d characters", ErrGroupName, MaxGroupName)
	case strings.IndexFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0:
		return "", fmt.Errorf("%w: it holds a character that does not print", ErrGroupName)
	}
	return name, nil
}

// SetGroup puts the hosts called hosts, by name of the pairing, into group, or out of any group when group is empty.
// An unknown host refuses the whole change.
func (s *Store) SetGroup(group string, hosts []string, name func(Pairing) string) error {
	if group != "" {
		var err error
		if group, err = CleanGroupName(group); err != nil {
			return err
		}
	}
	_, err := s.store.Update(func(d doc) (doc, error) {
		d, err := s.upgrade(d)
		if err != nil {
			return d, err
		}
		for _, h := range hosts {
			i := indexOfHost(d.Pairings, h, name)
			if i < 0 {
				return d, fmt.Errorf("%w: %s", ErrUnknownHost, h)
			}
			d.Pairings[i].Group = group
		}
		return d, nil
	})
	return err
}

func indexOfHost(list []Pairing, host string, name func(Pairing) string) int {
	for i, p := range list {
		if name(p) == host {
			return i
		}
	}
	return -1
}

// RenameGroup gives every host of group from the name to. A group no host belongs to, or a name another group holds,
// is refused.
func (s *Store) RenameGroup(from, to string) error {
	to, err := CleanGroupName(to)
	if err != nil {
		return err
	}
	_, err = s.store.Update(func(d doc) (doc, error) {
		d, err := s.upgrade(d)
		if err != nil {
			return d, err
		}
		found := false
		for _, p := range d.Pairings {
			found = found || p.Group == from
			if p.Group == to && from != to {
				return d, ErrGroupTaken
			}
		}
		if !found || from == "" {
			return d, ErrNoGroup
		}
		for i := range d.Pairings {
			if d.Pairings[i].Group == from {
				d.Pairings[i].Group = to
			}
		}
		return d, nil
	})
	return err
}
