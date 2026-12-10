package dbdump

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/compose"
)

// Exec runs argv in the running container with the ID container, with the environment of the container, and
// writes its standard output to out. Its error tells why it failed and holds no output of the dump.
type Exec func(ctx context.Context, container string, argv []string, out io.Writer) error

var containerID = regexp.MustCompile(`^[0-9a-f]{12,64}$`)

// maxErrorText bounds the end of the error output an error of DockerExec carries.
const maxErrorText = 400

// DockerExec runs docker exec against the engine at socket with the Docker configuration of stateDir, like every
// other call of the deploy service. Only the ID of the container and the constant command reach its command line.
func DockerExec(stateDir, socket string) Exec {
	env := compose.ProductionEnv(os.Getenv, stateDir, socket)
	return func(ctx context.Context, container string, argv []string, out io.Writer) error {
		return dockerExec(ctx, &compose.ExecRunner{}, env, container, argv, out)
	}
}

func dockerExec(ctx context.Context, r compose.Runner, env []string, container string, argv []string, out io.Writer) error {
	if !containerID.MatchString(container) {
		return errors.New("the container ID is not valid")
	}
	res, err := r.Run(ctx, compose.Command{Name: "docker", Args: append([]string{"exec", container}, argv...), Env: env, Stdout: out})
	if err == nil {
		return nil
	}
	text := strings.TrimSpace(string(res.Output))
	if len(text) > maxErrorText {
		text = "..." + text[len(text)-maxErrorText:]
	}
	if text == "" {
		return err
	}
	return fmt.Errorf("%w: %s", err, text)
}
