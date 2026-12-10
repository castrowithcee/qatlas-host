package pkgmgr

import (
	"bufio"
	"bytes"
	"io/fs"
	"regexp"
	"strings"
)

var majorWord = regexp.MustCompile(`^[0-9]{1,3}`)

// RHELFacts returns which of rhel, rocky or almalinux the host is, as /etc/os-release names it, and the major
// version of its release. Either is empty when the host is another system or does not say.
func RHELFacts(fsys fs.FS) (distro, major string) {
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
	switch kv["ID"] {
	case "rhel", "rocky", "almalinux":
		return kv["ID"], majorWord.FindString(kv["VERSION_ID"])
	}
	return "", ""
}
