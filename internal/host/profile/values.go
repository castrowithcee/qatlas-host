package profile

import (
	"fmt"

	"go.yaml.in/yaml/v3"
)

// Admin is the administrator of a profile. The password is plain text from a one-time setup file: it has no
// text form, so printing a value of this type never shows it.
type Admin struct {
	User     string
	Keys     []string
	Password []byte
}

// String names the administrator and what is set, never the password or the keys.
func (a Admin) String() string {
	return fmt.Sprintf("admin %s with %d keys, password set: %t", a.User, len(a.Keys), len(a.Password) > 0)
}

// GoString keeps %#v from printing the password.
func (a Admin) GoString() string { return a.String() }

// SSH is the entry for the SSH server. Port is 0 when absent, else the number; Random is set for "random".
type SSH struct {
	Harden bool
	Port   int
	Random bool
}

// FirewallPort is one open port with its protocol and reason.
type FirewallPort struct {
	Port   int
	Proto  string
	Reason string
}

// Firewall is the entry for the firewall.
type Firewall struct{ Ports []FirewallPort }

// Updates is the entry for the automatic updates.
type Updates struct{ Automatic bool }

// Values are the typed values of the valid entries of a profile. An entry that is absent or does not fit is nil.
type Values struct {
	Admin    *Admin
	SSH      *SSH
	Firewall *Firewall
	Updates  *Updates
	Recipes  []string
	Areas    []string
}

// valueReader reads the typed values of one format version from the root; ok tells which entries are valid.
type valueReader func(root *yaml.Node, ok func(name string) bool) Values

var valueReaders = map[int]valueReader{1: valuesV1}

// Parse checks data like Check and also returns the values of the entries that fit. An entry that does not fit
// has no values, so a caller never acts on half of it.
func Parse(data []byte, o Options) (Report, Values, error) {
	rep, err := Check(data, o)
	if err != nil {
		return rep, Values{}, err
	}
	root, err := parseRoot(data)
	if err != nil {
		return rep, Values{}, err
	}
	bad := map[string]bool{}
	for _, e := range rep.Entries {
		bad[e.Name] = bad[e.Name] || e.Status == StatusInvalid
	}
	return rep, valueReaders[rep.Format](root, func(name string) bool { return !bad[name] }), nil
}

func valuesV1(root *yaml.Node, ok func(string) bool) Values {
	var v Values
	for i := 0; i+1 < len(root.Content); i += 2 {
		name, n := root.Content[i].Value, root.Content[i+1]
		if !ok(name) {
			continue
		}
		switch name {
		case "admin":
			v.Admin = decodeAdmin(n)
		case "ssh":
			v.SSH = decodeSSH(n)
		case "firewall":
			v.Firewall = decodeFirewall(n)
		case "updates":
			var u struct{ Automatic bool }
			if n.Decode(&u) == nil {
				v.Updates = &Updates{u.Automatic}
			}
		case "recipes":
			_ = n.Decode(&v.Recipes)
		case "areas":
			_ = n.Decode(&v.Areas)
		}
	}
	return v
}

func decodeAdmin(n *yaml.Node) *Admin {
	var a struct {
		User     string
		Keys     []string
		Password string
	}
	if n.Decode(&a) != nil {
		return nil
	}
	out := &Admin{User: a.User, Keys: a.Keys}
	if a.Password != "" {
		out.Password = []byte(a.Password)
	}
	return out
}

func decodeSSH(n *yaml.Node) *SSH {
	var s struct {
		Harden bool
		Port   any
	}
	if n.Decode(&s) != nil {
		return nil
	}
	out := &SSH{Harden: s.Harden}
	switch p := s.Port.(type) {
	case int:
		out.Port = p
	case string:
		out.Random = p == PortRandom
	}
	return out
}

func decodeFirewall(n *yaml.Node) *Firewall {
	var f struct{ Ports []FirewallPort }
	if n.Decode(&f) != nil {
		return nil
	}
	for i := range f.Ports {
		if f.Ports[i].Proto == "" {
			f.Ports[i].Proto = "tcp"
		}
	}
	return &Firewall{f.Ports}
}
