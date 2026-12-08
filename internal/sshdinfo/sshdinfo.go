// Package sshdinfo reads what a pairing token needs of the SSH server of this host: the port it listens on and one
// of its host keys with the SHA256 fingerprint. It reads the effective configuration with 'sshd -T', which needs
// root, and the public half of the host key from the file the configuration names.
package sshdinfo

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strconv"
	"strings"

	"golang.org/x/crypto/ssh"
)

// Info is the SSH server of the host as a station connects to it.
type Info struct {
	Port        int
	KeyType     string
	Fingerprint string
}

// Config runs 'sshd -T' and returns its output.
func Config(ctx context.Context) ([]byte, error) {
	path, err := exec.LookPath("sshd")
	if err != nil {
		path = "/usr/sbin/sshd"
	}
	out, err := exec.CommandContext(ctx, path, "-T").Output()
	if err != nil {
		return nil, errors.New("the SSH server configuration cannot be read with 'sshd -T'")
	}
	return out, nil
}

// Parse reads the output of 'sshd -T': the first port and the host key files in the order given.
func Parse(out []byte) (port int, keyFiles []string) {
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		key, value, _ := strings.Cut(sc.Text(), " ")
		switch key {
		case "port":
			if p, err := strconv.Atoi(value); err == nil && port == 0 && p > 0 && p < 65536 {
				port = p
			}
		case "hostkey":
			keyFiles = append(keyFiles, value)
		}
	}
	return port, keyFiles
}

// Read returns the port and host key described by the output of 'sshd -T'. The ed25519 key is preferred; read
// returns the content of a file, and a key file without readable public half is skipped.
func Read(out []byte, read func(path string) ([]byte, error)) (Info, error) {
	port, files := Parse(out)
	if port == 0 {
		return Info{}, errors.New("the SSH server configuration names no port")
	}
	var found *Info
	for _, f := range files {
		data, err := read(f + ".pub")
		if err != nil {
			continue
		}
		pub, _, _, _, err := ssh.ParseAuthorizedKey(data)
		if err != nil {
			continue
		}
		info := Info{Port: port, KeyType: pub.Type(), Fingerprint: ssh.FingerprintSHA256(pub)}
		if info.KeyType == ssh.KeyAlgoED25519 {
			return info, nil
		}
		if found == nil {
			found = &info
		}
	}
	if found == nil {
		return Info{}, errors.New("no public host key of the SSH server can be read")
	}
	return *found, nil
}
