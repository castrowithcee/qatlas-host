package pkgmgr

import (
	"context"
	"strings"
)

// rpmFiles prints "package TAB checksum TAB path" for every file of every package. "rpm -qf" fails as soon as one path
// has no package and does not say which line belongs to which path.
const rpmFiles = `[%{=NAME}\t%{FILEDIGESTS}\t%{FILENAMES}\n]`

func rpmOwners(ctx context.Context, env Env, want map[string]bool, canon func(string) string) (map[string]FileOwner, error) {
	raw, err := env.Run(ctx, "rpm", "-qa", "--queryformat", rpmFiles)
	if err != nil {
		return nil, err
	}
	out := map[string]FileOwner{}
	eachLine(raw, func(line []byte) {
		f := strings.SplitN(string(line), "\t", 3)
		if len(f) != 3 || !want[canon(f[2])] || !rpmPackageName.MatchString(f[0]) {
			return
		}
		if _, ok := out[canon(f[2])]; ok {
			return // packages that share a file bring the same content
		}
		o := FileOwner{Package: f[0]}
		o.setSum(f[1])
		out[canon(f[2])] = o
	})
	return out, nil
}
