package stacks

import "slices"

// Where the port of a suggestion comes from.
const (
	PortFromExpose    = "compose-expose"
	PortFromPorts     = "compose-ports"
	PortFromContainer = "container"
)

// MaxHTTPSuggestions bounds the suggestions for one stack.
const MaxHTTPSuggestions = 8

// HTTPSuggestion is a proposed HTTP check at one service and port. Weak says no checked entry exists for the
// image, so only the path / and the status 200 are proposed, which shows that something answers, not that the
// application is ready.
type HTTPSuggestion struct {
	Service, Image, PortSource string
	Port                       int
	Path                       string
	Status                     int
	Contains, Excludes         string
	Weak                       bool
}

// RuntimePort is a port a running container reports: the ports of its image and of the compose file, and
// whether it is published on the host.
type RuntimePort struct {
	Port      int
	Published bool
}

type candidate struct {
	port   int
	source string
}

// composeCandidates are the ports of a service the compose files name. A rootless engine reaches a container
// only through a published port, so only those count there.
func composeCandidates(p ServicePorts, rootless bool) []candidate {
	var out []candidate
	if !rootless {
		for _, n := range p.Expose {
			out = append(out, candidate{n, PortFromExpose})
		}
	}
	for _, n := range p.Published {
		if !slices.ContainsFunc(out, func(c candidate) bool { return c.port == n }) {
			out = append(out, candidate{n, PortFromPorts})
		}
	}
	slices.SortFunc(out, func(a, b candidate) int { return a.port - b.port })
	return out
}

// RuntimeServices lists the services that need the ports of a running container: those whose compose files
// name no usable port.
func RuntimeServices(st Stack, rootless bool) []string {
	var out []string
	for _, p := range st.Ports {
		if len(composeCandidates(p, rootless)) == 0 && serviceName.MatchString(p.Service) {
			out = append(out, p.Service)
		}
	}
	return out
}

// SuggestHTTPChecks proposes HTTP checks for a stack that has none: the service of the image with a version
// variable or, without a single such service, every service with a port, so that a person chooses. The port
// comes from expose or ports of the compose files, else from runtime (see RuntimeServices). A service with
// several ports gets the default port of its image if it has one among them, else each port. The result is
// empty for a stack with an HTTP check or without a usable port.
func SuggestHTTPChecks(st Stack, rootless bool, runtime map[string][]RuntimePort) []HTTPSuggestion {
	if st.Err != nil || st.Rules != nil && st.Rules.Check.HTTP != nil {
		return nil
	}
	byService := map[string][]candidate{}
	var names []string
	images := map[string]string{}
	for _, p := range st.Ports {
		if !serviceName.MatchString(p.Service) {
			continue
		}
		cands := composeCandidates(p, rootless)
		if len(cands) == 0 {
			cands = runtimeCandidates(runtime[p.Service], rootless)
		}
		if len(cands) > 0 {
			byService[p.Service] = cands
			names = append(names, p.Service)
			images[p.Service] = p.Image
		}
	}
	names = onlyVersioned(st, names)
	var out []HTTPSuggestion
	for _, name := range names {
		img := images[name]
		entry, known := lookupImageCheck(img)
		cands := byService[name]
		if i := slices.IndexFunc(cands, func(c candidate) bool { return known && c.port == entry.port }); i >= 0 {
			cands = cands[i : i+1]
		}
		for _, c := range cands {
			s := HTTPSuggestion{Service: name, Image: img, Port: c.port, PortSource: c.source, Path: "/", Status: 200, Weak: !known}
			if known {
				s.Path, s.Contains, s.Excludes = entry.path, entry.contains, entry.excludes
			}
			out = append(out, s)
		}
	}
	if len(out) > MaxHTTPSuggestions {
		out = out[:MaxHTTPSuggestions]
	}
	return out
}

func runtimeCandidates(ports []RuntimePort, rootless bool) []candidate {
	var out []candidate
	for _, p := range ports {
		if (!rootless || p.Published) && !slices.ContainsFunc(out, func(c candidate) bool { return c.port == p.Port }) {
			out = append(out, candidate{p.Port, PortFromContainer})
		}
	}
	slices.SortFunc(out, func(a, b candidate) int { return a.port - b.port })
	return out
}

// onlyVersioned narrows names to the one service whose image has a version variable, if exactly one does.
func onlyVersioned(st Stack, names []string) []string {
	var versioned []string
	for _, n := range names {
		if slices.ContainsFunc(st.Images, func(i ImageVar) bool { return i.Service == n }) {
			versioned = append(versioned, n)
		}
	}
	if len(versioned) == 1 {
		return versioned
	}
	return names
}
