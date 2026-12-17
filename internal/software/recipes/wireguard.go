package recipes

import "github.com/castrowithcee/qatlas-host/internal/software/recipe"

// WireGuardRecipeName is the name of the WireGuard recipe.
const WireGuardRecipeName = "wireguard"

// wireguardRecipe installs the tools of WireGuard from the distribution, which has them on Debian, Ubuntu and the RHEL
// family alike. It has no settings and starts nothing: the
// hub of the own VPN (vpn.hub-setup) makes the key, the interface and the firewall rules.
func wireguardRecipe() recipe.Recipe {
	return recipe.Recipe{
		Name:  WireGuardRecipeName,
		Title: recipe.Text{EN: "WireGuard", DE: "WireGuard"},
		Summary: recipe.Text{
			EN: "Installs wireguard-tools, the tools of WireGuard. It has no settings and starts nothing: the hub of your own VPN sets up the interface.",
			DE: "Installiert wireguard-tools, die Werkzeuge von WireGuard. Es hat keine Einstellungen und startet nichts: die Zentrale Ihres eigenen VPN richtet die Schnittstelle ein.",
		},
		Steps: []recipe.Step{recipe.Package{Names: []string{"wireguard-tools"}}},
	}
}
