package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/doctor"
	"github.com/castrowithcee/qatlas-host/internal/hostservice"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// doctorEnv is what the checks of 'qhost doctor' read; tests replace it.
var doctorEnv = func(secrets *redact.Redactor) doctor.Env {
	list := make([]doctor.Transition, len(transitions))
	for i, t := range transitions {
		list[i] = doctor.Transition{Name: t.name, Done: t.done}
	}
	env := doctor.Env{
		Root: selfUpdate.root, IsRoot: func() bool { return selfUpdate.euid() == 0 },
		Transitions: list, Redactor: secrets,
		Services: []doctor.Service{{Name: "host", Version: hostServiceVersion}},
	}
	env.InstalledVersion = func(ctx context.Context) (string, error) {
		out, err := exec.CommandContext(ctx, filepath.Join(env.Root, doctor.ProgramPath), "version", "--output", "json").Output()
		if err != nil {
			return "", err
		}
		var v struct{ Version string }
		if err := json.Unmarshal(out, &v); err != nil || v.Version == "" {
			return "", errors.New("the program gave no version")
		}
		return v.Version, nil
	}
	return env
}

// hostServiceVersion asks the host service for its version; a service that does not run has none.
func hostServiceVersion(ctx context.Context) (string, error) {
	var st hostservice.StatusResult
	err := call(ctx, hostEndpoint(), control.StatusCommand, nil, &st)
	if errors.Is(err, client.ErrNotRunning) {
		return "", nil
	}
	return st.Version, err
}

// doctorResult runs every check and returns the report; a finding of the severity error is not an error here.
func doctorResult(ctx context.Context, secrets *redact.Redactor) (output.Result, error) {
	reg, err := doctor.New(doctorEnv(secrets))
	if err != nil {
		return nil, err
	}
	report, err := reg.Run(ctx)
	if err != nil {
		return nil, err
	}
	return report.Result(), nil
}

func init() {
	tools.Register("host.doctor", func(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
		r, err := doctorResult(ctx, nil)
		return encodeResult(r, err)
	})
}

func newDoctorCommand(program *cobracli.Program, secrets *redact.Redactor) (*cobra.Command, error) {
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check the host and the qhost services and name the cause and the next step of each finding",
		Long: "doctor checks the host without asking a service that may not run: it reads files and asks systemd. It reports\n" +
			"each finding with its severity (ok, info, warning, error or unchecked), what was examined, the cause and the\n" +
			"next step, as a table or with --output json. It changes nothing.\n\n" +
			"The checks, in this order:\n" +
			"  host service   the unit is installed, equal to the one of this release, valid and not hidden by a complete\n" +
			"                 unit under /etc/systemd/system; systemd reports the service active; /run/qhost belongs to\n" +
			"                 qhost:qhost with mode 0750; /var/lib/qhost belongs to qhost with mode 0700; the hash chain\n" +
			"                 of the action log is intact, as 'qhost audit verify' checks it\n" +
			"  transitions    every step of this release that the host does not have yet is an error; the next step is\n" +
			"                 'sudo qhost update migrate'\n" +
			"  program        /usr/local/bin/qhost exists; the running services run its version; no service runs a program\n" +
			"                 file that was replaced after its start\n\n" +
			"A check whose prerequisite has a finding that is not ok is not run and shows as unchecked with the reason.\n\n" +
			"Without sudo an administrator in the group qhost sees everything that is readable. A check that needs root\n" +
			"(the action log and the transitions) shows as unchecked with the hint to run 'sudo qhost doctor'; so does a\n" +
			"service process that only root can inspect.\n\n" +
			"Exit codes: 0 when no finding has the severity error, also with warnings and unchecked checks; 3 when at\n" +
			"least one has; 1 when the command itself fails; 2 for a wrong use. The report is on standard output, so a\n" +
			"script reads the severity column. This release repairs nothing, so --fix finds nothing to do.",
	}
	env := doctorEnv(secrets)
	reg, err := doctor.New(env)
	if err != nil {
		return nil, err
	}
	if err := kit.Attach(cmd, program, reg, kit.CommandOptions{}); err != nil {
		return nil, err
	}
	// Not offered yet: no check carries a repair.
	if err := cmd.Flags().MarkHidden("fix"); err != nil {
		return nil, err
	}
	return cmd, nil
}
