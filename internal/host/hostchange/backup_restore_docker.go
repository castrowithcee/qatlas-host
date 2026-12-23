package hostchange

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// The daemon.json of the old server, a foreign file that the restore of the recipes gives Docker.

const (
	dockerConfigPath = "/etc/docker/daemon.json"
	// maxDockerConfig bounds that file.
	maxDockerConfig = 64 << 10
	// selinuxKey belongs to the server it is on, not to the one that is restored.
	selinuxKey = "selinux-enabled"
)

// DockerConfigCheck says what a restore does with the daemon.json of the snapshot: Status is empty when Docker gets it,
// else RestorePresent or RestoreSkipped with the Reason. Keys are its settings, without their values.
type DockerConfigCheck struct {
	Status, Reason, DataRoot string
	Keys                     []string
	data, previous           []byte
}

func checkDockerConfig(ctx context.Context, name string, t backuptarget.Target, snapshot string) (*DockerConfigCheck, error) {
	data, ok, err := snapshotFile(ctx, name, t, snapshot, dockerConfigPath)
	if err != nil || !ok {
		return nil, err
	}
	c := &DockerConfigCheck{Status: RestoreSkipped}
	old, reason := parseDockerConfig(data)
	if reason != "" {
		c.Reason = reason
		return c, nil
	}
	for k := range old {
		c.Keys = append(c.Keys, k)
	}
	slices.Sort(c.Keys)
	c.DataRoot, _ = old["data-root"].(string)
	return c, c.compare(ctx, old, data)
}

// compare decides what becomes of a file that was read, against what this server has: it replaces none, except that a
// file which only says how SELinux is used keeps that and gets the rest.
func (c *DockerConfigCheck) compare(ctx context.Context, old map[string]any, data []byte) error {
	here, there := hostFile(dockerConfigPath)
	rpm := pkgmgr.BackendName(restoreEnv()) == "dnf"
	var mine map[string]any
	if there {
		mine, _ = parseDockerConfig(here)
	}
	if rpm {
		var err error
		if data, err = withSELinuxOf(mine, old, data); err != nil {
			return err
		}
	}
	c.data = data
	if there {
		switch {
		case bytes.Equal(here, data) || sameJSON(here, data):
			c.Status, c.Reason = RestorePresent, "this server has it already"
			return nil
		case rpm && len(mine) == 1 && mine[selinuxKey] != nil:
			c.previous = here
		default:
			c.Reason = "a " + dockerConfigPath + " is here and is not replaced: compare both and add what you need yourself"
			return nil
		}
	}
	return c.checkHere(ctx)
}

// withSELinuxOf gives the old settings the SELinux setting of this server: what SELinux does is not taken over.
func withSELinuxOf(mine, old map[string]any, data []byte) ([]byte, error) {
	_, had := old[selinuxKey]
	v, set := mine[selinuxKey]
	if !had && !set {
		return data, nil
	}
	if delete(old, selinuxKey); set {
		old[selinuxKey] = v
	}
	return marshalDockerConfig(old)
}

// checkHere refuses a place that is no file and a Docker that is in use already.
func (c *DockerConfigCheck) checkHere(ctx context.Context) error {
	if fi, err := os.Lstat(path.Join(restoreRoot, dockerConfigPath)); err == nil && !fi.Mode().IsRegular() {
		c.Reason = dockerConfigPath + " is no regular file here"
		return nil
	}
	installed, err := dockerInstalledHere(ctx)
	if err != nil {
		return err
	}
	if installed && dockerHoldsData(ctx) {
		c.Reason = "Docker here already holds containers or volumes, or does not answer: the file is only set before the first stack"
		return nil
	}
	c.Status = ""
	return nil
}

func dockerInstalledHere(ctx context.Context) (bool, error) {
	rec, _ := restoreRecipes().Get(recipes.DockerRecipeName)
	d, err := detectHere(ctx, rec.For(pkgmgr.BackendName(restoreEnv())))
	return d.Status != recipe.Missing, err
}

// parseDockerConfig reads the object of a daemon.json and says why it is never taken over.
func parseDockerConfig(data []byte) (map[string]any, string) {
	if len(data) > maxDockerConfig {
		return nil, "the file is too large"
	}
	if !json.Valid(data) {
		return nil, "the file is not valid JSON"
	}
	var m map[string]any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&m); err != nil || m == nil {
		return nil, "the file is not a JSON object"
	}
	if _, err := recipe.MergeJSON(nil, data); err != nil {
		return nil, err.Error()
	}
	if v, ok := m["data-root"]; ok {
		if s, ok := v.(string); !ok || checkCleanPath(s) != nil || s == "/" {
			return nil, "its data-root is no clean absolute path"
		}
	}
	hosts, _ := m["hosts"].([]any)
	for _, h := range hosts {
		if s, _ := h.(string); strings.HasPrefix(s, "tcp://") && m["tlsverify"] != true {
			return nil, "it opens the Docker API to the network without checking certificates"
		}
	}
	return m, ""
}

func marshalDockerConfig(m map[string]any) ([]byte, error) {
	b, err := json.MarshalIndent(m, "", "  ")
	return append(b, '\n'), err
}

func sameJSON(a, b []byte) bool {
	x, y := new(bytes.Buffer), new(bytes.Buffer)
	ma, ra := parseDockerConfig(a)
	mb, rb := parseDockerConfig(b)
	if ra != "" || rb != "" || json.NewEncoder(x).Encode(ma) != nil || json.NewEncoder(y).Encode(mb) != nil {
		return false
	}
	return bytes.Equal(x.Bytes(), y.Bytes())
}

// dockerHoldsData says Docker has containers or volumes; a Docker that does not answer counts as holding some.
func dockerHoldsData(ctx context.Context) bool {
	for _, argv := range [][]string{{"docker", "ps", "-aq"}, {"docker", "volume", "ls", "-q"}} {
		if out, err := restoreRun(ctx, argv); err != nil || len(bytes.TrimSpace(out)) > 0 {
			return true
		}
	}
	return false
}

// restoreDockerConfig writes the daemon.json and restarts Docker; when Docker does not start with it, the previous
// state comes back.
func restoreDockerConfig(ctx context.Context, name string, t backuptarget.Target, snapshot string) (RestoreOutcome, error) {
	o := RestoreOutcome{ID: RestoreDockerConfig, Status: RestoreSkipped}
	c, err := checkDockerConfig(ctx, name, t, snapshot)
	if err != nil {
		return o, err
	}
	if c == nil {
		o.Reason = "the snapshot does not hold the file"
		return o, nil
	}
	if c.Status != "" {
		o.Status, o.Reason = c.Status, c.Reason
		return o, nil
	}
	installed, err := dockerInstalledHere(ctx)
	if err != nil {
		return o, err
	}
	if !installed {
		o.Reason = "Docker is not installed here: take the recipe docker too"
		return o, nil
	}
	full := path.Join(restoreRoot, dockerConfigPath)
	if c.previous == nil {
		if err = createFile(dockerConfigPath, c.data); err == nil {
			if err = settleNew(ctx, dockerConfigPath); err != nil {
				err = errors.Join(err, os.Remove(full))
			}
		}
	} else {
		err = os.WriteFile(full, c.data, 0o644)
	}
	if err != nil {
		o.Reason = "it could not be written: " + err.Error()
		return o, nil
	}
	restart := [][]string{{"systemctl", "restart", "docker.service"}}
	problem := runRestoreCommands(ctx, restart)
	if problem == nil {
		o.Status = RestoreApplied
		return o, nil
	}
	if c.previous == nil {
		err = os.Remove(full)
	} else {
		err = os.WriteFile(full, c.previous, 0o644)
	}
	if err == nil {
		// Without the reset systemd can refuse the start after the failed ones.
		_ = runRestoreCommands(ctx, [][]string{{"systemctl", "reset-failed", "docker.service"}})
		err = runRestoreCommands(ctx, restart)
	}
	o.Reason = "taken back, Docker does not start with it: " + problem.Error()
	if err != nil {
		o.Reason = "Docker does not start with it, and taking it back failed, check " + dockerConfigPath + ": " + err.Error()
	}
	return o, nil
}
