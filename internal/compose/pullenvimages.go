package compose

import (
	"context"
	"fmt"
	"regexp"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// imageRef is what a pulled image reference must look like: no leading dash and no character a command line
// or a shell could read as more than the name.
var imageRef = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/:@-]*$`)

// PullEnvImages pulls the images that the variables of set give to the environment of a service. docker
// compose pull does not know them, as no service runs them. A variable of set that no such image uses is left
// alone, as is an image whose variable the run does not set.
func (x *Executor) PullEnvImages(ctx context.Context, st stacks.Stack, set map[string]string, log Logger) error {
	var pulled []string
	for _, img := range st.Images {
		ref, ok := set[img.Var]
		if img.Origin != stacks.OriginEnvironment || !ok || slices.Contains(pulled, ref) {
			continue
		}
		if !imageRef.MatchString(ref) {
			return fmt.Errorf("pull: %q is not a usable image reference", ref)
		}
		pulled = append(pulled, ref)
		c := Command{Name: dockerProgram, Args: []string{"pull", ref}, Env: x.Env}
		if err := x.pullingCommand(ctx, st, log, c, orDefault(x.PullTimeout, DefaultPullTimeout), "pull "+ref); err != nil {
			return err
		}
	}
	return nil
}
