package recipes

import "github.com/castrowithcee/qatlas-host/internal/software/recipe"

// Borg installs the package of the distribution, on RHEL, Rocky Linux and AlmaLinux the one of EPEL. The minimum is
// the 1.2 line, which every supported distribution that has the package ships.
func Borg() recipe.Recipe {
	return recipe.Recipe{
		Name:  "borg",
		Title: recipe.Text{EN: "BorgBackup", DE: "BorgBackup"},
		Summary: recipe.Text{
			EN: "Installs BorgBackup, an alternative backup tool for targets that support it. It has no settings: the backups set it up. On RHEL, Rocky Linux and AlmaLinux it comes from EPEL, which Qatlas Host sets up after your confirmation if the host has none.",
			DE: "Installiert BorgBackup, ein alternatives Backup-Werkzeug für Ziele, die es unterstützen. Es hat keine Einstellungen: die Backups richten es ein. Auf RHEL, Rocky Linux und AlmaLinux kommt es aus EPEL, das Qatlas Host nach Ihrer Bestätigung einrichtet, wenn der Host es nicht hat.",
		},
		Steps:       []recipe.Step{epelStep(), recipe.Package{Names: []string{"borgbackup"}}},
		MinVersions: map[string]string{"borgbackup": "1.2.0"},
	}
}
