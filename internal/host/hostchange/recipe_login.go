package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// The TailscaleUp step signs the host in with an auth key. The key reaches the action only through the context
// of the process that runs it (WithRecipeSecrets), never through its arguments or the journal, and goes to
// `tailscale up` on standard input, which the program reads as a file with --auth-key=file:/dev/stdin.
const (
	partLogin           = "login"
	stepTailscaleLogout = "tailscale-logout"
	loginTimeout        = "60s"
	logoutTimeout       = 30 * time.Second
)

type recipeSecretsKey struct{}

// WithRecipeSecrets returns a context that carries the secret settings of a recipe, by setting key, for the run
// of one action in this process.
func WithRecipeSecrets(ctx context.Context, secrets map[string]string) context.Context {
	return context.WithValue(ctx, recipeSecretsKey{}, secrets)
}

func recipeSecret(ctx context.Context, key string) string {
	m, _ := ctx.Value(recipeSecretsKey{}).(map[string]string)
	return m[key]
}

// tailscaleState reads the client; tests replace it.
var tailscaleState = func(ctx context.Context) (recipe.TailscaleStatus, error) {
	return recipe.ReadTailscale(ctx, pkgmgr.SystemEnv().Run)
}

// recipeLoginState is the journal state of a login part: whether it signed the host in, which the undo ends.
type recipeLoginState struct {
	Ran bool `json:"ran"`
	// Before is loginIdentity before the change.
	Before string `json:"before,omitempty"`
}

func loginArgv(server string, force bool) []string {
	argv := []string{"tailscale", "up", "--auth-key=file:/dev/stdin", "--accept-dns=false", "--timeout=" + loginTimeout}
	if force {
		argv = append(argv, "--force-reauth")
	}
	if server != "" {
		argv = append(argv, "--login-server="+server)
	}
	return argv
}

// loginPart signs in when the context carries an auth key, and otherwise does nothing. force signs in again
// although the host is signed in already, as a change of the control server needs.
func loginPart(st recipe.TailscaleUp, values map[string]string, force bool) recipePart {
	server := values[st.ServerSetting]
	where := "the service of Tailscale"
	if server != "" {
		where = server
	}
	argv := loginArgv(server, force)
	command := func(key []byte) Command {
		return Command{Argv: argv, Secret: key, SecretLabel: "<auth key>"}
	}
	var state recipeLoginState
	return recipePart{partLogin, Plan{
		Sentence: fmt.Sprintf("If an auth key is given, sign this host in to %s with 'tailscale up'. The key goes to the program on "+
			"standard input, not as an argument, and is never shown or logged. The DNS settings of the host stay as they are.", where),
		Commands: []Command{command([]byte("preview-only"))},
		Resolve: func(ctx context.Context) ([]Command, error) {
			if k := recipeSecret(ctx, st.KeySetting); k != "" {
				return []Command{command([]byte(k))}, nil
			}
			return nil, nil
		},
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if state = (recipeLoginState{Ran: recipeSecret(ctx, st.KeySetting) != ""}); state.Ran {
				state.Before = loginIdentity(ctx)
			}
			return json.Marshal(state)
		},
		Seal: func(ctx context.Context) (json.RawMessage, error) {
			sealed := state
			if err := cutOffLogin(ctx, &sealed); err != nil {
				return nil, err
			}
			return json.Marshal(sealed)
		},
		Check: func(ctx context.Context) error {
			if !state.Ran {
				return nil
			}
			s, err := tailscaleState(ctx)
			if err != nil {
				return err
			}
			if s.State != recipe.TailscaleConnected && s.State != recipe.TailscaleNeedsApproval {
				return fmt.Errorf("Tailscale is not connected after the sign-in (state: %s)", s.State)
			}
			return nil
		},
	}}
}

// logoutPart signs the host out of Tailscale when qhost installed the recipe, so that the host leaves the network
// and does not stay in its list as a host that is gone. It carries on if that fails, for example because the
// control server cannot be reached.
func logoutPart(run *recipeRun) recipePart {
	logout := []Command{{Argv: []string{stepTailscaleLogout}, Builtin: true}}
	return recipePart{partLogin, Plan{
		Sentence: "Sign this host out of Tailscale first, if qhost installed it, so that it leaves the network; if that fails, " +
			"for example because the control server cannot be reached, the removal goes on. A new sign-in needs a new auth key.",
		Commands: logout,
		Resolve: func(context.Context) ([]Command, error) {
			if run.installedByQhost() {
				return logout, nil
			}
			return nil, nil
		},
		Capture: func(context.Context) (json.RawMessage, error) { return json.Marshal(recipeLoginState{}) },
	}}
}

// inverseLogin ends a sign-in that the part made; an undo of a sign-out cannot sign in again.
func inverseLogin(ps recipePartState) (Plan, error) {
	var st recipeLoginState
	if err := decodeState(ps.State, &st); err != nil {
		return Plan{}, err
	}
	if !st.Ran {
		return Plan{}, nil
	}
	return Plan{Sentence: "Sign this host out of Tailscale again.", Commands: []Command{{Argv: []string{stepTailscaleLogout}, Builtin: true}}}, nil
}

// runTailscaleLogout asks the client to sign out. Its outcome is not an error of the change.
var runTailscaleLogout = func(c Command) error {
	if len(c.Argv) != 1 {
		return fmt.Errorf("built-in step %s has the wrong arguments", stepTailscaleLogout)
	}
	ctx, cancel := context.WithTimeout(context.Background(), logoutTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "tailscale", "logout")
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	_ = cmd.Run()
	return nil
}

// recipeSteps are the built-in steps of the recipe actions.
var recipeSteps = map[string]bool{stepRecipeState: true, stepTailscaleLogout: true, stepStackCommit: true, stepStackStop: true, stepStackStart: true, stepStackSecrets: true, stepStackRelease: true, stepStackHold: true, stepStackRestore: true}

func runRecipeStep(c Command) error {
	if c.Argv[0] == stepTailscaleLogout {
		return runTailscaleLogout(c)
	}
	switch c.Argv[0] {
	case stepStackCommit, stepStackStop, stepStackStart, stepStackSecrets, stepStackRelease, stepStackHold, stepStackRestore:
		return runStackStep(c)
	}
	return runRecipeState(c, systemFileOps)
}
