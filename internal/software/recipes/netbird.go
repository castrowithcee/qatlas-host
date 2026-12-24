package recipes

import (
	"bytes"
	"errors"
	"io/fs"
	"regexp"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// netbirdKey is what a setup key of NetBird looks like: letters, digits, dash and underscore. The real ones are
// UUIDs; the wider form only keeps a value from reaching Compose with a character it reads.
var netbirdKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

func checkSetupKey(v string) error {
	if !netbirdKey.MatchString(v) {
		return errors.New("the setup key is 16 to 128 letters, digits, dashes or underscores")
	}
	return nil
}

// imageFS puts netbirdImage where the templates have the word NETBIRD_IMAGE.
type imageFS struct{ fs.FS }

func (f imageFS) ReadFile(name string) ([]byte, error) {
	b, err := fs.ReadFile(f.FS, name)
	return bytes.ReplaceAll(b, []byte("NETBIRD_IMAGE"), []byte(netbirdImage)), err
}

// netbirdRecipe runs the NetBird client as a stack on the network of the host. The image is pinned to a version and
// its digest, so that the client changes only with a release of qhost.
func netbirdRecipe() recipe.Recipe {
	sub, err := fs.Sub(templates, "templates")
	if err != nil {
		panic(err)
	}
	return recipe.Recipe{
		Name:  recipe.NetbirdRecipeName,
		Title: recipe.Text{EN: "NetBird", DE: "NetBird"},
		Summary: recipe.Text{
			EN: "A private network with direct connections between your own hosts and devices, as a container (NetBird client). Works with NetBird Cloud or with a management server of your own.",
			DE: "Ein privates Netz mit direkten Verbindungen zwischen Ihren eigenen Hosts und Geräten, als Container (NetBird-Client). Läuft mit NetBird Cloud oder mit einem eigenen Verwaltungsserver.",
		},
		Settings: []recipe.Setting{
			{Key: "management-url", Kind: tui.FieldText, Default: "https://api.netbird.io", Valid: recipe.CheckServerURL,
				Label: recipe.Text{EN: "Management server", DE: "Verwaltungsserver"},
				Help: recipe.Text{
					EN: "The address of the management server, for example https://netbird.example.org. Only https is accepted. The default is NetBird Cloud. It is given to the client as NB_MANAGEMENT_URL.",
					DE: "Die Adresse des Verwaltungsservers, zum Beispiel https://netbird.example.org. Nur https wird angenommen. Standard ist NetBird Cloud. Sie geht als NB_MANAGEMENT_URL an den Client.",
				}},
			{Key: "setup-key", Kind: tui.FieldMasked, Valid: checkSetupKey,
				Label: recipe.Text{EN: "Setup key", DE: "Setup-Key"},
				Help: recipe.Text{
					EN: "A key from your NetBird admin that lets this host join without a web login. It is kept in the vault and in secrets.env of the stack, which Git never holds, and is never shown or logged. Leave it empty to set up the client only and add the key later.",
					DE: "Ein Schlüssel aus Ihrer NetBird-Verwaltung, mit dem dieser Host ohne Web-Anmeldung beitritt. Er liegt im Tresor und in secrets.env des Stacks, das Git nie enthält, und wird nie angezeigt oder protokolliert. Leer lassen, um nur den Client einzurichten und den Schlüssel später nachzutragen.",
				}},
		},
		Steps: []recipe.Step{
			// The client makes a WireGuard interface from its container. On RHEL 9 the SELinux policy refuses a container
			// to load the module (boolean domain_kernel_load_modules, off there and on since RHEL 10).
			recipe.KernelModule{Name: "wireguard", RHELMajors: []string{"9"}},
			recipe.Stack{
				Files: []recipe.StackFile{
					{Name: "compose.yaml", Template: "netbird.compose.yaml.tmpl"},
					{Name: ".env", Template: "netbird.env.tmpl"},
				},
				Conflict: recipe.NetbirdRunning,
			},
		},
		Templates: imageFS{sub},
		Revision:  1,
		Corrections: []recipe.Correction{{Revision: 1, Backend: "dnf", RHELMajors: []string{"9"}, What: recipe.Text{
			EN: "The host loads the kernel module wireguard now and at every start, because SELinux does not let the container load it.",
			DE: "Der Host lädt das Kernelmodul wireguard jetzt und bei jedem Start, weil SELinux es den Container nicht laden lässt.",
		}}},
	}
}
