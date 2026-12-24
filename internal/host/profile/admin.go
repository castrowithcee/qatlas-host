package profile

import (
	"context"
	"errors"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The differences of the block admin, each followed by a user name or by a key, which the interface translates.
const (
	AdminUserMissing  = "missing administrator: "
	AdminRightMissing = "no administrator rights: "
	AdminKeyMissing   = "missing SSH key: "
	// AdminByHand marks an account without a step; the reason follows the name in parentheses.
	AdminByHand = "administrator to set up by hand: "
)

// AdminKey is a key of the profile the administrator does not have.
type AdminKey struct{ Fingerprint, Comment string }

// AdminNeed is what the wanted administrator still lacks. Keys, rights and the user itself are only ever added.
type AdminNeed struct {
	User             string
	NoUser, NoRights bool
	MissingKeys      []AdminKey
	// Open says why there is no step; Steps is empty then.
	Open  string
	Steps []Step
}

// AdminPlanner returns what the user with these keys still lacks. It fails where the host or a value cannot be read
// or does not fit. Other administrators and other keys are never named: the entry means at least these.
type AdminPlanner func(user string, keys []string) (AdminNeed, error)

// ReadsAsRoot: the keys of other users and the shadow file are readable by root only.
func (adminBlock) ReadsAsRoot() {}

// Read returns the AdminPlanner of the host.
func (adminBlock) Read(ctx context.Context, e Env) (any, error) {
	if e.Admin == nil {
		return nil, errors.New("no access to the accounts")
	}
	return e.Admin(ctx)
}

func adminNeed(want *yaml.Node, have any) (AdminNeed, error) {
	var a struct {
		User string
		Keys []string
	}
	plan, ok := have.(AdminPlanner)
	if !ok {
		return AdminNeed{}, errors.New("no access to the accounts")
	}
	if err := want.Decode(&a); err != nil || !userName.MatchString(a.User) || len(a.Keys) == 0 || len(a.Keys) > maxKeys {
		return AdminNeed{}, errors.New("the administrator of the profile does not fit the format")
	}
	return plan(a.User, a.Keys)
}

// readable reports a wanted administrator that cannot be compared, so that it is neither a match nor a difference.
func (adminBlock) readable(want *yaml.Node, have any) error {
	_, err := adminNeed(want, have)
	return err
}

// Compare names what the wanted administrator lacks.
func (adminBlock) Compare(want *yaml.Node, have any) []string {
	n, err := adminNeed(want, have)
	if err != nil {
		return []string{err.Error()}
	}
	// "; " separates the differences.
	clean := func(s string) string { return strings.ReplaceAll(s, "; ", ", ") }
	var out []string
	switch {
	case n.Open != "":
		return []string{AdminByHand + n.User + " (" + clean(n.Open) + ")"}
	case n.NoUser:
		return []string{AdminUserMissing + n.User}
	case n.NoRights:
		out = append(out, AdminRightMissing+n.User)
	}
	for _, k := range n.MissingKeys {
		text := AdminKeyMissing + k.Fingerprint
		if k.Comment != "" {
			text += " (" + clean(k.Comment) + ")"
		}
		out = append(out, text)
	}
	return out
}

// Plan creates the user, gives it the rights and adds the missing keys. No step takes anything away.
func (adminBlock) Plan(_ context.Context, _ Env, want *yaml.Node, have any) ([]Step, error) {
	n, err := adminNeed(want, have)
	if err != nil {
		return nil, err
	}
	return n.Steps, nil
}
