package profile

import (
	"fmt"
	"strings"
)

// Dir is the production folder of the assigned profiles. It lies in the configuration folder of the host service
// (root and the group qhost, mode 0750) and holds one file per layer, so that the host service and the
// administrators in the group qhost read them. Only the client running under sudo writes them.
const Dir = "/etc/qhost/profile"

// Layer says where a part of the wanted state of a host comes from. Layers are not part of the file format: a
// profile is a flat set of building blocks, and a layer exists only by assigning a profile to it.
type Layer string

const (
	// LayerBase is what every host needs, such as the admin, hardened SSH, the firewall and automatic updates.
	LayerBase Layer = "base"
	// LayerRole is the purpose of the host, such as a web host with Docker and a reverse proxy.
	LayerRole Layer = "role"
	// LayerDeviation is what only this host has differently or additionally.
	LayerDeviation Layer = "deviation"
)

// Layers lists the layers from the lowest to the highest: a higher layer replaces a building block of a lower one.
var Layers = []Layer{LayerBase, LayerRole, LayerDeviation}

// ParseLayer returns the layer with the given name.
func ParseLayer(name string) (Layer, error) {
	for _, l := range Layers {
		if string(l) == name {
			return l, nil
		}
	}
	names := make([]string, len(Layers))
	for i, l := range Layers {
		names[i] = string(l)
	}
	return "", fmt.Errorf("unknown layer; use one of %s", strings.Join(names, ", "))
}

// File is the name of the file that holds the profile assigned to the layer. One layer has at most one profile.
func (l Layer) File() string { return string(l) + ".yaml" }
