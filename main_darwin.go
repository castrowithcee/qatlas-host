//go:build darwin

package main

import (
	"os"

	"github.com/castrowithcee/qatlas-host/internal/controlcli"
	"github.com/castrowithcee/qatlas-host/internal/stationtui"
)

// version is set at build time with -ldflags "-X main.version=<v>", the way the version of the program of a host is set; the
// program for macOS holds the commands and the interface of a control station only.
var version = "dev"

func main() {
	os.Exit(controlcli.Run(os.Args[1:], os.Stdout, os.Stderr, version, func(in, out *os.File) error { return stationtui.Open(in, out, version) }))
}
