// Package buildinfo holds what a release build writes into the programs of qhost. It builds for every system.
package buildinfo

// Version is set at build time with -ldflags "-X github.com/castrowithcee/qatlas-host/internal/buildinfo.Version=<v>",
// the one variable of the release build for the program of a host and that of macOS.
var Version = "dev"
