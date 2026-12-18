package controlcli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// fakeBackend answers from canned results and records what it was asked as the command and its arguments in JSON.
type fakeBackend struct {
	own      bool
	answers  map[string]any
	failures map[string]error
	asked    *[]string
	// allowed is what Allow returns; opened and closed count the calls.
	allowed error
	opened  *int
	closed  *int
}

func newFake(own bool, answers map[string]any) fakeBackend {
	return fakeBackend{own: own, answers: answers, failures: map[string]error{}, asked: new([]string), opened: new(int), closed: new(int)}
}

func (f fakeBackend) Run(_ context.Context, _ time.Duration, command string, args, result any) error {
	raw, err := json.Marshal(args)
	if err != nil {
		return err
	}
	*f.asked = append(*f.asked, command+" "+string(raw))
	if err := f.failures[command]; err != nil {
		return err
	}
	if answer, ok := f.answers[command]; ok && result != nil {
		raw, _ := json.Marshal(answer)
		return json.Unmarshal(raw, result)
	}
	return nil
}

func (f fakeBackend) Failure(err error) error {
	return &cli.Failure{Code: output.CodeRuntime, Message: "backend: " + err.Error(), Cause: err}
}
func (f fakeBackend) Allow(string, bool) error         { return f.allowed }
func (f fakeBackend) Own() bool                        { return f.own }
func (f fakeBackend) Open(context.Context, bool) error { *f.opened++; return nil }
func (f fakeBackend) Close()                           { *f.closed++ }
func (f fakeBackend) last() string                     { return (*f.asked)[len(*f.asked)-1] }

// terminalOf is a terminal that types the values in turn, or none without any.
func terminalOf(typed ...string) Terminal {
	return Terminal{
		Secret: func(string) (string, error) {
			if len(typed) == 0 {
				return "", errors.New("no terminal")
			}
			v := typed[0]
			typed = typed[1:]
			return v, nil
		},
		Stdin:       func() io.Reader { return strings.NewReader("") },
		IsTerminal:  func(*os.File) bool { return false },
		Controlling: func() bool { return true },
	}
}

// runControl runs 'control <args>' with the commands of this package on backend b and returns the exit code and what it wrote.
func runControl(t *testing.T, b Backend, term Terminal, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	root := &cobra.Command{Use: "qhost"}
	secrets := &redact.Redactor{}
	program, err := cobracli.New(root, cobracli.Options{Version: "test", Redactor: secrets})
	if err != nil {
		t.Fatal(err)
	}
	group := &cobra.Command{Use: "control"}
	group.AddCommand(Commands(program, Env{Choose: func(*cobra.Command, string) (Backend, error) { return b, nil }, Secrets: secrets, Terminal: term})...)
	root.AddCommand(group)
	var out, errOut strings.Builder
	code = program.Execute(append([]string{"control"}, args...), &out, &errOut)
	return code, out.String(), errOut.String()
}
