package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

const defaultRepo = "castrowithcee/qatlas-host"

func main() {
	if err := run(os.Args[1:]); err != nil {
		// Newlines would end the annotation early.
		fmt.Printf("::error::%s\n", strings.NewReplacer("\r", " ", "\n", " ").Replace(err.Error()))
		reason := reasonUnreadable
		if r, ok := errors.AsType[*refusal](err); ok {
			reason = r.reason
		}
		if werr := writeOutput("reason", reason); werr != nil {
			fmt.Printf("::error::%s\n", werr)
		}
		os.Exit(1)
	}
}

// writeOutput appends key=value to the file named by GITHUB_OUTPUT, if there is one.
func writeOutput(key, value string) error {
	out := os.Getenv("GITHUB_OUTPUT")
	if out == "" {
		return nil
	}
	f, err := os.OpenFile(out, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(f, "%s=%s\n", key, value); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func run(args []string) error {
	usage := errors.New("usage: releasegate verify | record scenario|acceptance | attest [commit]")
	if len(args) == 0 {
		return usage
	}
	base := strings.TrimRight(envOr("GITHUB_API_URL", "https://api.github.com"), "/")
	switch args[0] {
	case "verify":
		return runVerify(base)
	case "record":
		if len(args) != 2 {
			return usage
		}
		return record(".", args[1])
	case "attest":
		token := os.Getenv("QHOST_STATUS_TOKEN")
		if token == "" {
			return errors.New("QHOST_STATUS_TOKEN must be set to a token that may write commit statuses")
		}
		commit := "HEAD"
		if len(args) > 1 {
			commit = args[1]
		}
		return attest(".", commit, newClient(base, envOr("QHOST_REPOSITORY", defaultRepo), token), true)
	}
	return usage
}

func runVerify(base string) error {
	version, ref, sha := os.Getenv("VERSION"), os.Getenv("GITHUB_REF"), os.Getenv("GITHUB_SHA")
	repo, token := os.Getenv("GITHUB_REPOSITORY"), os.Getenv("GITHUB_TOKEN")
	if repo == "" || token == "" || sha == "" {
		return errors.New("GITHUB_REPOSITORY, GITHUB_TOKEN and GITHUB_SHA must be set")
	}
	api := newClient(base, repo, token)
	err := verify(version, ref, lookups{
		tagExists: func() (bool, error) { return api.tagExists(version) },
		checks:    func() ([]checkRun, error) { return api.checkRuns(sha) },
		statuses:  func() ([]commitStatus, error) { return api.statuses(sha) },
		tree: func() (string, error) {
			tree, known, err := api.commitTree(sha)
			if err == nil && !known {
				err = errors.New("commit not found")
			}
			return tree, err
		},
	})
	if err != nil {
		return err
	}
	fmt.Printf("%s may be tagged on %s: CI and the final check succeeded\n", version, sha)
	if err := writeOutput("commit", sha); err != nil {
		return err
	}
	return writeOutput("version", version)
}
