package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/doctor"
)

// doctorSkipRunning are the checks of the version and of the running services. Before the services restart they
// still see the old state, so the run at the end of 'update migrate' leaves them out.
var doctorSkipRunning = []string{"binary-version", "binary-replaced*", "host-state", "deploy-active", "instance-*-active", "hook-active"}

// doctorRun runs the doctor read-only without the checks in skip; tests replace it.
var doctorRun = func(ctx context.Context, skip ...string) (kit.Report, error) {
	reg, err := doctor.New(doctorEnv(nil))
	if err != nil {
		return kit.Report{}, err
	}
	return doctor.Run(ctx, reg, skip...)
}

// warnAfterUpdate runs the doctor read-only without the checks in skip and warns on stderr when it finds an error,
// with the next step. It repairs nothing and never fails the update, also when the doctor itself fails.
func warnAfterUpdate(ctx context.Context, stderr io.Writer, skip ...string) {
	report, err := doctorRun(ctx, skip...)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "warning: the doctor could not check the host after the update: %v\nRun 'sudo qhost doctor' to check it.\n", err)
		return
	}
	var errs []string
	repair := false
	for _, f := range report.Findings {
		if f.Severity == kit.SeverityError {
			errs = append(errs, f.ID)
			repair = repair || f.Repair != nil
		}
	}
	if len(errs) == 0 {
		return
	}
	next := "Run 'sudo qhost doctor' for the causes"
	if repair {
		next += ", then 'sudo qhost doctor --fix' to repair what it can"
	}
	_, _ = fmt.Fprintf(stderr, "warning: the doctor found problems on the host after the update (%s).\n%s.\n", strings.Join(errs, ", "), next)
}
