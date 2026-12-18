package compose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// StackVolume is a named volume of a stack as Docker has it, by its key in the compose files.
type StackVolume struct {
	Key, Name string
	External  bool
	// Exists says Docker has the volume; Mountpoint is set only then. Without it Driver and Options are what the compose
	// files ask for, an empty Driver for the default.
	Exists             bool
	Driver, Mountpoint string
	// Options says the volume has driver options, so its data may lie elsewhere than in its folder.
	Options bool
}

// ImageFingerprint is what tells two images of the same name apart, with the platform as "os/architecture".
type ImageFingerprint struct {
	ID           string
	Digests      []string
	Architecture string
}

// StackVolumes lists the named volumes of the stack by key: those of the rendered configuration, and those Docker made
// for the project that it leaves out, such as a volume only a service of an inactive profile uses.
func (e SizeEngine) StackVolumes(ctx context.Context, st stacks.Stack) ([]StackVolume, error) {
	raw, err := e.Exec.renderConfig(ctx, st, quietLog{})
	if err != nil {
		return nil, err
	}
	var cfg struct {
		Volumes map[string]struct {
			Name     string            `json:"name"`
			External bool              `json:"external"`
			Driver   string            `json:"driver"`
			Options  map[string]string `json:"driver_opts"`
		} `json:"volumes"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, errors.New("docker compose config: unexpected output")
	}
	out, err := e.Exec.dockerOut(ctx, quietLog{}, "volume ls", "volume", "ls", "--format",
		`{{.Name}}|{{.Label "com.docker.compose.project"}}|{{.Label "com.docker.compose.volume"}}`)
	if err != nil {
		return nil, err
	}
	exists, others := map[string]bool{}, map[string]string{}
	for line := range strings.Lines(string(out)) {
		f := strings.Split(strings.TrimSpace(line), "|")
		exists[f[0]] = true
		if len(f) == 3 && f[1] == st.Name {
			others[f[0]] = f[2]
		}
	}
	var vols []StackVolume
	keys := map[string]bool{}
	for key, v := range cfg.Volumes {
		if v.Name == "" {
			return nil, fmt.Errorf("docker compose config: volume %q has no resolved name", key)
		}
		vols = append(vols, StackVolume{Key: key, Name: v.Name, External: v.External, Exists: exists[v.Name],
			Driver: v.Driver, Options: len(v.Options) > 0})
		keys[key] = true
		delete(others, v.Name)
	}
	for name, key := range others {
		// The label of a volume from before a rename can name a key that another volume has now.
		if key == "" || keys[key] {
			key = name
		}
		vols = append(vols, StackVolume{Key: key, Name: name, Exists: true})
		keys[key] = true
	}
	for i := range vols {
		if vols[i].Exists {
			if err := e.inspectVolume(ctx, &vols[i]); err != nil {
				return nil, err
			}
		}
	}
	slices.SortFunc(vols, func(a, b StackVolume) int { return strings.Compare(a.Key, b.Key) })
	return vols, nil
}

func (e SizeEngine) inspectVolume(ctx context.Context, v *StackVolume) error {
	if !volumeNameRe.MatchString(v.Name) {
		return errors.New("not a volume name")
	}
	out, err := e.Exec.dockerOut(ctx, quietLog{}, "volume inspect", "volume", "inspect", "--format", "{{json .}}", v.Name)
	if err != nil {
		return err
	}
	var d struct {
		Driver, Mountpoint string
		Options            map[string]string
	}
	if json.Unmarshal(out, &d) != nil {
		return errors.New("docker volume inspect: unexpected output")
	}
	v.Driver, v.Mountpoint, v.Options = d.Driver, d.Mountpoint, len(d.Options) > 0
	return nil
}

// ImageFingerprint reads the fingerprint of a local image; an image the engine does not have is an error.
func (e SizeEngine) ImageFingerprint(ctx context.Context, ref string) (ImageFingerprint, error) {
	if !imageNameRe.MatchString(ref) {
		return ImageFingerprint{}, errors.New("not an image reference")
	}
	out, err := e.Exec.dockerOut(ctx, quietLog{}, "image inspect", "image", "inspect", "--format",
		`{"id":{{json .Id}},"digests":{{json .RepoDigests}},"os":{{json .Os}},"arch":{{json .Architecture}}}`, ref)
	if err != nil {
		return ImageFingerprint{}, err
	}
	var d struct {
		ID, OS, Arch string
		Digests      []string
	}
	if json.Unmarshal(out, &d) != nil || !platformRe.MatchString(d.OS+"/"+d.Arch) {
		return ImageFingerprint{}, errors.New("docker image inspect: unexpected output")
	}
	return ImageFingerprint{ID: d.ID, Digests: d.Digests, Architecture: d.OS + "/" + d.Arch}, nil
}

// StopServices stops the containers of the named services of the stack, each with its own grace period.
func (d *Deployer) StopServices(ctx context.Context, st stacks.Stack, services []string, log Logger) error {
	return d.Exec.step(ctx, st, log, orDefault(d.Exec.StopTimeout, DefaultStopTimeout), "stop", append([]string{"stop", "--"}, services...)...)
}
