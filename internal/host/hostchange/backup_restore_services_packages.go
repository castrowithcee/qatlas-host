package hostchange

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"path"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// What the packages of this server say about a file of /etc.

// packageFiles returns the digests that the package owning p gave its files; ok is false when none owns it. Debian
// gives them only for configuration files.
func packageFiles(ctx context.Context, p string) (digests map[string]string, ok bool) {
	env := restoreEnv()
	digests = map[string]string{}
	if pkgmgr.BackendName(env) == "dnf" {
		out, err := env.Run(ctx, "rpm", "-qf", "--queryformat", `[%{FILENAMES}\t%{FILEDIGESTS}\n]`, p)
		if err != nil {
			return nil, false
		}
		for _, line := range strings.Split(string(out), "\n") {
			if name, sum, found := strings.Cut(line, "\t"); found {
				digests[name] = sum
			}
		}
		return digests, true
	}
	out, err := env.Run(ctx, "dpkg-query", "-S", p)
	if err != nil {
		return nil, false
	}
	// "name[:arch][, name]...: path"; the first package is enough.
	first, _, _ := strings.Cut(string(out), "\n")
	i := strings.LastIndex(first, ": ")
	if i < 0 || strings.HasPrefix(first, "diversion ") {
		return nil, false
	}
	name, _, _ := strings.Cut(first[:i], ",")
	conf, err := env.Run(ctx, "dpkg-query", "-W", "-f=${Conffiles}\n", name)
	if err != nil {
		return digests, true
	}
	for _, line := range strings.Split(string(conf), "\n") {
		if f := strings.Fields(line); len(f) >= 2 {
			digests[f[0]] = f[1]
		}
	}
	return digests, true
}

func packageOwns(ctx context.Context, p string) bool {
	_, ok := packageFiles(ctx, p)
	return ok
}

// packagePristine reports a file here that is still as its package made it.
// shortcut: a file that the old server never changed, but has from an older version of the package, replaces the new
// one; compare the package version of the old server when that shows up.
func packagePristine(ctx context.Context, p string) bool {
	digests, ok := packageFiles(ctx, p)
	if !ok {
		return false
	}
	data, ok := hostFile(path.Clean(p))
	if !ok {
		return false
	}
	switch want := digests[p]; len(want) {
	case md5.Size * 2:
		sum := md5.Sum(data)
		return hex.EncodeToString(sum[:]) == want
	case sha256.Size * 2:
		sum := sha256.Sum256(data)
		return hex.EncodeToString(sum[:]) == want
	}
	return false
}
