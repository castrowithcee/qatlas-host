package profilehost

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// readAdmin reads the accounts, which needs root for the shadow file and the keys of other users.
func readAdmin(h *hostadmin.Host) (profile.AdminPlanner, error) {
	users, err := usersAsRoot(h)
	if err != nil {
		return nil, err
	}
	return adminPlanner(users), nil
}

func usersAsRoot(h *hostadmin.Host) ([]hostadmin.User, error) {
	users, err := h.Users()
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(users, func(u hostadmin.User) bool { return u.Locked == nil }) {
		return nil, errors.New("run 'sudo qhost profile compare': the shadow file of the accounts cannot be read")
	}
	return users, nil
}

func adminPlanner(users []hostadmin.User) profile.AdminPlanner {
	return func(name string, lines []string) (profile.AdminNeed, error) {
		n := profile.AdminNeed{User: name}
		keys, err := adminKeys(lines)
		if err != nil {
			return n, err
		}
		if name == "root" {
			n.Open = "root is not an administrator account of qhost"
			return n, nil
		}
		i := slices.IndexFunc(users, func(u hostadmin.User) bool { return u.Name == name })
		if i < 0 {
			n.NoUser, n.Steps = true, []profile.Step{createStep(name, keys)}
			return n, nil
		}
		return completeAdmin(n, users[i], keys)
	}
}

// adminKeys checks the keys as the actions do and drops one that is named twice.
func adminKeys(lines []string) ([]hostchange.Key, error) {
	var keys []hostchange.Key
	for _, l := range lines {
		k, err := hostchange.ParseKey(l)
		if err != nil {
			return nil, fmt.Errorf("an SSH key of the profile is refused: %w", err)
		}
		if !slices.ContainsFunc(keys, func(o hostchange.Key) bool { return o.Fingerprint == k.Fingerprint }) {
			keys = append(keys, k)
		}
	}
	return keys, nil
}

func createStep(name string, keys []hostchange.Key) profile.Step {
	step := profile.Step{Action: hostchange.ActionUserCreate, Args: []string{name, hostchange.OptionAdmin}, Password: true}
	for _, k := range keys {
		step.Keys = append(step.Keys, k.Line)
	}
	return step
}

// completeAdmin adds what the existing user lacks to n.
func completeAdmin(n profile.AdminNeed, u hostadmin.User, keys []hostchange.Key) (profile.AdminNeed, error) {
	if u.SSHKeys == nil {
		return n, fmt.Errorf("the SSH keys of %s cannot be read", u.Name)
	}
	n.NoRights = !u.Admin
	if n.NoRights {
		n.Steps = append(n.Steps, profile.Step{Action: hostchange.ActionUserSetAdmin, Args: []string{u.Name, "on"}})
	}
	for _, k := range keys {
		if !slices.ContainsFunc(u.SSHKeys, func(h hostadmin.SSHKey) bool { return h.Fingerprint == k.Fingerprint }) {
			n.MissingKeys = append(n.MissingKeys, profile.AdminKey{Fingerprint: k.Fingerprint, Comment: k.Comment})
			n.Steps = append(n.Steps, profile.Step{Action: hostchange.ActionUserAddKey, Args: []string{u.Name}, Keys: []string{k.Line}})
		}
	}
	if len(n.Steps) > 0 {
		switch {
		case u.UID == 0 || u.System:
			n.Open = "a system account cannot be the administrator"
		case *u.Locked:
			n.Open = "the account has no usable password"
		}
		if n.Open != "" {
			n.Steps = nil
		}
	}
	return n, nil
}

// Input is the standard input of the action of a step, nil for one that takes none. The password of a step that asks
// for one comes from the person who runs it; a preview passes a placeholder.
func Input(s profile.Step, password []byte) ([]byte, error) {
	switch {
	case s.Action == hostchange.ActionUserCreate:
		if len(password) == 0 {
			return nil, errors.New("a password is needed")
		}
		return json.Marshal(hostchange.CreateInput{Password: string(password), Keys: s.Keys})
	case s.Action == hostchange.ActionUserAddKey && len(s.Keys) == 1:
		return []byte(s.Keys[0]), nil
	case s.ByPerson():
		return nil, fmt.Errorf("qhost cannot give %s its input", s.Action)
	}
	return nil, nil
}
