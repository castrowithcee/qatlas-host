package appnet

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/nofollow"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// labelsDir holds the files for the services whose Traefik labels are active, one per stack. They stand apart from the
// joins of the routes, which are a choice of the administrator: these follow from the compose files at every rollout,
// and nothing but their presence is ever read. The network carries the name of the stack alone, and so do they.
const labelsDir = "label-networks"

// NetworkLabel is the label by which Traefik picks the network of a container that is in several.
const NetworkLabel = "traefik.docker.network"

// LabelService is a service with active Traefik labels that reaches the proxy over the network of its stack.
type LabelService struct {
	Name string
	// Joined says the compose files or the join of a route put it into the network already.
	Joined bool
	// Default says it is in the default network of the stack, which it would lose by naming another one only.
	Default bool
}

func labelsText(stack string, services []LabelService) []byte {
	net := NetworkName(stack)
	var b strings.Builder
	fmt.Fprintf(&b, "# Kept by qhost, not part of the stack's repository. It joins the services with active Traefik labels to the\n"+
		"# network %s that the stack shares with the reverse proxy, and docker compose gets it at every\n"+
		"# rollout. qhost writes it anew each time.\nservices:\n", net)
	for _, s := range services {
		fmt.Fprintf(&b, "  %s:\n    labels:\n      %s: %s\n", yamlKey(s.Name), NetworkLabel, yamlKey(net))
		if s.Joined {
			continue
		}
		b.WriteString("    networks:\n")
		if s.Default {
			b.WriteString("      default: {}\n")
		}
		fmt.Fprintf(&b, "      %s: {}\n", yamlKey(net))
	}
	if slices.ContainsFunc(services, func(s LabelService) bool { return !s.Joined }) {
		fmt.Fprintf(&b, "networks:\n  %s:\n    external: true\n", yamlKey(net))
	}
	return []byte(b.String())
}

// WithLabels writes the file for the services and returns st with it added as a compose file.
func (s *Store) WithLabels(st stacks.Stack, services []LabelService) (stacks.Stack, error) {
	if err := usable(st); err != nil {
		return st, err
	}
	if err := s.writeFile([]string{labelsDir}, fileName(st), labelsText(st.Name, services)); err != nil {
		return st, err
	}
	st.ExtraComposeFiles = append(slices.Clone(st.ExtraComposeFiles), filepath.Join(s.stateDir, labelsDir, fileName(st)))
	return st, nil
}

// HasLabels tells whether the last rollout of st joined services for their labels.
func (s *Store) HasLabels(st stacks.Stack) bool {
	if s == nil {
		return false
	}
	d, err := nofollow.Open(s.stateDir, labelsDir)
	if err != nil {
		return false
	}
	defer d.Close()
	_, err = d.Lstat(fileName(st))
	return err == nil
}

// RemoveLabels deletes the file for the labels of st; a stack without one is no error.
func (s *Store) RemoveLabels(st stacks.Stack) error {
	d, err := nofollow.Open(s.stateDir, labelsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer d.Close()
	if err := d.Remove(fileName(st)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
