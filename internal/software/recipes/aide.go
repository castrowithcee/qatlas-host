package recipes

import (
	"errors"
	"io/fs"
	"path"
	"regexp"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// AideRecipeName is the name of the recipe of AIDE.
const AideRecipeName = "aide"

// The configuration and the database of qhost for AIDE. They stand beside those of the package, which stay as they are.
// The folder of the database is made by the unit of the daily run (package filecheck), for root only.
const (
	AideConfigPath      = "/etc/qhost-aide.conf"
	AideDataDir         = "/var/lib/qhost-aide"
	AideDatabasePath    = AideDataDir + "/aide.db"
	AideNewDatabasePath = AideDataDir + "/aide.db.new"
)

// The other files of the daily run in AideDataDir. AideScanFile and AideOldScanFile are databases that AIDE writes right now,
// AideKnownFile and AideOpenFile what the run knows of the host and which changes are open, AideResultFile what the host
// service reads.
const (
	AideScanFile    = "scan.db"
	AideOldScanFile = "scan-before.db"
	AideKnownFile   = "known.json.gz"
	AideOpenFile    = "open.json"
	AideResultFile  = "result.json"
	AideLockFile    = "lock"
)

// aideDataFiles are all files of the daily run. Each but the databases of AIDE and the lock is written beside itself first.
func aideDataFiles() []string {
	out := []string{path.Base(AideNewDatabasePath), AideScanFile, AideOldScanFile, AideLockFile}
	for _, f := range []string{path.Base(AideDatabasePath), AideKnownFile, AideOpenFile, AideResultFile} {
		out = append(out, f, f+".tmp")
	}
	return out
}

const maxAideFolders = 32

// aidePath is a path without a character that the configuration of AIDE reads as more than itself; the rest of a regular
// expression is quoted when it is written. "@@" starts a directive.
var aidePath = regexp.MustCompile(`^(/[A-Za-z0-9._+@-]+)+$`)

// validAideFolders accepts absolute paths separated by spaces.
func validAideFolders(v string) error {
	paths := strings.Fields(v)
	if len(paths) == 0 || len(paths) > maxAideFolders {
		return errors.New("the value must hold 1 to 32 folders, separated by spaces")
	}
	for _, p := range paths {
		if !aidePath.MatchString(p) || path.Clean(p) != p || strings.Contains(p, "@@") {
			return errors.New("the value has an entry that is not an absolute path of letters, digits and . _ + @ -")
		}
	}
	return nil
}

// aideRecipe installs AIDE of the distribution with a configuration and database of qhost. It makes no first database:
// that takes minutes and belongs to the daily run. On Debian the package recommends aide-common, whose daily check needs a mail
// server; an AIDE that is taken over may have it, so its timer and its cron script are switched off.
func aideRecipe() recipe.Recipe {
	sub, err := fs.Sub(templates, "templates")
	if err != nil {
		panic(err)
	}
	return recipe.Recipe{
		Name:  AideRecipeName,
		Title: recipe.Text{EN: "AIDE", DE: "AIDE"},
		Summary: recipe.Text{
			EN: "Installs AIDE, which records the system files and tells what was changed, added or deleted since. Qatlas Host uses its own configuration and database, only for root. An AIDE that is set up stays as it is, but its own daily check is switched off until you remove the recipe.",
			DE: "Installiert AIDE. Es merkt sich die Systemdateien und zeigt, was seitdem geändert, hinzugefügt oder gelöscht wurde. Qatlas Host nutzt eine eigene Konfiguration und Datenbank, nur für root. Ein eingerichtetes AIDE bleibt, wie es ist, nur seine eigene tägliche Prüfung ist abgeschaltet, bis Sie das Rezept entfernen.",
		},
		Settings: []recipe.Setting{
			{Key: "include", Kind: tui.FieldText, Valid: validAideFolders,
				Label: recipe.Text{EN: "Also check", DE: "Zusätzlich prüfen"},
				Help: recipe.Text{
					EN: "Further folders to check, separated by spaces, for example /srv/www. The system folders are always checked.",
					DE: "Weitere Ordner, die geprüft werden, durch Leerzeichen getrennt, zum Beispiel /srv/www. Die Systemordner werden immer geprüft."}},
			{Key: "exclude", Kind: tui.FieldText, Valid: validAideFolders,
				Label: recipe.Text{EN: "Leave out", DE: "Auslassen"},
				Help: recipe.Text{
					EN: "Folders or files that are not checked, separated by spaces, for example /opt/app/cache.",
					DE: "Ordner oder Dateien, die nicht geprüft werden, durch Leerzeichen getrennt, zum Beispiel /opt/app/cache."}},
		},
		Steps: []recipe.Step{
			// First, so that the package finds its timer masked and does not start it.
			recipe.Unschedule{Backend: "apt", Timer: "dailyaidecheck.timer"},
			recipe.Unschedule{Backend: "dnf", Timer: "aide-check.timer"},
			recipe.Package{Names: []string{"aide"}, NoRecommends: true},
			// Only Ubuntu 22.04 runs this script beside systemd; the newer one, dailyaidecheck, does nothing under systemd.
			recipe.Unschedule{Backend: "apt", Cron: "/etc/cron.daily/aide"},
			recipe.OwnFile{Path: AideConfigPath, Template: "aide.conf.tmpl"},
			recipe.OwnData{Dir: AideDataDir, Files: aideDataFiles()},
			recipe.Verify{Files: []string{AideConfigPath}},
		},
		Templates: sub,
		// 0.17 reads database_in; the versions of the supported distributions are newer.
		MinVersions: map[string]string{"aide": "0.17"},
	}
}
