package recipe

import (
	"errors"
	"regexp"
	"strings"
)

// The facts of the host that a Source may use: {distro} and {codename} in its URIs and suites become the values
// of these keys, which the host change sets from /etc/os-release. No setting can have them, so they never come
// from the admin.
const (
	HostDistro   = "host.distro"
	HostCodename = "host.codename"
)

// standInHost stands in for the host where a definition is checked.
var standInHost = map[string]string{HostDistro: "debian", HostCodename: "bookworm"}

// ErrUnknownRelease says a Source needs the distribution and release of the host, and the host does not tell.
var ErrUnknownRelease = errors.New("the recipe needs the distribution and release of the host, which this host does not tell")

var hostWord = regexp.MustCompile(`^[a-z][a-z0-9]*$`)

// aptForm returns the URIs and suites with the host facts filled in.
func (s Source) aptForm(values map[string]string) (uris, suites []string, err error) {
	d, c := values[HostDistro], values[HostCodename]
	fill := strings.NewReplacer("{distro}", d, "{codename}", c)
	if (strings.Contains(strings.Join(s.URIs, ""), "{distro}") && !hostWord.MatchString(d)) ||
		(strings.Contains(strings.Join(s.Suites, ""), "{codename}") && !hostWord.MatchString(c)) {
		return nil, nil, ErrUnknownRelease
	}
	for _, u := range s.URIs {
		uris = append(uris, fill.Replace(u))
	}
	for _, u := range s.Suites {
		suites = append(suites, fill.Replace(u))
	}
	return uris, suites, nil
}
