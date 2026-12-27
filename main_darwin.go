//go:build darwin

package main

import (
	"os"

	"github.com/castrowithcee/qatlas-host/internal/buildinfo"
	"github.com/castrowithcee/qatlas-host/internal/controlcli"
	"github.com/castrowithcee/qatlas-host/internal/stationtui"
)

// The program for macOS holds the commands and the interface of a control station only.
func main() {
	version := buildinfo.Version
	os.Exit(controlcli.Run(os.Args[1:], os.Stdout, os.Stderr, version, func(in, out *os.File) error { return stationtui.Open(in, out, version) }))
}
