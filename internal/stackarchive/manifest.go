// Package stackarchive is the file that moves one stack to another host: a tar stream encrypted as a whole with age,
// with a passphrase or for the key of one host. Its first entry is manifest.json, then come stack/ (the stack folder), settings.yaml (the settings
// of the stack), volumes/<key>/ (the content of each named volume) and dumps/<file> (the dumps of its databases). Owner
// and mode are kept as numbers and links as links, for a rootless engine also the ACLs, so the decrypted stream is a tar the import of the backups accepts.
package stackarchive

import (
	"regexp"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/ownermap"
)

// Suffix ends the name of every archive: a tar encrypted with age, which the program age opens as well.
const Suffix = ".tar.age"

// The entries at the top of the archive.
const (
	ManifestName = "manifest.json"
	StackDir     = "stack"
	SettingsName = "settings.yaml"
	VolumesDir   = "volumes"
	DumpsDir     = "dumps"
)

// Manifest says what the archive holds and where it comes from. It never holds the value of a secret.
type Manifest struct {
	Format int `json:"format"`
	// Version is the version of qhost that wrote the archive.
	Version string    `json:"qhost_version"`
	Created time.Time `json:"created"`
	Stack   string    `json:"stack"`
	// Project is the name of the Compose project.
	Project string `json:"project"`
	// Commit is the commit of the source the stack folder was at.
	Commit string `json:"commit,omitempty"`
	// Engine is the kind of the container engine, Architecture the platform of the host as "os/architecture".
	Engine       string `json:"engine"`
	Architecture string `json:"architecture"`
	// IDs is the range of a rootless engine, from which the owners and ACLs of the archive are numbers; nil for the system
	// engine. A release that does not know it refuses every archive of a rootless engine by Engine, so the format is one.
	IDs *ownermap.Namespace `json:"ids,omitempty"`
	// Stopped says the stack stood still while its data was read. Without it the parts of the archive need not fit
	// together, and only the dumps hold a consistent state of the databases.
	Stopped bool    `json:"stopped"`
	Images  []Image `json:"images"`
	// Versioned are the files of the stack folder that Git tracks, relative to it. All others were only on the host.
	Versioned []string `json:"versioned"`
	// Folders are the data folders of the stack, relative to the stack folder.
	Folders []string `json:"folders"`
	Volumes []Volume `json:"volumes"`
	Dumps   []Dump   `json:"dumps"`
	Routes  []Route  `json:"routes"`
	Ports   []Port   `json:"ports"`
	// Omitted are the sockets, pipes and devices that an archive does not hold, by their name in the archive.
	Omitted  []string `json:"omitted"`
	Warnings []Issue  `json:"warnings"`
	// NotChecked are the parts the check before the export could not read: what they hold is unknown, not empty.
	NotChecked []Issue `json:"not_checked"`
	// Receipt is a random value that proves to the old host that the archive was opened. Only WriteFor sets it, and it is
	// shown nowhere. A release that does not know it cannot open such an archive at all, so the format is one.
	Receipt string `json:"receipt,omitempty"`
}

// Image is an image of the stack. ID and Digests are empty when the engine did not have it locally.
type Image struct {
	Image        string   `json:"image"`
	ID           string   `json:"id,omitempty"`
	Digests      []string `json:"digests,omitempty"`
	Architecture string   `json:"architecture,omitempty"`
}

// Volume is a named volume: its key in the compose files, which names its folder in the archive, and its Docker name.
// Missing says Docker had not created it yet, so the archive has no folder for it.
type Volume struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Missing bool   `json:"missing,omitempty"`
}

var volumeKey = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9._-]{0,127}$`)

// ValidVolumeKey reports whether the key of a volume can name its folder in the archive.
func ValidVolumeKey(key string) bool { return volumeKey.MatchString(key) }

// Dump is a database of the stack: its Compose service, its kind and its file in dumps/. File is empty when there is no
// dump, and Skipped says why.
type Dump struct {
	Service string `json:"service,omitempty"`
	Kind    string `json:"kind"`
	File    string `json:"file,omitempty"`
	Skipped string `json:"skipped,omitempty"`
}

// Route is a domain the reverse proxy of the old host led to a port of a service of the stack. Cert is the kind of its
// certificate. Without Port or Cert the route cannot be made again from the archive.
type Route struct {
	Domain  string `json:"domain"`
	Service string `json:"service"`
	Port    int    `json:"port,omitempty"`
	Cert    string `json:"cert,omitempty"`
}

// Port is a published port; Open says the firewall of the old host let everyone reach it, for the reason Reason.
type Port struct {
	Service string `json:"service"`
	Port    int    `json:"port"`
	Open    bool   `json:"open"`
	Reason  string `json:"reason,omitempty"`
}

// Issue is a finding of the check before the export. Condition names the only case it blocks, such as the import into
// an existing source; empty means it is a warning.
type Issue struct {
	Code      string   `json:"code"`
	Reason    string   `json:"reason"`
	Condition string   `json:"condition,omitempty"`
	Items     []string `json:"items,omitempty"`
}
