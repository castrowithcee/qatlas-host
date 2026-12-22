package sshdinfo

import (
	"io"
	"os"
	"syscall"

	"golang.org/x/crypto/ssh"
	"golang.org/x/sys/unix"
)

// maxKeyFile bounds a public host key file.
const maxKeyFile = 16 << 10

// HostKeys returns the SHA256 fingerprints of the public host keys the output of 'sshd -T' names, by which a control
// station knows this host. A file that owner does not own or that others can write is skipped.
func HostKeys(out []byte, owner uint32) []string {
	_, files := Parse(out)
	return fingerprints(files, owner)
}

// UsualHostKeys is HostKeys for the files the SSH server has without a word of its configuration about them.
func UsualHostKeys(owner uint32) []string { return fingerprints(usualKeyFiles, owner) }

var usualKeyFiles = []string{"/etc/ssh/ssh_host_ed25519_key", "/etc/ssh/ssh_host_ecdsa_key", "/etc/ssh/ssh_host_rsa_key"}

func fingerprints(files []string, owner uint32) []string {
	var found []string
	for _, f := range files {
		if pub := readKey(f+".pub", owner); pub != nil {
			found = append(found, ssh.FingerprintSHA256(pub))
		}
	}
	return found
}

func readKey(path string, owner uint32) ssh.PublicKey {
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o022 != 0 {
		return nil
	}
	if st, ok := info.Sys().(*syscall.Stat_t); !ok || st.Uid != owner {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(f, maxKeyFile))
	if err != nil {
		return nil
	}
	pub, _, _, _, err := ssh.ParseAuthorizedKey(data)
	if err != nil {
		return nil
	}
	return pub
}
