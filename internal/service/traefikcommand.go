package service

import (
	"context"
	"regexp"
	"strings"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// commandSource returns the arguments a container was started with; the engine client implements it.
type commandSource interface {
	Command(ctx context.Context, id string) ([]string, error)
}

// traefikArg are the arguments of Traefik whose value leaves the service: those that decide which labels become a route.
var traefikArg = regexp.MustCompile(`(?i)^(configfile|core\.defaultrulesyntax|` +
	`entrypoints\.[^.]+\.(address|asdefault|http\.(middlewares|tls(\.(certresolver|options))?|redirections\.entrypoint\.(to|priority)))|` +
	`providers\.docker(\.(endpoint|exposedbydefault|network|usebindportip|allowemptyservices|watch))?|` +
	`providers\.file(\.(directory|filename))?)$`)

// traefikCommand reads how a running container starts Traefik; nil for any other container and when it cannot be read.
func (s *containerService) traefikCommand(ctx context.Context, d docker.Details, value func(string) string) *control.TraefikCommand {
	src, ok := s.docker.(commandSource)
	if !ok || d.State != "running" || !control.IsTraefikImage(d.Image) {
		return nil
	}
	args, err := src.Command(ctx, d.ID)
	if err != nil {
		return nil
	}
	out := traefikArgs(args)
	for i := range out.Args {
		out.Args[i] = value(out.Args[i])
	}
	return &out
}

// traefikArgs reads the arguments as Traefik does: --name=value, --name value, or --name for a switch.
func traefikArgs(args []string) control.TraefikCommand {
	if len(args) > 0 && args[0] == "traefik" {
		args = args[1:]
	}
	var out control.TraefikCommand
	for i := 0; i < len(args); i++ {
		name := strings.TrimPrefix(strings.TrimPrefix(args[i], "-"), "-")
		if name == args[i] || name == "" || name[0] == '-' || name[0] == '=' {
			return control.TraefikCommand{Other: true}
		}
		name, value, given := strings.Cut(name, "=")
		if !given {
			value = "true"
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				value = args[i]
			}
		}
		// An address with an @ holds a password.
		if secret := strings.Contains(value, "://") && strings.Contains(value, "@"); traefikArg.MatchString(name) && !secret {
			name += "=" + value
		}
		out.Args = append(out.Args, name)
	}
	return out
}
