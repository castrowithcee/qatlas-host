package cli

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

func TestProfileApplyShowsTheKeysAndAsksForThePasswordOnlyWhenTheStepRuns(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	key := strings.TrimSuffix(string(ssh.MarshalAuthorizedKey(k)), "\n") + " demo key"
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, profile.LayerBase.File()), []byte("format: 1\nadmin: {user: alice, keys: [\""+key+"\"]}\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	newChangeFixture(t, 0)
	reg := hostchange.NewRegistry()
	var secrets []byte
	if err := reg.Register(hostchange.Definition{ID: hostchange.ActionUserCreate, WantsSecret: true,
		Plan: func(_ []string, secret []byte) (hostchange.Plan, error) {
			secrets = secret
			return hostchange.Plan{Sentence: "Create the user alice.", NotReversible: "a demo", Commands: []hostchange.Command{{Argv: []string{"true"}}},
				Capture: func(context.Context) (json.RawMessage, error) { return json.RawMessage(`{}`), nil },
				Check:   func(context.Context) error { return nil }}, nil
		}}); err != nil {
		t.Fatal(err)
	}
	changeEnv.registry = func() *hostchange.Registry { return reg }
	oldDir, oldEnv, oldIn := profileDir, profileEnvOf, stdinStream
	t.Cleanup(func() { profileDir, profileEnvOf, stdinStream = oldDir, oldEnv, oldIn })
	profileDir = func() string { return root }
	step := profile.Step{Action: hostchange.ActionUserCreate, Args: []string{"alice", hostchange.OptionAdmin}, Keys: []string{key}, Password: true}
	profileEnvOf = func() profile.Env {
		return profile.Env{Root: true, Admin: func(context.Context) (profile.AdminPlanner, error) {
			return func(string, []string) (profile.AdminNeed, error) {
				return profile.AdminNeed{User: "alice", NoUser: true, Steps: []profile.Step{step}}, nil
			}, nil
		}}
	}
	unread := strings.NewReader("demo-password\n")
	stdinStream = func() io.Reader { return unread }
	code, _, errOut := run(t, "profile", "apply")
	if code != 2 || !strings.Contains(errOut, ssh.FingerprintSHA256(k)) || !strings.Contains(errOut, `"demo key"`) || !strings.Contains(errOut, "password of alice is asked") {
		t.Fatalf("preview: code %d, err %q", code, errOut)
	}
	if unread.Len() == 0 || secrets != nil && strings.Contains(string(secrets), "demo-password") {
		t.Fatal("the preview read a password")
	}
	code, out, errOut := run(t, "profile", "apply", "--confirm", "--output", "json")
	if code != 0 || !strings.Contains(string(secrets), "demo-password") || strings.Contains(out+errOut, "demo-password") {
		t.Fatalf("code %d, out %q, err %q, secret %d bytes", code, out, errOut, len(secrets))
	}
}
