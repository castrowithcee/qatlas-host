package cli

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestContainerListShowsAFinishedContainer(t *testing.T) {
	d := useFolderHost(t)
	asNonRoot(d)
	g := single("migrate")
	g.State, g.Containers[0].State = control.ContainerFinished, control.ContainerFinished
	startFakeService(t, engineContainers{engine: "system", groups: []control.ContainerGroup{g}}.handlers())
	for _, args := range [][]string{{"container", "list"}, {"container", "list", "--output", "json"}} {
		code, stdout, stderr := run(t, args...)
		if code != 0 || !strings.Contains(stdout, control.ContainerFinished) {
			t.Errorf("%v: code %d, stderr %q, output:\n%s", args, code, stderr, stdout)
		}
	}
}
