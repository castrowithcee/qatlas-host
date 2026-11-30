package compose

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// pullVarName is what a variable set for a pull must look like: a plain environment name.
var pullVarName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// blockedPullVars are names that steer Docker, Compose or the network rather than the images; a compose file
// of the stack may name them, but a pull never sets them.
var blockedPullVars = []string{"PATH", "HOME", "HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "ALL_PROXY", "FTP_PROXY"}

// PullVersions pulls the images of the stack as they will be once the variables of set have their values in
// the stack's .env; an empty set is Pull. The values go into an env file of their own, passed right after
// .env, so secrets.env still wins over them as it does over .env. Neither the stack folder nor the
// environment of the call changes.
func (x *Executor) PullVersions(ctx context.Context, st stacks.Stack, set map[string]string, log Logger) error {
	if len(set) == 0 {
		return x.Pull(ctx, st, log)
	}
	content, err := versionsEnv(set)
	if err != nil {
		return err
	}
	c, err := x.command(st, st.Name, 0, "pull")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp("", "qhost-pull-*.env")
	if err != nil {
		return fmt.Errorf("pull: %w", err)
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(content)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("pull: %w", err)
	}
	c.Args = withEnvFile(c.Args, f.Name())
	return x.pullingCommand(ctx, st, log, c, orDefault(x.PullTimeout, DefaultPullTimeout), "pull")
}

// versionsEnv is the env file of set, sorted by name, with every value single-quoted so that Compose takes it
// literally. It refuses a name that is no plain environment name or one that steers Docker, Compose or the
// network, and a value a quoted line cannot hold.
func versionsEnv(set map[string]string) (string, error) {
	names := make([]string, 0, len(set))
	for k := range set {
		names = append(names, k)
	}
	slices.Sort(names)
	var b strings.Builder
	for _, k := range names {
		up := strings.ToUpper(k)
		switch {
		case !pullVarName.MatchString(k):
			return "", fmt.Errorf("pull: %q is not a usable variable name", k)
		case strings.HasPrefix(up, "DOCKER_") || strings.HasPrefix(up, "COMPOSE_") || slices.Contains(blockedPullVars, up):
			return "", fmt.Errorf("pull: the variable %s cannot be set, it steers Docker, Compose or the network", k)
		case set[k] == "" || strings.ContainsAny(set[k], "'\\\x00\r\n"):
			return "", fmt.Errorf("pull: the value of %s is not usable", k)
		}
		fmt.Fprintf(&b, "%s='%s'\n", k, set[k])
	}
	return b.String(), nil
}

// withEnvFile adds the env file path to the global flags of a compose call, after .env and before
// secrets.env and the compose files.
func withEnvFile(args []string, path string) []string {
	i := slices.Index(args, "-f")
	if j := slices.Index(args, stacks.SecretsFile); j > 0 && j < i && args[j-1] == "--env-file" {
		i = j - 1
	}
	return slices.Insert(slices.Clone(args), i, "--env-file", path)
}
