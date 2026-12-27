package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/compose"
)

// errVolumeMissing is the answer of an engine that has no such volume, as opposed to an engine that gave none.
var errVolumeMissing = errors.New("the Docker volume does not exist; deploy the stack first")

// resolveVolume returns the Docker volume of the volume key, which must exist. vols is what VolumeNames answered.
func (m *Manager) resolveVolume(ctx context.Context, log Logger, stackAbs, key string, vols map[string]string) (string, error) {
	name, ok := vols[key]
	if !ok {
		return "", fmt.Errorf("backup volume %q is not a volume of the Compose configuration", key)
	}
	if !volumeShape.MatchString(name) {
		return "", fmt.Errorf("volume %q resolves to an unusable name", key)
	}
	if err := m.volumeExists(ctx, log, stackAbs, name); err != nil {
		return "", fmt.Errorf("backup volume %q (%s): %w", key, name, err)
	}
	return name, nil
}

func (m *Manager) volumeExists(ctx context.Context, log Logger, stackAbs, name string) error {
	c := compose.Command{Name: "docker", Args: []string{"volume", "inspect", name}, Dir: stackAbs, Env: m.Exec.Env, Stdout: io.Discard}
	res, err := m.Exec.Do(ctx, log, c, compose.DefaultPSTimeout, "docker volume inspect")
	var exit *compose.ExitError
	if errors.As(err, &exit) && strings.Contains(strings.ToLower(string(res.Output)), "no such volume") {
		return errVolumeMissing
	}
	if err != nil {
		return fmt.Errorf("the Docker volume cannot be inspected: %w", err)
	}
	return nil
}
