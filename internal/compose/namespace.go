package compose

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/idmap"
)

// Namespace returns the UID and GID mapping of the engine's containers and the folder of its volumes. It may pull the
// helper image.
func (e SizeEngine) Namespace(ctx context.Context) (uid, gid idmap.Map, volumes string, err error) {
	root, err := e.DataRoot(ctx)
	if err != nil {
		return nil, nil, "", err
	}
	uid, gid, err = e.Exec.idMaps(ctx, quietLog{}, "")
	return uid, gid, filepath.Join(root, "volumes"), err
}

// DataRoot returns the folder in which the engine keeps its images and volumes.
func (e SizeEngine) DataRoot(ctx context.Context) (string, error) {
	out, err := e.Exec.dockerOut(ctx, quietLog{}, "info", "info", "--format", "{{.DockerRootDir}}")
	if err != nil {
		return "", err
	}
	root := strings.TrimSpace(string(out))
	if !filepath.IsAbs(root) {
		return "", errors.New("docker info: unexpected output")
	}
	return root, nil
}
