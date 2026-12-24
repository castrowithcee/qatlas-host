package routes

import (
	"fmt"
	"path/filepath"

	"go.yaml.in/yaml/v3"
)

const (
	// LabelsSocketDir is the folder of the socket over which the Traefik of qhost reads the containers with labels.
	LabelsSocketDir = "/run/qhost-traefik"
	// LabelsSocketName is the name of the socket in it.
	LabelsSocketName = "docker.sock"
	// LabelsEndpoint is that socket as the configuration of Traefik names it.
	LabelsEndpoint = "unix://" + LabelsSocketDir + "/" + LabelsSocketName
)

// LabelsOn tells whether the Traefik stack in dir reads the labels of the stacks, from the configuration Traefik gets.
// A stack that is not there does not.
func LabelsOn(dir string) (bool, error) {
	if data, err := ReadFile(filepath.Join(dir, "compose.yaml")); err != nil || data == nil {
		return false, err
	}
	path := filepath.Join(dir, "traefik.yml")
	data, err := ReadFile(path)
	if err != nil {
		return false, err
	}
	var conf struct {
		Providers struct {
			Docker struct {
				Endpoint string `yaml:"endpoint"`
			} `yaml:"docker"`
		} `yaml:"providers"`
	}
	if err := yaml.Unmarshal(data, &conf); err != nil {
		return false, fmt.Errorf("%s holds no readable YAML", path)
	}
	return conf.Providers.Docker.Endpoint == LabelsEndpoint, nil
}

// TraefikBesideLabels is Traefik for a proxy that also reads labels: a router of a label with the same rule goes first.
// The priority is one below the one Traefik gives a rule by its length, and no lower, so that a short rule for any
// domain in the labels of some stack does not take the domain of a route over.
var TraefikBesideLabels = Format{".yml", func(r Route, gateway Gateway) ([]byte, error) {
	return renderTraefik(r, gateway, fmt.Sprintf("      priority: %d\n", len(hostRule(r.Domain))-1))
}}
