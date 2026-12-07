package stacks

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"sort"

	"go.yaml.in/yaml/v3"
)

// ServiceNets is what the compose files of a stack say about the networking of one service.
type ServiceNets struct {
	// Mode is network_mode as the last file that sets it has it; empty when none does.
	Mode string
	// Networks are the sorted names (keys) of the networks of the service, over all files.
	Networks []string
}

// NetworkView is the networking of the compose files of a stack as Compose merges them.
type NetworkView struct {
	// Services holds every service by name.
	Services map[string]ServiceNets
	// External maps the key of every top-level network declared external to the name Docker knows it by.
	External map[string]string
}

// ServiceNames returns the sorted names of the services.
func (v NetworkView) ServiceNames() []string {
	names := make([]string, 0, len(v.Services))
	for n := range v.Services {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// netDoc is the part of a compose file ReadNetworks reads.
type netDoc struct {
	Services map[string]struct {
		Mode     string    `yaml:"network_mode"`
		Networks yaml.Node `yaml:"networks"`
	} `yaml:"services"`
	Networks map[string]struct {
		External yaml.Node `yaml:"external"`
		Name     string    `yaml:"name"`
	} `yaml:"networks"`
}

// ReadNetworks reads the networking of the compose files, relative to dir. A file that cannot be read or
// parsed is an error: a join judged from part of the files would be wrong.
func ReadNetworks(dir string, files []string) (NetworkView, error) {
	view := NetworkView{Services: map[string]ServiceNets{}, External: map[string]string{}}
	nets := map[string]map[string]bool{}
	for _, f := range files {
		data, err := readBounded(dir, f)
		if err != nil {
			return NetworkView{}, err
		}
		var doc netDoc
		if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
			return NetworkView{}, fmt.Errorf("%s: %w", f, err)
		}
		for name, svc := range doc.Services {
			s := view.Services[name]
			if svc.Mode != "" {
				s.Mode = svc.Mode
			}
			view.Services[name] = s
			if nets[name] == nil {
				nets[name] = map[string]bool{}
			}
			for _, k := range networkKeys(svc.Networks) {
				nets[name][k] = true
			}
		}
		for key, n := range doc.Networks {
			if name, ok := externalName(key, n.External, n.Name); ok {
				view.External[key] = name
			} else {
				delete(view.External, key)
			}
		}
	}
	for name, set := range nets {
		s := view.Services[name]
		for k := range set {
			s.Networks = append(s.Networks, k)
		}
		sort.Strings(s.Networks)
		view.Services[name] = s
	}
	return view, nil
}

// externalName returns the name Docker knows a top-level network by when it is declared external, either as
// external: true or in the old form external: {name: ...}.
func externalName(key string, external yaml.Node, name string) (string, bool) {
	switch {
	case external.Kind == yaml.ScalarNode && external.Value == "true":
	case external.Kind == yaml.MappingNode:
		var old struct {
			Name string `yaml:"name"`
		}
		_ = external.Decode(&old)
		if name == "" {
			name = old.Name
		}
	default:
		return "", false
	}
	if name == "" {
		name = key
	}
	return name, true
}

// networkKeys returns the network names of a service's networks: the items of a list or the keys of a map.
func networkKeys(n yaml.Node) []string {
	var keys []string
	switch n.Kind {
	case yaml.SequenceNode:
		for _, item := range n.Content {
			if item.Kind == yaml.ScalarNode {
				keys = append(keys, item.Value)
			}
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			keys = append(keys, n.Content[i].Value)
		}
	}
	return keys
}
