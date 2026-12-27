package userinstall

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/selfupdate"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/release"
)

// migrateCommand is what the kit runs in the newly installed program after every install.
const migrateCommand = "migrate"

// maxDocumentBytes bounds one manpage or document of an archive.
const maxDocumentBytes = 8 << 20

var pagePattern = regexp.MustCompile(`^qhost(-[a-z0-9]+)*\.1$`)

const updateLong = "update replaces the program of this user installation with that of a signed release, together with the manpages\n" +
	"and documents below the same prefix. It needs no root and restarts nothing. Without an argument it installs the newest\n" +
	"stable release if that is newer than the running version; with a version such as v1.2.3 it installs exactly that\n" +
	"release. Updating never installs an older release.\n" +
	"The signature over the release's checksums.txt is verified against the release key built into qhost, then the\n" +
	"archive's SHA-256 checksum; any failure leaves the installation unchanged.\n" +
	"It first shows on standard error what it would replace; without --confirm it stops there with exit code 2 and changes\n" +
	"nothing. With --confirm it asks for confirmation on a terminal, and --yes answers the question."

func newUpdateCommand(program *cobracli.Program, env Env) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "update [version]",
		Short: "Update qhost to the latest stable release or to a given newer one",
		Long:  updateLong,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 1 {
				return clitext.UsageFailure("update takes at most one argument, the release version", "Run 'qhost update [version]'.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			tag := ""
			if len(args) == 1 {
				tag = args[0]
			}
			return env.update(c, program, gate, tag)
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Question: true, Change: true})
	cmd.AddCommand(&cobra.Command{
		Use:    migrateCommand + " [version]",
		Short:  "Run after an update; a user installation has nothing to migrate",
		Hidden: true,
		Args:   cobra.MaximumNArgs(1),
		RunE:   func(*cobra.Command, []string) error { return nil },
	}, &cobra.Command{
		Use:   "status",
		Short: "Show the installed version, the latest stable release and whether an update is available",
		Long: "status asks the release server for the newest stable release and compares it with the running\n" +
			"version. It changes nothing.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			res, err := env.client().Check(c.Context())
			if err != nil {
				return Failure(err)
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
				{Name: "installed", Value: res.Current},
				{Name: "latest", Value: res.Latest},
				{Name: "update_available", Value: res.UpdateAvailable},
			}})
		},
	})
	return cmd
}

func (e Env) client() *selfupdate.Client {
	return &selfupdate.Client{
		RepositoryAPI:  strings.TrimRight(e.APIURL, "/"),
		CurrentVersion: e.Version,
		MinimumVersion: MinimumVersion,
		ArchiveName: func(v string) string {
			if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
				return ""
			}
			return fmt.Sprintf("%s_%s_%s_%s.tar.gz", name, v, runtime.GOOS, runtime.GOARCH)
		},
		UserAgent:      name + "/" + e.Version,
		Namespace:      release.Namespace,
		SignatureAsset: release.SignatureAsset,
		TrustedKeys:    e.Keys(),
		ProgramName:    name,
		TransitionArgs: []string{"update", migrateCommand},
	}
}

// Failure is a failed update or release lookup; the message says whether the installation changed.
func Failure(err error) error {
	message := "update: " + err.Error()
	if errors.Is(err, selfupdate.ErrDevelopmentBuild) {
		message = "update: self-update is unavailable in a development build; install a tagged release first"
	}
	return &cli.Failure{Code: output.CodeRuntime, Message: message, Cause: err,
		NextStep: "Read the message: the installation is unchanged unless it says otherwise. Fix the cause, then run the command again."}
}

// Resolve finds the release that an update to tag installs, the newest one for an empty tag. It reports false when
// there is nothing to install because the running version current is that release.
func Resolve(ctx context.Context, updater *selfupdate.Client, current, tag string) (selfupdate.Target, bool, error) {
	var none selfupdate.Target
	if tag == "" {
		check, err := updater.Check(ctx)
		if err != nil {
			return none, false, Failure(err)
		}
		if !check.UpdateAvailable {
			return none, false, nil
		}
		tag = check.Latest
	}
	target, err := updater.Target(ctx, tag)
	if err != nil {
		var te *selfupdate.TargetError
		if errors.As(err, &te) {
			return none, false, clitext.UsageFailure(err.Error(), "Run 'qhost update status' to see the latest stable release.")
		}
		return none, false, Failure(err)
	}
	if target.Current {
		return none, false, nil
	}
	if target.Older {
		return none, false, clitext.UsageFailure("release "+target.Version+" is older than the running version "+current+"; update never installs an older release",
			"Run 'qhost update status' to see the latest stable release.")
	}
	return target, true, nil
}

func (e Env) update(c *cobra.Command, program *cobracli.Program, gate *cobracli.Gate, tag string) error {
	i, err := e.installation()
	if err != nil {
		return err
	}
	replaced := fmt.Sprintf("These are replaced:\n  %s\n  the qhost manpages in %s\n  the documents in %s\n", i.Program(), i.manDir(), i.docDir())
	// Where nobody can say yes, the plan is shown and the request fails before the release server is asked.
	yes := clitext.ConsentOf(program, gate)
	if !yes.Given() && !yes.Asks() {
		to := "the newest stable release"
		if tag != "" {
			to = "release " + tag
		}
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "Update qhost from %s to %s. The release server is asked, and the version checked, only with --confirm.\n%s", e.Version, to, replaced)
		return yes.Ask("")
	}
	updater := e.client()
	updater.Executable = i.Program()
	updater.TransitionStderr = c.ErrOrStderr()
	if updater.ArchiveName("v0.0.0") == "" {
		return Failure(fmt.Errorf("no release is published for architecture %s", runtime.GOARCH))
	}
	target, found, err := Resolve(c.Context(), updater, e.Version, tag)
	if err != nil {
		return err
	}
	if !found {
		return emitUpdate(c, program, e.Version, e.Version, false)
	}
	question := fmt.Sprintf("Update qhost from %s to %s.", e.Version, target.Version)
	if !yes.Given() {
		question = fmt.Sprintf("Update qhost from %s to %s now?", e.Version, target.Version)
	}
	show := func() error {
		_, err := fmt.Fprintf(c.ErrOrStderr(), "qhost %s is updated to %s.\n%s", e.Version, target.Version, replaced)
		return err
	}
	check := StillInstalled(i.Program())
	return yes.Change(c.ErrOrStderr(), question, show, func() error {
		if err := check(); !yes.Given() && err != nil {
			return err
		}
		return install(c, program, updater, target, i)
	})
}

// StillInstalled remembers the program at exe. The check it returns fails once another one is there, such as a newer release
// that was installed while a person had the question open.
func StillInstalled(exe string) func() error {
	before, err := os.Lstat(exe)
	return func() error {
		if now, nowErr := os.Lstat(exe); err == nil && nowErr == nil && os.SameFile(before, now) && before.ModTime().Equal(now.ModTime()) {
			return nil
		}
		return Failure(errors.New("the installed program changed while you were asked; nothing was changed by this update"))
	}
}

func install(c *cobra.Command, program *cobracli.Program, updater *selfupdate.Client, target selfupdate.Target, i Install) error {
	ctx, stderr := c.Context(), c.ErrOrStderr()
	prepared, err := updater.Prepare(ctx, target)
	if err != nil {
		return Failure(err)
	}
	result, err := updater.InstallPrepared(ctx, prepared)
	var transition *selfupdate.TransitionError
	switch {
	case errors.As(err, &transition) && !transition.Reverted && result.Updated:
		_, _ = fmt.Fprintf(stderr, "warning: the new program did not run its step after the update: %v\n", transition.Err)
	case err != nil:
		return Failure(err)
	}
	if err := replaceDocuments(i, prepared.Archive()); err != nil {
		_, _ = fmt.Fprintf(stderr, "warning: the program is updated, but not every manpage and document: %v\n", err)
	}
	return emitUpdate(c, program, result.Current, result.Latest, true)
}

// replaceDocuments writes the manpages and documents of the verified archive below the prefix.
func replaceDocuments(i Install, archive []byte) error {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return err
	}
	defer gz.Close()
	for r := tar.NewReader(gz); ; {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		dir, base := path.Split(strings.TrimPrefix(h.Name, "./"))
		var into string
		switch {
		case h.Typeflag != tar.TypeReg:
			continue
		case dir == "share/man/man1/" && pagePattern.MatchString(base):
			into = i.manDir()
		case dir == "share/doc/"+name+"/" && base != "." && base != "..":
			into = i.docDir()
		default:
			continue
		}
		body, err := io.ReadAll(io.LimitReader(r, maxDocumentBytes+1))
		if err != nil {
			return err
		}
		if len(body) > maxDocumentBytes {
			return fmt.Errorf("%s is too large", h.Name)
		}
		if err := writeFile(filepath.Join(into, base), body, 0o644); err != nil {
			return err
		}
	}
}

// writeFile replaces the file at target in one step.
func writeFile(target string, body []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(target), ".qhost-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.Write(body)
	if err == nil {
		err = f.Chmod(mode)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), target)
}

func emitUpdate(c *cobra.Command, program *cobracli.Program, previous, current string, updated bool) error {
	return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
		{Name: "previous", Value: previous},
		{Name: "version", Value: current},
		{Name: "updated", Value: updated},
	}})
}
