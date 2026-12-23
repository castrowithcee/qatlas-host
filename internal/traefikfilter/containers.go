package traefikfilter

import (
	"net/http"
	"net/url"
	"strings"
)

// The types below are the whole list of fields that leave the filter. A field added to an answer of the engine
// stays behind until it is named here.

type versionAnswer struct {
	Version       string `json:"Version"`
	APIVersion    string `json:"ApiVersion"`
	MinAPIVersion string `json:"MinAPIVersion"`
}

type listedContainer struct {
	ID     string            `json:"Id"`
	Names  []string          `json:"Names"`
	State  string            `json:"State"`
	Labels map[string]string `json:"Labels"`
}

type inspectedContainer struct {
	ID              string           `json:"Id"`
	Name            string           `json:"Name"`
	State           *containerState  `json:"State,omitempty"`
	HostConfig      *hostConfig      `json:"HostConfig,omitempty"`
	Config          *containerConfig `json:"Config,omitempty"`
	NetworkSettings *networkSettings `json:"NetworkSettings,omitempty"`
}

type containerState struct {
	Status string  `json:"Status"`
	Health *health `json:"Health,omitempty"`
}

type health struct {
	Status string `json:"Status"`
}

type hostConfig struct {
	NetworkMode string `json:"NetworkMode"`
}

type containerConfig struct {
	Labels map[string]string `json:"Labels"`
}

type networkSettings struct {
	Ports    map[string][]portBinding `json:"Ports"`
	Networks map[string]*network      `json:"Networks"`
}

type portBinding struct {
	HostIP   string `json:"HostIp"`
	HostPort string `json:"HostPort"`
}

type network struct {
	NetworkID         string `json:"NetworkID"`
	IPAddress         string `json:"IPAddress"`
	GlobalIPv6Address string `json:"GlobalIPv6Address"`
}

func enabled(labels map[string]string) bool { return labels[enableLabel] == "true" }

// waiting tells whether a container of a stack was started before the proxy read labels: it names no network, and has
// none but those of its own stack, one of them perhaps for a route of qhost. The proxy would reach it over none or pick
// the wrong one, and its router would take the domain from a route that works. The next rollout names the network. The
// stack of the proxy itself shares its network with it.
func waiting(labels map[string]string, networks map[string]*network) bool {
	project := labels[projectLabel]
	if project == "" || project == proxyProject || labels[networkLabel] != "" || len(networks) == 0 {
		return false
	}
	own := true
	for name := range networks {
		if name == "qhost-proxy-"+project {
			return true
		}
		own = own && strings.HasPrefix(name, project+"_")
	}
	return own
}

// proxyLabels keeps the labels Traefik reads: its own and the two it names a service after. Other labels can
// carry secrets.
func proxyLabels(labels map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range labels {
		if strings.HasPrefix(k, "traefik.") || k == projectLabel || k == "com.docker.compose.service" {
			out[k] = v
		}
	}
	return out
}

func (f *filter) version(w http.ResponseWriter, r *http.Request, version string) {
	var v versionAnswer
	if f.read(w, r, version+"/version", nil, maxInspectBytes, &v) {
		writeJSON(w, http.StatusOK, v)
	}
}

func (f *filter) list(w http.ResponseWriter, r *http.Request, version string) {
	query := url.Values{"all": {"1"}, "filters": {`{"label":{"` + enableLabel + `=true":true}}`}}
	var all []struct {
		listedContainer
		// Read to decide and never sent.
		NetworkSettings networkSettings
	}
	if !f.read(w, r, version+"/containers/json", query, maxListBytes, &all) {
		return
	}
	out := []listedContainer{}
	for _, c := range all {
		if enabled(c.Labels) && !waiting(c.Labels, c.NetworkSettings.Networks) {
			c.Labels = proxyLabels(c.Labels)
			out = append(out, c.listedContainer)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (f *filter) inspect(w http.ResponseWriter, r *http.Request, version, ref string) {
	var c inspectedContainer
	if !f.read(w, r, version+"/containers/"+ref+"/json", nil, maxInspectBytes, &c) {
		return
	}
	if c.Config == nil || !enabled(c.Config.Labels) || c.NetworkSettings != nil && waiting(c.Config.Labels, c.NetworkSettings.Networks) {
		notFound(w)
		return
	}
	c.Config.Labels = proxyLabels(c.Config.Labels)
	writeJSON(w, http.StatusOK, c)
}
