package recipes

import "github.com/castrowithcee/qatlas-host/internal/software/recipe"

// Borg installs the package of the distribution. The minimum is the 1.2 line, which every supported
// distribution that has the package ships.
func Borg() recipe.Recipe {
	return recipe.Recipe{
		Name:  "borg",
		Title: recipe.Text{EN: "BorgBackup", DE: "BorgBackup"},
		Summary: recipe.Text{
			EN: "Installs BorgBackup, an alternative backup tool for targets that support it. It has no settings: the backups set it up.",
			DE: "Installiert BorgBackup, ein alternatives Backup-Werkzeug für Ziele, die es unterstützen. Es hat keine Einstellungen: die Backups richten es ein.",
		},
		Backends:    []string{"apt"}, // RHEL family: EPEL only
		Steps:       []recipe.Step{recipe.Package{Names: []string{"borgbackup"}}},
		MinVersions: map[string]string{"borgbackup": "1.2.0"},
	}
}
