package pkgmgr

import (
	"bufio"
	"bytes"
	"io/fs"
	"regexp"
	"slices"
	"strings"
)

var codenameWord = regexp.MustCompile(`^[a-z][a-z0-9]*$`)

// DistroFacts returns which of debian or ubuntu the host is (a derivative counts as the one it is built on) and
// the release codename of that distribution, as /etc/os-release names them. Either is empty when the host does
// not say, so a caller that needs them refuses instead of guessing.
func DistroFacts(fsys fs.FS) (distro, codename string) {
	data, err := fs.ReadFile(fsys, "etc/os-release")
	if err != nil {
		return "", ""
	}
	kv := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		if k, v, ok := strings.Cut(sc.Text(), "="); ok {
			kv[k] = strings.ToLower(strings.Trim(v, `"'`))
		}
	}
	family := []string{"debian", "ubuntu"}
	for _, w := range append([]string{kv["ID"]}, strings.Fields(kv["ID_LIKE"])...) {
		if slices.Contains(family, w) {
			distro = w
			break
		}
	}
	codename = kv["VERSION_CODENAME"]
	if distro == "ubuntu" && kv["UBUNTU_CODENAME"] != "" {
		codename = kv["UBUNTU_CODENAME"]
	}
	if distro == "" || !codenameWord.MatchString(codename) {
		return "", ""
	}
	return distro, codename
}
