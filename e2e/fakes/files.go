//go:build e2efakes

package main

import (
	"errors"
	"net/http"
)

// runFiles serves the folder named by the argument over HTTPS with the shared test certificate. The sections docker
// and crowdsec run it on a simulated host where the names of a package source point to the host itself, so that a
// recipe finds what it downloads without the internet.
func runFiles(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: fakes files <folder>")
	}
	return serveTLS(":443", http.FileServer(http.Dir(args[0])))
}
