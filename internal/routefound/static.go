package routefound

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// static is what qhost reads of the configuration Traefik starts with.
type static struct {
	entryPoints map[string]*entryPoint
	resolvers   []string
	// docker says it reads the labels of containers.
	docker             bool
	endpoint           string
	exposedByDefault   bool
	allowEmptyServices bool
	network            string
	// constraints, defaultRule and otherOption say that a setting is there which qhost does not follow.
	constraints, defaultRule, otherOption bool
	// fileDir and fileName are where its files of routes are; others says it gets routes from somewhere else, too.
	fileDir, fileName string
	others            bool
	oldRules          bool
}

type entryPoint struct {
	port        int
	udp         bool
	asDefault   bool
	redirects   bool
	tls         *routerTLS
	middlewares []string
	// unclear says that a setting is there which qhost does not follow.
	unclear bool
}

// plainProviders are the settings below providers that bring no routes.
var plainProviders = []string{"precedence", "providersthrottleduration", "docker", "file"}

func readStatic(entries []entry) static {
	s := static{entryPoints: map[string]*entryPoint{}, exposedByDefault: true}
	for _, e := range entries {
		switch strings.ToLower(e.path[0]) {
		case "entrypoints":
			if len(e.path) > 1 {
				s.entryPoint(e)
			}
		case "certificatesresolvers":
			if len(e.path) > 2 && !slices.Contains(s.resolvers, e.path[1]) {
				s.resolvers = append(s.resolvers, e.path[1])
			}
		case "providers":
			s.provider(e)
		case "core":
			s.oldRules = s.oldRules || e.key(0) == "core.defaultrulesyntax" && !strings.EqualFold(e.value, "v3")
		}
	}
	if len(s.entryPoints) == 0 {
		s.entryPoints["http"] = &entryPoint{port: 80}
	}
	return s
}

func (s *static) entryPoint(e entry) {
	p := s.entryPoints[e.path[1]]
	if p == nil {
		p = &entryPoint{}
		s.entryPoints[e.path[1]] = p
	}
	key := e.key(2)
	switch {
	case key == "address":
		address, protocol, _ := strings.Cut(e.value, "/")
		p.udp = strings.EqualFold(protocol, "udp")
		p.port, _ = strconv.Atoi(address[strings.LastIndex(address, ":")+1:])
	case key == "asdefault":
		p.asDefault, _ = strconv.ParseBool(e.value)
	case strings.HasPrefix(key, "http.redirections.entrypoint.to"):
		p.redirects = true
	case key == "http.redirections.entrypoint.priority":
		p.unclear = true
	case key == "http.middlewares":
		p.middlewares = list(e.value)
	case key == "http.tls" && e.value != "" && !strings.EqualFold(e.value, "true"):
		p.unclear = true
	case key == "http.tls" || strings.HasPrefix(key, "http.tls."):
		if p.tls == nil {
			p.tls = &routerTLS{}
		}
		if key == "http.tls.certresolver" {
			p.tls.resolver = e.value
		}
		if key == "http.tls.options" {
			p.tls.options = e.value
		}
	}
}

// socketProxy is a proxy for the Docker socket, reached by a plain name that only a network of Docker or the host knows.
var socketProxy = regexp.MustCompile(`^(tcp|http)://[A-Za-z0-9_-]+(:\d+)?/?$`)

func (s *static) provider(e entry) {
	if len(e.path) < 2 {
		return
	}
	name := strings.ToLower(e.path[1])
	switch {
	case !slices.Contains(plainProviders, name):
		s.others = true
	case name == "file":
		switch e.key(2) {
		case "directory":
			s.fileDir = e.value
		case "filename":
			s.fileName = e.value
		}
	case name == "precedence":
		s.otherOption = true
	case name == "docker":
		s.dockerProvider(e)
	}
}

func (s *static) dockerProvider(e entry) {
	key := e.key(2)
	if key == "" && e.value != "" && !strings.EqualFold(e.value, "true") {
		return
	}
	s.docker = true
	switch key {
	case "endpoint":
		// The service keeps one with a password to itself.
		s.endpoint = cmp.Or(e.value, "hidden")
	case "network":
		s.network = e.value
	case "constraints":
		s.constraints = true
	case "defaultrule":
		s.defaultRule = true
	case "exposedbydefault", "allowemptyservices", "usebindportip", "watch":
		on, err := strconv.ParseBool(e.value)
		s.dockerSwitch(key, on, err != nil)
	}
}

func (s *static) dockerSwitch(key string, on, unclear bool) {
	switch key {
	case "exposedbydefault":
		s.exposedByDefault = on
	case "allowemptyservices":
		s.allowEmptyServices = on
	case "usebindportip":
		unclear = unclear || on
	case "watch":
		unclear = unclear || !on
	}
	s.otherOption = s.otherOption || unclear
}

// defaults are the entry points of a router that names none.
func (s static) defaults() []string {
	var all, flagged []string
	for _, name := range sortedKeys(s.entryPoints) {
		p := s.entryPoints[name]
		if p.udp || name == "traefik" {
			continue
		}
		all = append(all, name)
		if p.asDefault {
			flagged = append(flagged, name)
		}
	}
	if len(flagged) > 0 {
		return flagged
	}
	return all
}

// hostSocket is where the socket of the engine is inside the container, empty where another way to it is used.
func (s static) hostSocket() string {
	switch {
	case s.endpoint == "":
		return "/var/run/docker.sock"
	case strings.HasPrefix(s.endpoint, "unix://"):
		return strings.TrimPrefix(s.endpoint, "unix://")
	}
	return ""
}

func (s static) readsQhostSocket() bool { return s.endpoint == routes.LabelsEndpoint }

// argEntries reads the arguments of Traefik as the service hands them over: name=value, or a name whose value it keeps.
func argEntries(args []string) []entry {
	var out []entry
	for _, a := range args {
		name, value, _ := strings.Cut(a, "=")
		if name != "" {
			out = append(out, entry{splitKey(name), value})
		}
	}
	return out
}

var envEntryPoint = regexp.MustCompile(`^TRAEFIK_ENTRYPOINTS_([A-Za-z0-9]+)_`)

// envEntryPoints are the names of the entry points that the names of environment variables show.
func envEntryPoints(names []string) []string {
	var out []string
	for _, n := range names {
		if m := envEntryPoint.FindStringSubmatch(n); m != nil {
			out = append(out, strings.ToLower(m[1]))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
