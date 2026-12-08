//go:build e2efakes

package main

import (
	"errors"
	"net/http"
)

// runFiles serves the folder named by the argument over HTTPS with the shared test certificate. The section docker
// runs it on the simulated host without Docker, where download.docker.com points to the host itself, so that the
// recipe finds the package source of Docker without the internet.
func runFiles(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: fakes files <folder>")
	}
	return serveTLS(":443", http.FileServer(http.Dir(args[0])))
}
