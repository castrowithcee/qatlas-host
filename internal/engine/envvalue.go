package engine

import (
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/envfile"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// envValue is what .env holds for the version variable when it moves to tag: the tag itself, or for a variable
// that holds the whole image the image of the compose file's default with that tag. The repository part never
// changes.
func (r *run) envValue(variable, tag string) string {
	for _, img := range r.st.Images {
		if img.Var == variable && img.Whole {
			return img.Image + ":" + tag
		}
	}
	return tag
}

// setVersion sets the variable of step in the content of .env, adding the line when there is none. It refuses to
// add a line for a variable that secrets.env sets: that file wins at deploy, so the new line would have no effect.
func (r *run) setVersion(content []byte, s VersionStep) ([]byte, error) {
	out, appended, err := envfile.SetOrAppend(content, s.Variable, r.envValue(s.Variable, s.To))
	if err != nil || !appended {
		return out, err
	}
	keys, _, err := stacks.SecretKeys(r.st.Dir)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", stacks.SecretsFile, err)
	}
	if slices.Contains(keys, s.Variable) {
		return nil, fmt.Errorf("variable %s is set in %s, which qhost does not update", s.Variable, stacks.SecretsFile)
	}
	return out, nil
}
