// Package routefound finds the Traefik and Caddy labels that stacks and containers already carry, and Caddy containers
// that qhost did not set up, so that qhost can show them next to its own routes. It only reads: labels and
// configuration are never replaced, rewritten or removed.
package routefound

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// maxContainers bounds how many running containers one search reads, one call each.
const maxContainers = 200

// Found is one router that labels describe. Router and Rule are empty for a service that only sets traefik.enable.
type Found struct {
	// Stack is the stack (Compose project) the labels belong to; Service is its service. Container is the name of the
	// running container, empty when only a compose file has them.
	Stack, Service, Container string
	Router, Rule              string
	// Proxy names the proxy the labels or the container belong to: ProxyCaddy, or empty for Traefik.
	Proxy string
	// Enable is the value of traefik.enable as written, empty when the labels do not set it.
	Enable string
	// InCompose and Running say where the labels were read: in a compose file of a stack, in a running container.
	InCompose, Running bool
}

var ruleLabel = regexp.MustCompile(`^traefik\.http\.routers\.([^.]+)\.rule$`)

// Parse turns the labels of one service into its routers, sorted by name. Labels that are not about Traefik give none.
func Parse(labels map[string]string) []Found {
	enable, has := labels["traefik.enable"]
	var out []Found
	for k, v := range labels {
		if m := ruleLabel.FindStringSubmatch(k); m != nil {
			out = append(out, Found{Router: m[1], Rule: v, Enable: enable})
		}
	}
	if len(out) == 0 && has {
		out = append(out, Found{Enable: enable})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Router < out[j].Router })
	return out
}

// Source is what the search reads, over the service channel: the stacks of every deploy service, the containers of
// the host and one container in detail.
type Source interface {
	Stacks(ctx context.Context) ([]control.StacksResult, error)
	Containers(ctx context.Context) ([]control.ContainerGroup, error)
	Container(ctx context.Context, name string) (control.ContainerDetail, error)
}

// Result is what a search found, and what it could not read.
type Result struct {
	Found []Found
	Notes []string
}

// Collect reads the compose files of the stacks and the labels of the running containers. A part that cannot be read
// is a note; the others are still shown.
func Collect(ctx context.Context, src Source) Result {
	var res Result
	all := map[string]*Found{}
	add := func(f Found) {
		key := strings.Join([]string{f.Stack, f.Service, f.Router, f.Rule}, "\x00")
		if old, ok := all[key]; ok {
			old.InCompose, old.Running = old.InCompose || f.InCompose, old.Running || f.Running
			if f.Container != "" {
				old.Container = f.Container
			}
			return
		}
		all[key] = &f
	}
	res.composeFound(ctx, src, add)
	res.containerFound(ctx, src, add)
	for _, f := range all {
		res.Found = append(res.Found, *f)
	}
	slices.SortFunc(res.Found, func(a, b Found) int {
		return strings.Compare(strings.Join([]string{a.Stack, a.Service, a.Router}, "\x00"), strings.Join([]string{b.Stack, b.Service, b.Router}, "\x00"))
	})
	return res
}

func (r *Result) composeFound(ctx context.Context, src Source, add func(Found)) {
	lists, err := src.Stacks(ctx)
	if err != nil {
		r.Notes = append(r.Notes, fmt.Sprintf("the stacks could not be read: %v", err))
		return
	}
	loaded := map[string][]stacks.Stack{}
	for _, l := range lists {
		for _, info := range l.Stacks {
			if info.Error != "" {
				continue
			}
			if _, ok := l.StackDir(info.Name); !ok {
				continue
			}
			root := cmp.Or(info.SourceDir, l.Dir)
			list, ok := loaded[root]
			if !ok {
				list, err = stacks.Load(root)
				if err != nil {
					r.Notes = append(r.Notes, fmt.Sprintf("the stack folder %s could not be read: %v", root, err))
				}
				loaded[root] = list
			}
			for _, st := range list {
				if st.Name != info.Name || st.Err != nil {
					continue
				}
				labels, err := stacks.ReadLabels(st.Dir, st.ComposeFiles)
				if err != nil {
					r.Notes = append(r.Notes, fmt.Sprintf("the compose files of %s could not be read: %v", info.Name, err))
					continue
				}
				for _, svc := range sortedKeys(labels) {
					for _, f := range append(Parse(labels[svc]), ParseCaddy(labels[svc])...) {
						f.Stack, f.Service, f.InCompose = info.Name, svc, true
						add(f)
					}
				}
			}
		}
	}
}

func (r *Result) containerFound(ctx context.Context, src Source, add func(Found)) {
	groups, err := src.Containers(ctx)
	if err != nil {
		r.Notes = append(r.Notes, fmt.Sprintf("the containers could not be read: %v", err))
		return
	}
	read := 0
	for _, g := range groups {
		for _, c := range g.Containers {
			if c.EngineState != "running" {
				continue
			}
			if read == maxContainers {
				r.Notes = append(r.Notes, fmt.Sprintf("only the first %d running containers were read", maxContainers))
				return
			}
			read++
			d, err := src.Container(ctx, c.Name)
			if err != nil {
				r.Notes = append(r.Notes, fmt.Sprintf("the labels of container %s could not be read: %v", c.Name, err))
				continue
			}
			found := append(Parse(d.Labels), ParseCaddy(d.Labels)...)
			if cf := CaddyContainer(d); cf != nil {
				found = append(found, *cf)
			}
			for _, f := range found {
				f.Stack, f.Service, f.Container, f.Running = d.Project, d.Labels["com.docker.compose.service"], d.Name, true
				add(f)
			}
		}
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
