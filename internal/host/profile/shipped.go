package profile

import (
	"bytes"
	"embed"
	"fmt"

	"go.yaml.in/yaml/v3"
)

//go:embed shipped/*.yaml
var shippedFiles embed.FS

// Shipped is a profile that qhost brings in the binary. It never holds an administrator, a key or a password.
type Shipped struct {
	Name  string
	Layer Layer
	// Description is a short text per language of Languages.
	Description map[string]string
}

var shipped = []Shipped{
	{"secure-base", LayerBase, map[string]string{
		"en": "Secure base host: hardened SSH, firewall with nothing more open, automatic updates, fail2ban",
		"de": "Sicherer Grundhost: gehärtetes SSH, Firewall ohne weitere offene Ports, automatische Updates, fail2ban"}},
	{"web-host-traefik", LayerRole, map[string]string{
		"en": "Web host with Docker and Traefik: ports 22, 80 and 443",
		"de": "Web-Host mit Docker und Traefik: Ports 22, 80 und 443"}},
	{"web-host-caddy", LayerRole, map[string]string{
		"en": "Web host with Docker and Caddy: ports 22, 80 and 443",
		"de": "Web-Host mit Docker und Caddy: Ports 22, 80 und 443"}},
	{"test-server", LayerRole, map[string]string{
		"en": "Test server: runs the tests of your projects with Qatlas Argus, Git and Make",
		"de": "Testserver: führt die Tests deiner Projekte mit Qatlas Argus, Git und Make aus"}},
}

// ShippedProfiles lists the profiles of the binary: the base first, then the roles.
func ShippedProfiles() []Shipped { return append([]Shipped(nil), shipped...) }

func findShipped(name string) (Shipped, bool) {
	for _, s := range shipped {
		if s.Name == name {
			return s, true
		}
	}
	return Shipped{}, false
}

// ShippedText returns the commented file of a shipped profile in the given language.
func ShippedText(name, lang string) ([]byte, error) {
	if _, ok := findShipped(name); !ok {
		return nil, fmt.Errorf("unknown profile %q: 'qhost profile list' names the shipped profiles", name)
	}
	if lang != "en" && lang != "de" {
		return nil, fmt.Errorf("unknown language %q: use en or de", lang)
	}
	return shippedFiles.ReadFile("shipped/" + name + "_" + lang + ".yaml")
}

// ShippedOffer is ShippedText for another host: without the comment at its top, which names the profile and where it is
// from.
func ShippedOffer(name, lang string) ([]byte, error) {
	data, err := ShippedText(name, lang)
	if err != nil {
		return nil, err
	}
	i := bytes.Index(data, []byte("\n"+FormatField+":"))
	if i < 0 {
		return nil, fmt.Errorf("the shipped profile %q has no format version after its comment", name)
	}
	return data[i+1:], nil
}

// ShippedSetup merges the shipped base with an optional shipped role, as Merge does (the role replaces a block as a
// whole), and returns the result as one profile file without comments. An empty role means the base alone.
func ShippedSetup(base, role string) ([]byte, error) {
	layers := map[Layer][]byte{}
	for l, name := range map[Layer]string{LayerBase: base, LayerRole: role} {
		if name == "" {
			continue
		}
		if s, ok := findShipped(name); !ok || s.Layer != l {
			return nil, fmt.Errorf("%q is no shipped profile for the layer %s", name, l)
		}
		data, err := ShippedText(name, "en")
		if err != nil {
			return nil, err
		}
		layers[l] = data
	}
	eff, err := Merge(layers)
	if err != nil {
		return nil, err
	}
	doc := &yaml.Node{Kind: yaml.MappingNode}
	add := func(key string, v any) error {
		var k, n yaml.Node
		if err := k.Encode(key); err != nil {
			return err
		}
		if err := n.Encode(v); err != nil {
			return err
		}
		doc.Content = append(doc.Content, &k, &n)
		return nil
	}
	if err := add(FormatField, FormatVersion); err != nil {
		return nil, err
	}
	for _, b := range eff.Blocks {
		if err := add(b.Block, b.Value); err != nil {
			return nil, err
		}
	}
	return yaml.Marshal(doc)
}
