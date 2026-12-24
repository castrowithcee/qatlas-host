package routes

import (
	"fmt"
	"path/filepath"
	"strings"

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

// AwaitsRollout tells whether a container of a stack was started before the proxy read labels: it names no network, and has
// none but those of its own stack, one of them perhaps for a route of qhost. The proxy would reach it over none or pick
// the wrong one, and its router would take the domain from a route that works. The next rollout names the network. The
// stack of the proxy itself shares its network with it.
func AwaitsRollout(labels map[string]string, networks []string) bool {
	project := labels["com.docker.compose.project"]
	if project == "" || project == "traefik" || labels["traefik.docker.network"] != "" || len(networks) == 0 {
		return false
	}
	own := true
	for _, name := range networks {
		if name == NetworkName(project) {
			return true
		}
		own = own && strings.HasPrefix(name, project+"_")
	}
	return own
}

// TraefikBesideLabels is Traefik for a proxy that also reads labels: a router of a label with the same rule goes first.
// The priority is one below the one Traefik gives a rule by its length, and no lower, so that a short rule for any
// domain in the labels of some stack does not take the domain of a route over.
var TraefikBesideLabels = Format{".yml", func(r Route, gateway Gateway) ([]byte, error) {
	return renderTraefik(r, gateway, fmt.Sprintf("      priority: %d\n", len(hostRule(r.Domain))-1))
}}
