package recipes

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// webPorts are the ports a reverse proxy publishes.
var webPorts = []string{"80/tcp", "443/tcp"}

// direct are the recipes a control station may install and set up without an approval, where a host permits it, with the
// ports of the host each needs open. A new recipe belongs here only when it has no secret and changes neither who
// reaches the host or administers it nor the firewall, a VPN or who is banned; every other one needs an approval.
var direct = map[string][]string{
	"tmux": nil, "mc": nil, "fzf": nil, "micro": nil, "restic": nil, "borg": nil,
	recipe.TraefikRecipeName: webPorts, recipe.CaddyRecipeName: webPorts,
}

// Direct returns the ports of the host the recipe name needs open; ok is false for a recipe that always needs an
// approval.
func Direct(name string) (ports []string, ok bool) {
	ports, ok = direct[name]
	return slices.Clone(ports), ok
}

// CheckDirect says why the arguments of recipe.install, or of recipe.configure with configure, need an approval. It does
// not check the values of the settings, which the action does.
func CheckDirect(args []string, configure bool) error {
	if len(args) == 0 {
		return errors.New("no recipe is named")
	}
	if _, ok := direct[args[0]]; !ok {
		return fmt.Errorf("the recipe %s is not one that runs without an approval", args[0])
	}
	var given []string
	for _, a := range args[1:] {
		if strings.HasPrefix(a, "-") {
			return errors.New("an option of a recipe is chosen by an administrator")
		}
		key, _, _ := strings.Cut(a, "=")
		given = append(given, key)
	}
	if rec, ok := Default().Get(args[0]); configure && ok {
		for _, s := range rec.Settings {
			named := slices.Contains(given, s.Key)
			switch {
			case s.Older != "" && named:
				return fmt.Errorf("the setting %s is changed by an administrator of the host", s.Key)
			case s.Older == "" && !named:
				// The action takes the default for a setting it is not given, which would undo what is set now.
				return fmt.Errorf("the setting %s is not named and would go back to its default", s.Key)
			}
		}
	}
	return nil
}
