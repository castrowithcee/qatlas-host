package doctor

import (
	"context"
	"path"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
)

// Run runs every check of reg and leaves out of the report the findings of the checks that skip names. An entry
// is the ID of a check, a pattern of path.Match over check IDs such as "instance-*-active", or the name of an area.
// A skipped check still runs, since later checks may require it; only its findings are dropped, so a caller that
// must not judge the running services asks this way, never for a repair.
func Run(ctx context.Context, reg *kit.Registry, skip ...string) (kit.Report, error) {
	report, err := reg.Run(ctx)
	if err != nil || len(skip) == 0 {
		return report, err
	}
	kept := report.Findings[:0]
	for _, f := range report.Findings {
		if !skipped(f, skip) {
			kept = append(kept, f)
		}
	}
	report.Findings = kept
	return report, nil
}

func skipped(f kit.Finding, skip []string) bool {
	for _, s := range skip {
		if ok, _ := path.Match(s, f.Check); ok || s == f.Area {
			return true
		}
	}
	return false
}
