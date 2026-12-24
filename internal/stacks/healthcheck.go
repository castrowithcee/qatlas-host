package stacks

import (
	"bytes"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Healthcheck is the healthcheck a service of the compose files defines itself. A healthcheck that only the
// image defines, or that is disabled, is not listed.
type Healthcheck struct {
	Service string
	// ReachabilityOnly says the command only tests that something answers (a status check of curl or wget, nc
	// -z, a connection to /dev/tcp), not what it answers. A command that is not recognized is false.
	ReachabilityOnly bool
}

// hcState is the merged healthcheck of one service; a later compose file overrides key by key as Compose does.
type hcState struct {
	test    any
	disable bool
}

// readComposeFacts reads what the compose files say about mounts, references, volumes and healthchecks.
func (s *Stack) readComposeFacts(root, folder string, files []string, env map[string]string) {
	dir := filepath.Join(root, folder)
	s.BindMounts = readBindMounts(dir, files, env)
	s.Refs, s.basis.mounts = readRefs(root, folder, files, env)
	s.Volumes, _ = readVolumes(dir, files)
	s.Healthchecks = readHealthchecks(dir, files)
	s.Ports = readServicePorts(dir, files)
}

// readHealthchecks returns the active healthchecks of the services, sorted by service. A file that cannot be
// read or parsed adds nothing. Values of a wrong type are never an error: the healthcheck then counts as one
// that is not recognized.
func readHealthchecks(dir string, files []string) []Healthcheck {
	byService := map[string]*hcState{}
	for _, f := range files {
		data, err := readBounded(dir, f)
		if err != nil {
			continue
		}
		var doc struct {
			Services map[string]struct {
				Healthcheck any `yaml:"healthcheck"`
			} `yaml:"services"`
		}
		if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil {
			continue
		}
		for name, svc := range doc.Services {
			if hc, ok := svc.Healthcheck.(map[string]any); ok {
				mergeHealthcheck(byService, name, hc)
			}
		}
	}
	names := make([]string, 0, len(byService))
	for n := range byService {
		names = append(names, n)
	}
	sort.Strings(names)
	var out []Healthcheck
	for _, n := range names {
		st := byService[n]
		if st.disable || st.test == nil {
			continue
		}
		cmd, kind := healthCommand(st.test)
		switch kind {
		case hcNone:
			continue
		case hcCommand:
			out = append(out, Healthcheck{Service: n, ReachabilityOnly: reachabilityOnly(cmd)})
		default:
			out = append(out, Healthcheck{Service: n})
		}
	}
	return out
}

// mergeHealthcheck lays the healthcheck keys of one compose file over what earlier files set for the service.
func mergeHealthcheck(byService map[string]*hcState, name string, hc map[string]any) {
	st := byService[name]
	if st == nil {
		st = &hcState{}
		byService[name] = st
	}
	if t, ok := hc["test"]; ok {
		st.test = t
	}
	if d, ok := hc["disable"]; ok {
		b, isBool := d.(bool)
		st.disable = isBool && b
	}
}

const (
	hcUnknown = iota
	hcNone
	hcCommand
)

// healthCommand turns a test value into a shell line: a string and CMD-SHELL are one, CMD is an argument
// vector, NONE switches the healthcheck off. Anything else is hcUnknown.
func healthCommand(test any) (string, int) {
	switch t := test.(type) {
	case string:
		if strings.TrimSpace(t) == "" {
			return "", hcNone
		}
		return t, hcCommand
	case []any:
		args := make([]string, len(t))
		for i, a := range t {
			s, ok := a.(string)
			if !ok {
				return "", hcUnknown
			}
			args[i] = s
		}
		if len(args) == 0 {
			return "", hcNone
		}
		switch args[0] {
		case "NONE":
			return "", hcNone
		case "CMD-SHELL":
			if len(args) == 2 {
				return args[1], hcCommand
			}
		case "CMD":
			if len(args) > 1 {
				return strings.Join(args[1:], " "), hcCommand
			}
		}
	}
	return "", hcUnknown
}

var (
	// trailing "|| exit 1" and the like do not check anything either.
	hcFallback = regexp.MustCompile(`\s*\|\|\s*(exit(\s+\d+)?|false)\s*$`)
	// output sent nowhere.
	hcQuiet  = regexp.MustCompile(`\d?&?>\s*/dev/null|2>&1`)
	hcShell  = regexp.MustCompile(`^(?:\S*/)?(?:ba|a|da)?sh\s+-c\s+(.+)$`)
	hcTCP    = regexp.MustCompile(`/dev/tcp/(?:localhost|127\.0\.0\.1|0\.0\.0\.0|\[?::1\]?)/`)
	hcReads  = regexp.MustCompile(`\b(?:grep|read|cat|awk|sed|case|egrep|jq)\b|\[\[|GET |HEAD `)
	hcSyntax = "|&;`<()"
)

// reachabilityOnly recognizes the common commands that only test that something answers on localhost. It is
// deliberately narrow: anything with a pipe, a second command, a comparison or an unknown program is not
// reachability only, so the hint never fires on a check it does not understand.
func reachabilityOnly(cmd string) bool {
	cmd = strings.TrimSpace(cmd)
	for i := 0; i < 2; i++ {
		m := hcShell.FindStringSubmatch(cmd)
		if m == nil {
			break
		}
		cmd = strings.Trim(strings.TrimSpace(m[1]), `'"`)
	}
	if hcReads.MatchString(cmd) {
		return false
	}
	if hcTCP.MatchString(cmd) {
		return true
	}
	cmd = hcQuiet.ReplaceAllString(hcFallback.ReplaceAllString(cmd, ""), "")
	if strings.ContainsAny(cmd, hcSyntax) || strings.Contains(cmd, "$(") {
		return false
	}
	fields := strings.Fields(cmd)
	if len(fields) == 0 {
		return false
	}
	switch filepath.Base(fields[0]) {
	case "curl", "wget":
		return true
	case "nc", "ncat", "netcat":
		for _, a := range fields[1:] {
			if strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.Contains(a, "z") {
				return true
			}
		}
	}
	return false
}
