package hostfirewall

import (
	"encoding/json"
	"io/fs"
	"strings"
)

// The firewall backends of Docker. DockerOff is Docker told not to touch the firewall.
const (
	DockerIptables = "iptables"
	DockerNftables = "nftables"
	DockerOff      = "off"
)

// DockerBackend tells how the rootful Docker engine sets up the rules for the ports it publishes, from its daemon
// configuration; it is empty when Docker is not installed. Docker uses iptables unless firewall-backend names nftables.
func DockerBackend(fsys fs.FS) string {
	if !exists(fsys, "etc/docker") && !exists(fsys, "run/docker.sock") && !PackageInstalled(fsys, "docker-ce") && !PackageInstalled(fsys, "docker.io") {
		return ""
	}
	var cfg struct {
		Iptables *bool  `json:"iptables"`
		Backend  string `json:"firewall-backend"`
	}
	if data, err := fs.ReadFile(fsys, "etc/docker/daemon.json"); err == nil {
		_ = json.Unmarshal(data, &cfg)
	}
	switch {
	case cfg.Iptables != nil && !*cfg.Iptables:
		return DockerOff
	case cfg.Backend == DockerNftables:
		return DockerNftables
	}
	return DockerIptables
}

// PackageInstalled reads the package database of dpkg.
func PackageInstalled(fsys fs.FS, name string) bool {
	data, err := fs.ReadFile(fsys, "var/lib/dpkg/status")
	if err != nil {
		return false
	}
	for _, block := range strings.Split(string(data), "\n\n") {
		if strings.HasPrefix(block, "Package: "+name+"\n") && strings.Contains(block, "\nStatus: install ok installed") {
			return true
		}
	}
	return false
}
