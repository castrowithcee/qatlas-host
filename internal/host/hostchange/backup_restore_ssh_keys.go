package hostchange

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/pem"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"golang.org/x/crypto/ssh"
	"golang.org/x/sys/unix"
)

// The SSH keys of a server. No error and no text made here holds any part of a private key.

const (
	sshDir     = "/etc/ssh"
	minRSABits = 2048
)

// hostKeyType is a type of key a server has by default, with the key types of SSH in its file.
type hostKeyType struct {
	name string
	is   []string
}

var hostKeyTypes = []hostKeyType{
	{"ed25519", []string{ssh.KeyAlgoED25519}},
	{"ecdsa", []string{ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384, ssh.KeyAlgoECDSA521}},
	{"rsa", []string{ssh.KeyAlgoRSA}},
}

func validHostKeyType(name string) bool {
	return slices.ContainsFunc(hostKeyTypes, func(t hostKeyType) bool { return t.name == name })
}

// hostKeyName is the file of the private key of a type; the public one has the same name with .pub.
func hostKeyName(typ string) string { return "ssh_host_" + typ + "_key" }

func hostKeyPath(typ string) string { return path.Join(restoreRoot, sshDir, hostKeyName(typ)) }

// hostKey is one key of an old server, written anew from what was read. PrivateMeta and PublicMeta are the owner and
// the permissions its files get.
type hostKey struct {
	Type        string   `json:"type"`
	Private     []byte   `json:"private"`
	Public      []byte   `json:"public"`
	PrivateMeta fileMeta `json:"private_meta"`
	PublicMeta  fileMeta `json:"public_meta"`
	fingerprint string
}

func (k hostKey) String() string {
	return strings.ToUpper(k.Type) + " " + k.fingerprint
}

// readHostKey accepts a private key of the type only when it works and the public one belongs to it.
func readHostKey(typ string, types []string, private, public []byte) (hostKey, error) {
	raw, err := ssh.ParseRawPrivateKey(private)
	if err != nil {
		return hostKey{}, errors.New("its private part cannot be read")
	}
	signer, err := ssh.NewSignerFromKey(raw)
	if err != nil || !slices.Contains(types, signer.PublicKey().Type()) {
		return hostKey{}, errors.New("it is no key of this type")
	}
	if r, ok := raw.(*rsa.PrivateKey); ok && r.N.BitLen() < minRSABits {
		return hostKey{}, fmt.Errorf("it has fewer than %d bits", minRSABits)
	}
	pub, _, options, rest, err := ssh.ParseAuthorizedKey(public)
	if err != nil || len(options) > 0 || len(bytes.TrimSpace(rest)) > 0 {
		return hostKey{}, errors.New("its public part cannot be read")
	}
	if !bytes.Equal(pub.Marshal(), signer.PublicKey().Marshal()) || !signsFor(signer, pub) {
		return hostKey{}, errors.New("its private and its public part do not belong together")
	}
	block, err := ssh.MarshalPrivateKey(raw, "")
	if err != nil {
		return hostKey{}, errors.New("its private part cannot be written")
	}
	return hostKey{Type: typ, Private: pem.EncodeToMemory(block), Public: ssh.MarshalAuthorizedKey(pub), fingerprint: ssh.FingerprintSHA256(pub)}, nil
}

// signsFor proves the pair with a signature: the file of an ed25519 key names its public part itself.
func signsFor(signer ssh.Signer, pub ssh.PublicKey) bool {
	proof := []byte("qhost")
	sig, err := signer.Sign(rand.Reader, proof)
	return err == nil && pub.Verify(proof, sig) == nil
}

// fingerprintIn is the fingerprint of a private or a public key file, empty for anything else.
func fingerprintIn(data []byte) string {
	if pub, _, _, _, err := ssh.ParseAuthorizedKey(data); err == nil {
		return ssh.FingerprintSHA256(pub)
	}
	if signer, err := ssh.ParsePrivateKey(data); err == nil {
		return ssh.FingerprintSHA256(signer.PublicKey())
	}
	return ""
}

// readKeyFile reads a file here without following a link; meta is nil when there is none.
func readKeyFile(p string) (data []byte, meta *fileMeta, err error) {
	dir, name, err := openParentDir(p)
	if err != nil {
		return nil, nil, err
	}
	defer unix.Close(dir)
	fd, m, err := openFileAt(dir, name, p, unix.O_RDONLY)
	if errors.Is(err, errNoEntry) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	defer unix.Close(fd)
	data, err = readFD(fd)
	return data, &m, because("read "+p, err)
}

// replaceKeyFile puts a file in place in one step, so that sshd finds either the previous or the new one whole.
func replaceKeyFile(p string, content []byte, meta fileMeta) error {
	dir, name, err := openParentDir(p)
	if err != nil {
		return err
	}
	defer unix.Close(dir)
	tmp := "." + name + ".qhost"
	if err := unix.Unlinkat(dir, tmp, 0); err != nil && !errors.Is(err, unix.ENOENT) {
		return because("remove what is left of "+tmp, err)
	}
	if err := writeNewFile(dir, tmp, content, meta, systemFileOps); err != nil {
		_ = unix.Unlinkat(dir, tmp, 0)
		return err
	}
	if err := unix.Renameat(dir, tmp, dir, name); err != nil {
		_ = unix.Unlinkat(dir, tmp, 0)
		return because("replace "+p, err)
	}
	return unix.Fsync(dir)
}

// placeKeyFile is replaceKeyFile for a file of SSH, which also gets the SELinux label of its place.
func placeKeyFile(ctx context.Context, p string, content []byte, meta fileMeta) error {
	label, err := restoreLabels.PlaceLabel(p)
	if err != nil {
		return err
	}
	if err := replaceKeyFile(p, content, meta); err != nil {
		return err
	}
	return restoreLabels.SettleTree(ctx, p, label)
}

// hereKey is the key of a type on this server.
type hereKey struct {
	private, public *fileMeta
	fingerprint     string
}

func readHereKey(typ string) (hereKey, error) {
	var k hereKey
	data, private, err := readKeyFile(hostKeyPath(typ))
	if err != nil {
		return k, err
	}
	_, public, err := readKeyFile(hostKeyPath(typ) + ".pub")
	if err != nil {
		return k, err
	}
	return hereKey{private: private, public: public, fingerprint: fingerprintIn(data)}, nil
}

// oldHostKeys is what the keys of an old server mean here: take are those to take over, same says that this server has
// each usable one already, and notes name the others.
type oldHostKeys struct {
	take  []hostKey
	same  bool
	notes []string
}

// compareHostKeys checks the key files of a snapshot against those that the SSH server here uses, named by used.
func compareHostKeys(files map[string][]byte, used []string) (oldHostKeys, error) {
	var out oldHostKeys
	here := map[string]hereKey{}
	var model hereKey // the owner and permissions of a type this server has no key of
	for _, t := range hostKeyTypes {
		k, err := readHereKey(t.name)
		if err != nil {
			return out, err
		}
		if here[t.name] = k; model.private == nil && k.private != nil && k.public != nil {
			model = k
		}
	}
	for _, t := range hostKeyTypes {
		private, ok := files[hostKeyName(t.name)]
		if !ok {
			if here[t.name].private != nil {
				out.notes = append(out.notes, strings.ToUpper(t.name)+": the old server had none, the one of this server stays")
			}
			continue
		}
		k, err := readHostKey(t.name, t.is, private, files[hostKeyName(t.name)+".pub"])
		switch h := here[t.name]; {
		case err != nil:
			out.notes = append(out.notes, strings.ToUpper(t.name)+" is left out: "+err.Error())
		case !slices.Contains(used, path.Join(sshDir, hostKeyName(t.name))):
			out.notes = append(out.notes, strings.ToUpper(t.name)+" is left out: SSH of this server does not use a key of this type")
		case h.fingerprint == k.fingerprint:
			out.same = true
		case !k.fits(h, model):
			out.notes = append(out.notes, strings.ToUpper(t.name)+" is left out: this server has no SSH key whose permissions it could get")
		default:
			out.take = append(out.take, k)
			out.notes = append(out.notes, k.instead(h))
		}
	}
	return out, nil
}

// fits gives the key the owner and permissions of the one here, or of another type.
func (k *hostKey) fits(here, model hereKey) bool {
	private, public := here.private, here.public
	if private == nil {
		private = model.private
	}
	if public == nil {
		public = model.public
	}
	if private == nil || public == nil {
		return false
	}
	k.PrivateMeta, k.PublicMeta = *private, *public
	return true
}

func (k hostKey) instead(h hereKey) string {
	switch {
	case h.private == nil:
		return k.String() + " is added"
	case h.fingerprint == "":
		return k.String() + " replaces a key that cannot be read"
	}
	return k.String() + " replaces " + h.fingerprint
}
