package pkgmgr

import (
	"context"
	"io/fs"
	"strings"
)

// verifyRpm needs no look ahead: rpm reads nothing but files. The scripts and dependencies of the packages say nothing about
// their files, and a script of a package would run as root.
func verifyRpm(ctx context.Context, env Env, run VerifyTool, canon func(string) string) (verified, error) {
	var v verified
	out, _, err := verifyOutput(ctx, run, "rpm", "-qa", "--queryformat", rpmFiles)
	if err != nil {
		return v, err
	}
	eachLine(out, func(line []byte) {
		f := strings.SplitN(string(line), "\t", 3)
		if len(f) != 3 || !hexSum.MatchString(f[1]) {
			return
		}
		at := canon(f[2])
		if !mayBeProgram(at) {
			return
		}
		if info, err := fs.Lstat(env.FS, strings.TrimPrefix(at, "/")); namedProgram(at) || err == nil && isProgram(at, info.Mode()) {
			v.compared++
		}
	})
	// Without a database rpm names no package and ends well.
	if v.compared == 0 {
		return v, &DatabaseError{"no package has a checksum of a program"}
	}
	out, v.warning, err = verifyOutput(ctx, run, "rpm", "-Va", "--nodeps", "--noscripts")
	v.suspects = readSuspects(out)
	return v, err
}
