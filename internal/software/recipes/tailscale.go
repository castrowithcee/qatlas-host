package recipes

import (
	_ "embed"
	"errors"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// tailscaleKey is the public key that signs the packages of Tailscale, for apt and for dnf alike. Its
// fingerprint is 2596 A99E AAB3 3821 893C 0A79 458C A832 957F 5868.
//
//go:embed keys/tailscale.asc
var tailscaleKey string

// TailscaleRecipeName is the name of the Tailscale recipe.
const TailscaleRecipeName = "tailscale"

// tailscaleRecipe installs the client from the package source of Tailscale and, when an auth key is given,
// signs the host in, optionally to a control server of one's own such as Headscale.
func tailscaleRecipe() recipe.Recipe {
	return recipe.Recipe{
		Name:  TailscaleRecipeName,
		Title: recipe.Text{EN: "Tailscale", DE: "Tailscale"},
		Summary: recipe.Text{
			EN: "A private network between your own hosts and devices, from the package source of Tailscale. Works with Tailscale or with a control server of your own.",
			DE: "Ein privates Netz zwischen Ihren eigenen Hosts und Geräten, aus der Paketquelle von Tailscale. Läuft mit Tailscale oder mit einem eigenen Verwaltungsserver.",
		},
		Settings: []recipe.Setting{
			{Key: "auth-key", Kind: tui.FieldMasked, Valid: checkAuthKey,
				Label: recipe.Text{EN: "Auth key", DE: "Auth-Key"},
				Help: recipe.Text{
					EN: "A key from your Tailscale or Headscale admin that lets this host join without a web login. It is kept in the vault, passed to 'tailscale up' on standard input and never shown or logged. Leave it empty to install only and sign in yourself later.",
					DE: "Ein Schlüssel aus Ihrer Tailscale- oder Headscale-Verwaltung, mit dem dieser Host ohne Web-Anmeldung beitritt. Er liegt im Tresor, geht an 'tailscale up' über die Standardeingabe und wird nie angezeigt oder protokolliert. Leer lassen, um nur zu installieren und sich später selbst anzumelden.",
				}},
			{Key: "login-server", Kind: tui.FieldText, Valid: recipe.CheckServerURL,
				Label: recipe.Text{EN: "Control server", DE: "Verwaltungsserver"},
				Help: recipe.Text{
					EN: "The address of your own control server, for example https://headscale.example.org. Only https is accepted. Empty means the service of Tailscale. It is given to 'tailscale up' as --login-server.",
					DE: "Die Adresse Ihres eigenen Verwaltungsservers, zum Beispiel https://headscale.example.org. Nur https wird angenommen. Leer bedeutet der Dienst von Tailscale. Sie wird 'tailscale up' als --login-server übergeben.",
				}},
		},
		Steps: []recipe.Step{
			// shortcut: one release of Debian for apt. The RHEL path of dnf follows the release and also serves Rocky Linux
			// and AlmaLinux.
			recipe.Source{Name: "tailscale",
				URIs: []string{"https://pkgs.tailscale.com/stable/debian"}, Suites: []string{"bookworm"}, Components: []string{"main"}, Key: tailscaleKey,
				RPMBaseURL: "https://pkgs.tailscale.com/stable/rhel/$releasever/$basearch", RPMKey: tailscaleKey},
			recipe.Package{Names: []string{"tailscale"}},
			recipe.Service{Unit: "tailscaled.service"},
			recipe.TailscaleUp{KeySetting: "auth-key", ServerSetting: "login-server"},
			recipe.Verify{Units: []string{"tailscaled.service"}},
		},
		Revision: 1,
		Corrections: []recipe.Correction{{Revision: 1, Backend: "dnf", Setup: true,
			Sign: &recipe.Sign{Path: recipe.RepoPath("tailscale"), Text: "/stable/centos/"}, What: recipe.Text{
				EN: "Tailscale comes from its package source for RHEL instead of the one for CentOS Stream.",
				DE: "Tailscale kommt aus seiner Paketquelle für RHEL statt aus der für CentOS Stream.",
			}}},
	}
}

// checkAuthKey refuses a value that cannot be an auth key. Real keys are long; the length also keeps a short
// value from matching inside the fixed arguments of the command that receives it.
func checkAuthKey(v string) error {
	if len(v) < 16 || strings.ContainsAny(v, " \t") {
		return errors.New("the auth key is at least 16 characters long and has no spaces")
	}
	return nil
}
