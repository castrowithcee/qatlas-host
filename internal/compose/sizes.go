package compose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// volumeNameRe keeps a volume name that starts with a dash or holds odd bytes away from the docker CLI.
var volumeNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

// platformRe is the "os/architecture" a platform is written as.
var platformRe = regexp.MustCompile(`^[a-z0-9]+/[a-z0-9]+$`)

// quietLog discards the log lines of a measurement, which no run owns.
type quietLog struct{}

func (quietLog) Step(string)           {}
func (quietLog) Printf(string, ...any) {}

// SizeEngine answers the questions of the size measurement of one engine, through the executor's docker
// environment, so a rootless engine is read like the system engine. It implements stacksize.Engine.
type SizeEngine struct{ Exec *Executor }

// VolumeNames maps each volume key of the Compose file to the Docker volume name.
func (e SizeEngine) VolumeNames(ctx context.Context, st stacks.Stack) (map[string]string, error) {
	return e.Exec.VolumeNames(ctx, st, quietLog{})
}

// ImageRefs lists the images the Compose file names, services without an image excluded.
func (e SizeEngine) ImageRefs(ctx context.Context, st stacks.Stack) ([]string, error) {
	images, err := e.ServiceImages(ctx, st)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, image := range images {
		out = append(out, image)
	}
	return out, nil
}

// ServiceImages maps each service of the Compose file that names an image to it; a service of an inactive profile is
// left out. The rendered configuration holds interpolated values, so only the image fields are kept.
func (e SizeEngine) ServiceImages(ctx context.Context, st stacks.Stack) (map[string]string, error) {
	raw, err := e.Exec.renderConfig(ctx, st, quietLog{})
	if err != nil {
		return nil, err
	}
	var cfg struct {
		Services map[string]struct {
			Image string `json:"image"`
		} `json:"services"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, errors.New("docker compose config: unexpected output")
	}
	out := map[string]string{}
	for name, s := range cfg.Services {
		if imageNameRe.MatchString(s.Image) {
			out[name] = s.Image
		}
	}
	return out, nil
}

// VolumeMountpoint returns the folder of a Docker volume on the host.
func (e SizeEngine) VolumeMountpoint(ctx context.Context, volume string) (string, error) {
	if !volumeNameRe.MatchString(volume) {
		return "", errors.New("not a volume name")
	}
	out, err := e.Exec.dockerOut(ctx, quietLog{}, "volume inspect", "volume", "inspect", "--format", "{{.Mountpoint}}", volume)
	if err != nil {
		return "", err
	}
	path := strings.TrimSpace(string(out))
	if !filepath.IsAbs(path) {
		return "", errors.New("docker volume inspect: unexpected output")
	}
	return path, nil
}

// ImageSize returns the size of a local image in bytes.
func (e SizeEngine) ImageSize(ctx context.Context, ref string) (int64, error) {
	if !imageNameRe.MatchString(ref) {
		return 0, errors.New("not an image reference")
	}
	out, err := e.Exec.dockerOut(ctx, quietLog{}, "image inspect", "image", "inspect", "--format", "{{.Size}}", ref)
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("docker image inspect: unexpected output")
	}
	return n, nil
}

// ImageArch returns the platform of a local image as "os/architecture"; an image the engine does not have is an
// error.
func (e SizeEngine) ImageArch(ctx context.Context, ref string) (string, error) {
	if !imageNameRe.MatchString(ref) {
		return "", errors.New("not an image reference")
	}
	out, err := e.Exec.dockerOut(ctx, quietLog{}, "image inspect", "image", "inspect", "--format", "{{.Os}}/{{.Architecture}}", ref)
	if err != nil {
		return "", err
	}
	arch := strings.TrimSpace(string(out))
	if !platformRe.MatchString(arch) {
		return "", errors.New("docker image inspect: unexpected output")
	}
	return arch, nil
}
