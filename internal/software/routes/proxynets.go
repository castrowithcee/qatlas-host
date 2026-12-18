package routes

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// OverrideFile is the compose file of the proxy stack that holds its networks to the stacks of the routes. Compose
// reads it by its name next to compose.yaml, so the compose file of the recipe stays as the recipe wrote it.
const OverrideFile = "compose.override.yaml"

// NetworkName is the external Docker network that joins the reverse proxy and the stack called stack, and
// nothing else.
func NetworkName(stack string) string { return "qhost-proxy-" + stack }

// Alias is the name by which the proxy reaches service of stack inside the network of that stack. It holds the
// stack, so two stacks with a service of the same name stay apart for a proxy that is in both networks, which
// the plain service name would not.
func Alias(stack, service string) string { return service + "." + stack + ".qhost" }

// Stacks returns the sorted names of the stacks that a route leads to; each has its own network with the proxy.
func (l List) Stacks() []string {
	var out []string
	for _, r := range l.Routes {
		if r.Target.Kind == KindStack && !slices.Contains(out, r.Target.Stack) {
			out = append(out, r.Target.Stack)
		}
	}
	slices.Sort(out)
	return out
}

// RenderOverride returns the file that joins service, the proxy, to the network of each stack and to default, so
// that it keeps the network it has without any. It shares no network between the stacks.
func RenderOverride(service string, stacks []string) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\nservices:\n  %s:\n    networks:\n      - default\n", fileMarker, service)
	for _, s := range stacks {
		fmt.Fprintf(&b, "      - %s\n", NetworkName(s))
	}
	b.WriteString("networks:\n")
	for _, s := range stacks {
		fmt.Fprintf(&b, "  %s:\n    external: true\n", NetworkName(s))
	}
	return []byte(b.String())
}

// SyncOverride makes the folder of the proxy stack hold the file for the stacks of l, or none when no route leads
// to a stack. It never touches a file of that name that qhost did not write, which is an error only when a route needs
// the file. It reports whether it wrote or removed the file.
func SyncOverride(dir, service string, l List) (bool, error) {
	path := filepath.Join(dir, OverrideFile)
	info, err := os.Lstat(path)
	exists := err == nil
	stacks := l.Stacks()
	if exists && !(info.Mode().IsRegular() && hasMarker(path)) {
		if len(stacks) == 0 {
			return false, nil
		}
		return false, fmt.Errorf("%s was not written by qhost; move it away or join the networks of the stacks in it yourself", path)
	}
	if len(stacks) == 0 {
		if !exists {
			return false, nil
		}
		return true, os.Remove(path)
	}
	content := RenderOverride(service, stacks)
	if exists && sameFile(path, content) {
		return false, nil
	}
	return true, writeAtomic(path, content)
}
