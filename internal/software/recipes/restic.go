package recipes

import "github.com/castrowithcee/qatlas-host/internal/software/recipe"

// Restic installs the package of the distribution, on RHEL, Rocky Linux and AlmaLinux the one of EPEL. The minimum has `dump --archive zip` (0.12) and
// `restore --verify` (0.9.2), which the backups use to export and to check; Debian 12 ships 0.14.
func Restic() recipe.Recipe {
	return recipe.Recipe{
		Name:  "restic",
		Title: recipe.Text{EN: "restic", DE: "restic"},
		Summary: recipe.Text{
			EN: "Installs restic, the backup tool of Qatlas Host. It has no settings: the backups set it up. On RHEL, Rocky Linux and AlmaLinux it comes from EPEL, which Qatlas Host sets up after your confirmation if the host has none.",
			DE: "Installiert restic, das Backup-Werkzeug von Qatlas Host. Es hat keine Einstellungen: die Backups richten es ein. Auf RHEL, Rocky Linux und AlmaLinux kommt es aus EPEL, das Qatlas Host nach Ihrer Bestätigung einrichtet, wenn der Host es nicht hat.",
		},
		Steps:       []recipe.Step{epelStep(), recipe.Package{Names: []string{"restic"}}},
		MinVersions: map[string]string{"restic": "0.12.0"},
	}
}
