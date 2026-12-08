package recipes

import "github.com/castrowithcee/qatlas-host/internal/software/recipe"

// Restic installs the package of the distribution. The minimum has `dump --archive zip` (0.12) and
// `restore --verify` (0.9.2), which the backups use to export and to check; Debian 12 ships 0.14.
func Restic() recipe.Recipe {
	return recipe.Recipe{
		Name:  "restic",
		Title: recipe.Text{EN: "restic", DE: "restic"},
		Summary: recipe.Text{
			EN: "Installs restic, the backup tool of qhost. It has no settings: the backups set it up.",
			DE: "Installiert restic, das Backup-Werkzeug von qhost. Es hat keine Einstellungen: die Backups richten es ein.",
		},
		Backends:    []string{"apt"}, // RHEL family: EPEL only
		Steps:       []recipe.Step{recipe.Package{Names: []string{"restic"}}},
		MinVersions: map[string]string{"restic": "0.12.0"},
	}
}
