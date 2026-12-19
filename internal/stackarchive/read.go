package stackarchive

import (
	"archive/tar"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"filippo.io/age"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

// manifestFormat is the format number of the archive, the member format of its manifest.
const manifestFormat = 1

// maxWorkFactor bounds what a foreign archive can make scrypt cost: 256 MiB of memory.
const maxWorkFactor = 18

// ErrPassphrase is an archive the passphrase does not open.
var ErrPassphrase = errors.New("the passphrase does not open the archive")

// ErrKey is an archive the private key does not open.
var ErrKey = errors.New("the key does not open the archive")

var errNoManifest = errors.New("the archive does not start with a manifest")

// Decrypt opens the archive in r with passphrase, writes the plain tar into w and returns the manifest. It reads to the
// end, which is what proves the archive complete and unchanged: after an error nothing in w may be used. The tar is
// still not trusted, since anyone can make an archive: unpack it as an import of the backups does.
func Decrypt(w io.Writer, r io.Reader, passphrase string) (Manifest, error) {
	id, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		return Manifest{}, ErrPassphrase
	}
	id.SetMaxWorkFactor(maxWorkFactor)
	return decrypt(w, r, id, ErrPassphrase)
}

// DecryptWith is Decrypt for an archive of WriteFor. identity is the private key in the text form of age.
func DecryptWith(w io.Writer, r io.Reader, identity string) (Manifest, error) {
	id, err := age.ParseX25519Identity(identity)
	if err != nil {
		return Manifest{}, ErrKey
	}
	return decrypt(w, r, id, ErrKey)
}

// decrypt opens r with id; mismatch is the error of an archive that id does not open.
func decrypt(w io.Writer, r io.Reader, id age.Identity, mismatch error) (Manifest, error) {
	plain, err := age.Decrypt(r, id)
	var wrong *age.NoIdentityMatchError
	if errors.As(err, &wrong) {
		return Manifest{}, mismatch
	}
	if err != nil {
		return Manifest{}, fmt.Errorf("the file is no stack archive of qhost or is damaged: %w", err)
	}
	tee := io.TeeReader(plain, w)
	tr := tar.NewReader(tee)
	m, err := readManifest(tr)
	if err != nil {
		return Manifest{}, err
	}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Manifest{}, fmt.Errorf("the archive is damaged or cut off: %w", err)
		}
		top, _, _ := strings.Cut(h.Name, "/")
		if !slices.Contains([]string{StackDir, SettingsName, VolumesDir, DumpsDir}, top) {
			return Manifest{}, fmt.Errorf("the archive holds the entry %q, which no stack archive has", h.Name)
		}
	}
	// The tar ends before the stream does, and only the end of the stream proves that nothing is cut off.
	if _, err := io.Copy(io.Discard, tee); err != nil {
		return Manifest{}, fmt.Errorf("the archive is damaged or cut off: %w", err)
	}
	return m, nil
}

func readManifest(tr *tar.Reader) (Manifest, error) {
	h, err := tr.Next()
	if err != nil {
		return Manifest{}, fmt.Errorf("the archive is damaged or cut off: %w", err)
	}
	if h.Name != ManifestName || h.Typeflag != tar.TypeReg {
		return Manifest{}, errNoManifest
	}
	return ReadManifest(tr)
}

// ReadManifest reads the content of the entry ManifestName.
func ReadManifest(r io.Reader) (Manifest, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxManifest+1))
	if err != nil {
		return Manifest{}, fmt.Errorf("the archive is damaged or cut off: %w", err)
	}
	if len(data) > maxManifest {
		return Manifest{}, errNoManifest
	}
	if err := formatnum.CheckJSON(ManifestName, "format", data, manifestFormat); err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("the manifest of the archive cannot be read: %w", err)
	}
	return m, nil
}
