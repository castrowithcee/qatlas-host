package profilehost

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// ExportSource is what an export reads the host through, as the comparison does. Recipes reads the state of the recipes;
// nil reads that of the host.
type ExportSource struct {
	Pkg      func() pkgmgr.Env
	Recipes  func() (recipe.State, error)
	Areas    Areas
	Accounts func() *hostadmin.Host
	SSH      SSH
	Firewall Firewall
}

// ExportOptions choose the administrator: Admin by name, else the user with the UID Actor if that is an administrator,
// else the only one there is.
type ExportOptions struct {
	Admin string
	Actor int
}

// Exported is the host as a profile. Comments say what it does not carry; Text starts with them.
type Exported struct {
	Text     []byte
	Comments []string
}

// ChooseAdminError means the host has several administrators and nothing says which one the profile names.
type ChooseAdminError struct{ Admins []string }

func (e ChooseAdminError) Error() string {
	return "this host has several administrators, choose one of them: " + strings.Join(e.Admins, ", ")
}

// ErrNotAdmin means the chosen user is no administrator of this host.
var ErrNotAdmin = errors.New("the chosen user is not an administrator of this host")

type exportDoc struct {
	Format   int             `yaml:"format"`
	Admin    *exportAdmin    `yaml:"admin,omitempty"`
	SSH      *exportSSH      `yaml:"ssh,omitempty"`
	Firewall *exportFirewall `yaml:"firewall,omitempty"`
	Updates  *exportUpdates  `yaml:"updates,omitempty"`
	Recipes  []string        `yaml:"recipes,omitempty"`
	Areas    []string        `yaml:"areas,omitempty"`
}

type exportAdmin struct {
	User string   `yaml:"user"`
	Keys []string `yaml:"keys"`
}

type exportSSH struct {
	Harden bool `yaml:"harden"`
	Port   int  `yaml:"port,omitempty"`
}

type exportFirewall struct {
	Ports []exportPort `yaml:"ports"`
}

type exportPort struct {
	Port   int    `yaml:"port"`
	Proto  string `yaml:"proto"`
	Reason string `yaml:"reason"`
}

type exportUpdates struct {
	Automatic bool `yaml:"automatic"`
}

type exporter struct {
	s        ExportSource
	doc      exportDoc
	comments []string
}

func (x *exporter) comment(format string, a ...any) {
	x.comments = append(x.comments, visible(fmt.Sprintf(format, a...)))
}

// visible keeps text of the host in one line without control characters.
func visible(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsGraphic(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, "?"))
}

// Export reads the host, which needs root, and returns it as a profile. What cannot be read for sure is left out of the
// profile and named in a comment, so the profile holds no guessed value. It changes nothing.
func Export(ctx context.Context, s ExportSource, o ExportOptions) (Exported, error) {
	x := &exporter{s: s, doc: exportDoc{Format: profile.FormatVersion}}
	if err := x.admin(o); err != nil {
		return Exported{}, err
	}
	x.firewall(ctx, x.ssh(ctx))
	x.updates(ctx)
	x.recipes(ctx)
	x.areas()
	return x.render()
}

// render writes the file and checks it as qhost profile check does for every layer, which also refuses a password.
func (x *exporter) render() (Exported, error) {
	var b bytes.Buffer
	b.WriteString("# A host as a profile, written by qhost profile export.\n" +
		"# Data, passwords, tokens and private keys are not part of a profile. They are a matter of the backup.\n")
	for _, c := range x.comments {
		b.WriteString("# " + c + "\n")
	}
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(x.doc); err != nil {
		return Exported{}, errors.New("the profile cannot be written")
	}
	for _, l := range profile.Layers {
		if _, err := profile.CheckOutgoing(string(l), b.String()); err != nil {
			return Exported{}, fmt.Errorf("the profile of this host does not pass the check: %w", err)
		}
	}
	return Exported{Text: b.Bytes(), Comments: x.comments}, nil
}
