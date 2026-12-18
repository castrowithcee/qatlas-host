package pkgmgr

import (
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
)

// Source is a package source that is switched on: the file that holds it, its ID where the package manager has one, and
// where it leads, reduced to scheme and host. The rest of an address, its user, path and query, can hold the access
// to a private source, and is never read further.
type Source struct {
	File  string   `json:"file"`
	ID    string   `json:"id,omitempty"`
	Hosts []string `json:"hosts"`
}

// distributionHosts and distributionFiles are the sources the distribution itself ships.
var (
	distributionHosts = []string{"debian.org", "ubuntu.com"}
	distributionFiles = []string{"rocky", "almalinux", "redhat", "centos", "fedora"}
)

// ForeignSources lists the package sources that are switched on and lead elsewhere than to the distribution. A mirror
// of the distribution at another host counts as foreign with apt, which does not tell them apart.
func ForeignSources(env Env) ([]Source, error) {
	be := Detect(env)
	if be == nil {
		return nil, ErrUnsupported
	}
	if be.Name() == "dnf" {
		return readSources(env.FS, []string{"etc/yum.repos.d/*.repo"}, func(file string, text string) []Source {
			if slices.ContainsFunc(distributionFiles, func(p string) bool { return strings.HasPrefix(strings.ToLower(path.Base(file)), p) }) {
				return nil
			}
			return repoSources(text)
		})
	}
	return readSources(env.FS, []string{"etc/apt/sources.list", "etc/apt/sources.list.d/*.list", "etc/apt/sources.list.d/*.sources"},
		func(file string, text string) []Source {
			hosts := aptListHosts(text)
			if strings.HasSuffix(file, ".sources") {
				hosts = deb822Hosts(text)
			}
			hosts = slices.DeleteFunc(hosts, fromDistribution)
			if len(hosts) == 0 {
				return nil
			}
			return []Source{{Hosts: hosts}}
		})
}

func readSources(fsys fs.FS, patterns []string, read func(file, text string) []Source) ([]Source, error) {
	out := []Source{}
	for _, pattern := range patterns {
		files, err := fs.Glob(fsys, pattern)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			data, err := fs.ReadFile(fsys, f)
			if err != nil {
				return nil, err
			}
			for _, s := range read(f, string(data)) {
				s.File = "/" + f
				slices.Sort(s.Hosts)
				s.Hosts = slices.Compact(s.Hosts)
				out = append(out, s)
			}
		}
	}
	return out, nil
}

func fromDistribution(host string) bool {
	_, name, _ := strings.Cut(host, "://")
	return slices.ContainsFunc(distributionHosts, func(d string) bool { return name == d || strings.HasSuffix(name, "."+d) })
}

var (
	sourceScheme = regexp.MustCompile(`^[a-z][a-z0-9+]{0,20}$`)
	sourceHost   = regexp.MustCompile(`^[A-Za-z0-9.:-]{0,253}$`)
	sourceID     = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,100}$`)
)

// sourceOrigin is the scheme and host of an address, "unknown" when it has another form.
func sourceOrigin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || !sourceScheme.MatchString(u.Scheme) || !sourceHost.MatchString(u.Hostname()) {
		return "unknown"
	}
	return u.Scheme + "://" + u.Hostname()
}

// aptListHosts reads the lines "deb [options] address suite components".
func aptListHosts(text string) []string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		kind, rest, _ := strings.Cut(strings.TrimSpace(strings.ReplaceAll(l, "\t", " ")), " ")
		if kind != "deb" && kind != "deb-src" {
			continue
		}
		if rest = strings.TrimSpace(rest); strings.HasPrefix(rest, "[") {
			_, rest, _ = strings.Cut(rest, "]")
		}
		if f := strings.Fields(rest); len(f) > 0 {
			out = append(out, sourceOrigin(f[0]))
		}
	}
	return out
}

// deb822Hosts reads the field URIs, with its continuation lines, of the paragraphs that are not switched off.
func deb822Hosts(text string) []string {
	var out, hosts []string
	on, inURIs := true, false
	end := func() {
		if on {
			out = append(out, hosts...)
		}
		hosts, on, inURIs = nil, true, false
	}
	for _, l := range strings.Split(text, "\n") {
		key, value, _ := strings.Cut(l, ":")
		switch {
		case strings.TrimSpace(l) == "":
			end()
			continue
		case strings.HasPrefix(l, "#"):
			continue
		case l[0] == ' ' || l[0] == '\t':
			value = l
		default:
			inURIs = strings.EqualFold(key, "URIs")
			if strings.EqualFold(key, "Enabled") {
				on = !slices.Contains([]string{"no", "false", "0", "off", "without", "disable"}, strings.ToLower(strings.TrimSpace(value)))
			}
		}
		if inURIs {
			for _, u := range strings.Fields(value) {
				hosts = append(hosts, sourceOrigin(u))
			}
		}
	}
	end()
	return out
}

// repoSources reads the sections of a repository file of dnf that are switched on.
func repoSources(text string) []Source {
	var out []Source
	cur, on := Source{}, false
	end := func() {
		if on && len(cur.Hosts) > 0 {
			out = append(out, cur)
		}
	}
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if id, ok := strings.CutPrefix(l, "["); ok {
			end()
			cur, on = Source{ID: strings.TrimSuffix(id, "]")}, true
			if !sourceID.MatchString(cur.ID) {
				cur.ID = ""
			}
			continue
		}
		key, value, _ := strings.Cut(l, "=")
		switch strings.TrimSpace(key) {
		case "baseurl", "metalink", "mirrorlist":
			for _, u := range strings.FieldsFunc(value, func(r rune) bool { return r == ' ' || r == ',' || r == '\t' }) {
				cur.Hosts = append(cur.Hosts, sourceOrigin(u))
			}
		case "enabled":
			on = !slices.Contains([]string{"0", "no", "false", "off"}, strings.ToLower(strings.TrimSpace(value)))
		}
	}
	end()
	return out
}
