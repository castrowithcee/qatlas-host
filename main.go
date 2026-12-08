package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/admins"
	"github.com/castrowithcee/qatlas-host/internal/cli"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/credhelper"
	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

func main() {
	if filepath.Base(os.Args[0]) == credhelper.Name {
		os.Exit(credhelper.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Getenv))
	}
	admins.AdminGroup = hostadmin.UseSystemAdminGroup()
	args := os.Args[1:]
	// Called by the name of the login shell of the control stations, qhost runs the forced command of a station
	// and nothing else; sshd gives that shell '-c' and the command, also with a leading '-' in the name.
	if strings.TrimPrefix(filepath.Base(os.Args[0]), "-") == control.StationShellName {
		id, ok := control.StationShellID(args)
		if !ok {
			_, _ = fmt.Fprintln(os.Stderr, "this account runs the forced command of a control station only")
			os.Exit(1)
		}
		args = []string{"control", "serve", id}
	}
	os.Exit(cli.Run(args, os.Stdout, os.Stderr))
}
