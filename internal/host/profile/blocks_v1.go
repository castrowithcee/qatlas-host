package profile

import (
	"fmt"
	"regexp"

	"go.yaml.in/yaml/v3"
	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

const (
	maxKeys          = 16
	maxPasswordBytes = 256
	maxPorts         = 64
	maxListed        = 32
	// PortRandom asks for a random SSH port from a sensible range instead of a fixed one.
	PortRandom = "random"
)

var (
	userName   = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)
	recipeName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	// knownAreas are the purpose areas a profile may name.
	knownAreas = []string{"deploy"}
)

type adminBlock struct{}

// ValidUserName reports whether name can be the administrator of a profile.
func ValidUserName(name string) bool { return userName.MatchString(name) }

func (adminBlock) Name() string { return "admin" }

// Validate needs at least one public key: the admin logs in with a key and the password only serves sudo.
func (adminBlock) Validate(n *yaml.Node, o Options) []string {
	m, probs := fields(n, "user", "keys", "password")
	if m == nil {
		return probs
	}
	if u, ok := m["user"]; !ok {
		probs = append(probs, "user is missing")
	} else {
		probs = append(probs, stringField(u, "user", 32, userName.MatchString)...)
	}
	probs = append(probs, validateKeys(m["keys"])...)
	if p, ok := m["password"]; ok {
		if !o.Setup {
			probs = append(probs, "a password is only allowed in a one-time setup file; remove it or check the file with --setup")
		} else {
			probs = append(probs, stringField(p, "password", maxPasswordBytes, nil)...)
		}
	}
	return probs
}

func validateKeys(n *yaml.Node) []string {
	if n == nil {
		return []string{"keys is missing; give at least one public SSH key"}
	}
	items, probs := list(n, "keys", maxKeys)
	for i, k := range items {
		key := fmt.Sprintf("keys[%d]", i)
		if p := stringField(k, key, 4096, nil); p != nil {
			probs = append(probs, p...)
		} else if !publicKey(k.Value) {
			probs = append(probs, key+" is not a public SSH key; paste one line as in authorized_keys")
		}
	}
	return probs
}

func publicKey(s string) bool {
	_, _, _, _, err := ssh.ParseAuthorizedKey([]byte(s))
	return err == nil
}

type sshBlock struct{}

func (sshBlock) Name() string { return "ssh" }

func (sshBlock) Validate(n *yaml.Node, _ Options) []string {
	m, probs := fields(n, "harden", "port")
	if m == nil {
		return probs
	}
	probs = append(probs, boolField(m, "harden")...)
	if p, ok := m["port"]; ok {
		if v, isInt := intOf(p); !isInt || v < 1 || v > 65535 {
			if p.Kind != yaml.ScalarNode || p.Value != PortRandom {
				probs = append(probs, `port must be a number from 1 to 65535 or "random"`)
			}
		}
	}
	return probs
}

type firewallBlock struct{}

func (firewallBlock) Name() string { return "firewall" }

func (firewallBlock) Validate(n *yaml.Node, _ Options) []string {
	m, probs := fields(n, "ports")
	if m == nil {
		return probs
	}
	p, ok := m["ports"]
	if !ok {
		return append(probs, "ports is missing")
	}
	// An empty list is valid here: the firewall is on and nothing more is open.
	if p.Kind == yaml.SequenceNode && len(p.Content) == 0 {
		return probs
	}
	items, lp := list(p, "ports", maxPorts)
	probs = append(probs, lp...)
	for i, it := range items {
		for _, s := range validatePort(it) {
			probs = append(probs, fmt.Sprintf("ports[%d]: %s", i, s))
		}
	}
	return probs
}

func validatePort(n *yaml.Node) []string {
	m, probs := fields(n, "port", "proto", "reason")
	if m == nil {
		return probs
	}
	if p, ok := m["port"]; !ok {
		probs = append(probs, "port is missing")
	} else if v, isInt := intOf(p); !isInt || v < 1 || v > 65535 {
		probs = append(probs, "port must be a number from 1 to 65535")
	}
	if p, ok := m["proto"]; ok {
		probs = append(probs, stringField(p, "proto", 3, func(s string) bool { return s == "tcp" || s == "udp" })...)
	}
	if r, ok := m["reason"]; !ok {
		probs = append(probs, "reason is missing; say why the port is open")
	} else {
		probs = append(probs, stringField(r, "reason", 200, nil)...)
	}
	return probs
}

type updatesBlock struct{}

func (updatesBlock) Name() string { return "updates" }

func (updatesBlock) Validate(n *yaml.Node, _ Options) []string {
	m, probs := fields(n, "automatic")
	if m == nil {
		return probs
	}
	if _, ok := m["automatic"]; !ok {
		probs = append(probs, "automatic is missing")
	}
	return append(probs, boolField(m, "automatic")...)
}

type recipesBlock struct{}

func (recipesBlock) Name() string { return "recipes" }

func (recipesBlock) Validate(n *yaml.Node, o Options) []string {
	items, probs := list(n, "recipes", maxListed)
	known := recipes.Default()
	for i, it := range items {
		key := fmt.Sprintf("recipes[%d]", i)
		if p := stringField(it, key, 64, recipeName.MatchString); p != nil {
			probs = append(probs, p...)
		} else if _, ok := known.Get(it.Value); !ok && o.KnownRecipes {
			probs = append(probs, key+": "+known.Unknown(it.Value).Error())
		}
	}
	return probs
}

type areasBlock struct{}

func (areasBlock) Name() string { return "areas" }

func (areasBlock) Validate(n *yaml.Node, _ Options) []string {
	return validateNames(n, "areas", func(s string) bool {
		for _, a := range knownAreas {
			if a == s {
				return true
			}
		}
		return false
	})
}

func validateNames(n *yaml.Node, key string, ok func(string) bool) []string {
	items, probs := list(n, key, maxListed)
	for i, it := range items {
		probs = append(probs, stringField(it, fmt.Sprintf("%s[%d]", key, i), 64, ok)...)
	}
	return probs
}
