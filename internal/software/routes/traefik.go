package routes

import (
	"bytes"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	// fileMarker starts every file the writer makes; only a file with it is ever changed or removed.
	fileMarker = "# Written by qhost. Change the route with qhost, not this file."
	filePrefix = "qhost-"
)

// Format is how one proxy reads a route: the suffix of the file and what is in it. Both formats start the file with
// the marker, a comment in each.
type Format struct {
	Suffix string
	Render func(Route, Gateway) ([]byte, error)
}

// Traefik and Caddy are the formats of the two proxies; the same list of routes gives the same routes in either.
var (
	Traefik = Format{".yml", Render}
	Caddy   = Format{".caddy", RenderCaddy}
)

// FileName is the name of the file of the route of domain in the folder of the routes of the proxy.
func (f Format) FileName(domain string) string { return filePrefix + domain + f.Suffix }

// ErrNoGateway is the answer of a Gateway until the address of the gateway of the proxy network is known.
var ErrNoGateway = errors.New("the address of the gateway of the proxy network is not known")

// Gateway returns the address, as the proxy reaches it, of a service that runs on the host: the gateway of the
// network between the proxy and the apps. It is asked only when a route leads to the host.
type Gateway func() (string, error)

// NoGateway is the Gateway that knows no address.
func NoGateway() (string, error) { return "", ErrNoGateway }

// FileName is the name of the Traefik file of the route of domain. It is the domain itself, which is validated and
// so plain.
func FileName(domain string) string { return Traefik.FileName(domain) }

// upstream is the address the proxy sends the requests to. A stack service is named by its alias in the network of
// its stack, which no other stack shares.
func upstream(t Target, gateway Gateway) (string, error) {
	port := strconv.Itoa(t.Port)
	if t.Kind == KindStack {
		return "http://" + Alias(t.Stack, t.Service) + ":" + port, nil
	}
	addr, err := gateway()
	if err != nil {
		return "", err
	}
	ip, err := netip.ParseAddr(addr)
	if err != nil || !ip.Is4() {
		return "", fmt.Errorf("the gateway address %q is not an IPv4 address", addr)
	}
	return "http://" + ip.String() + ":" + port, nil
}

// Render returns the file of Traefik for one route. The route must be valid; Render checks it again, because its
// values are written into YAML.
func Render(r Route, gateway Gateway) ([]byte, error) { return renderTraefik(r, gateway, "") }

func renderTraefik(r Route, gateway Gateway, priority string) ([]byte, error) {
	r, err := r.Check()
	if err != nil {
		return nil, err
	}
	url, err := upstream(r.Target, gateway)
	if err != nil {
		return nil, err
	}
	name := filePrefix + r.Domain
	tls := "{}"
	if r.Cert == CertACME {
		tls = "\n        certResolver: letsencrypt"
	}
	return []byte(fmt.Sprintf("%s\nhttp:\n  routers:\n    %q:\n      rule: \"%s\"\n      entryPoints:\n        - websecure\n%s"+
		"      service: %q\n      tls: %s\n  services:\n    %q:\n      loadBalancer:\n        servers:\n          - url: %q\n",
		fileMarker, name, hostRule(r.Domain), priority, name, tls, name, url)), nil
}

func hostRule(domain string) string { return "Host(`" + domain + "`)" }

// Sync makes the folder hold exactly the files of the list: it writes the file of each route, and removes the
// files this writer made for a route that is gone. A file without the marker is never touched, nor a link, nor
// a folder. It returns the names of the files it wrote or removed. The folder is created when it is missing.
func Sync(dir string, l List, gateway Gateway) ([]string, error) {
	return Traefik.Sync(dir, l, gateway)
}

// Sync is the package function Sync for the files of this format.
func (f Format) Sync(dir string, l List, gateway Gateway) ([]string, error) {
	l, err := l.Check()
	if err != nil {
		return nil, err
	}
	want := map[string][]byte{}
	for _, r := range l.Routes {
		content, err := f.Render(r, gateway)
		if err != nil {
			return nil, fmt.Errorf("route %s: %w", r.Domain, err)
		}
		want[f.FileName(r.Domain)] = content
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	changed, err := removeStale(dir, entries, want, f.Suffix)
	if err != nil {
		return nil, err
	}
	for n, content := range want {
		if !sameFile(filepath.Join(dir, n), content) {
			if err := writeAtomic(filepath.Join(dir, n), content); err != nil {
				return nil, err
			}
			changed = append(changed, n)
		}
	}
	sort.Strings(changed)
	return changed, nil
}

// removeStale removes the files qhost wrote for a route that is gone and refuses a file of a wanted name that qhost
// did not write. It returns the names it removed.
func removeStale(dir string, entries []os.DirEntry, want map[string][]byte, suffix string) ([]string, error) {
	var removed []string
	for _, e := range entries {
		n := e.Name()
		if !strings.HasPrefix(n, filePrefix) || !strings.HasSuffix(n, suffix) {
			continue
		}
		path := filepath.Join(dir, n)
		_, wanted := want[n]
		own := e.Type().IsRegular() && hasMarker(path)
		switch {
		case wanted && !own:
			return nil, fmt.Errorf("%s was not written by qhost; move it away", path)
		case !wanted && own:
			if err := os.Remove(path); err != nil {
				return nil, err
			}
			removed = append(removed, n)
		}
	}
	return removed, nil
}

func hasMarker(path string) bool {
	cur, err := os.ReadFile(path)
	return err == nil && bytes.HasPrefix(cur, []byte(fileMarker))
}

func sameFile(path string, content []byte) bool {
	cur, err := os.ReadFile(path)
	return err == nil && bytes.Equal(cur, content)
}

// writeAtomic puts the content under path in one rename, so that the proxy never reads half a file.
func writeAtomic(path string, content []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".qhost-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(content)
	if err == nil {
		err = tmp.Chmod(0o644)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
