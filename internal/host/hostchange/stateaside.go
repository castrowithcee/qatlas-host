package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

// ActionStateAside renames a stored state file of qhost next to itself, so that a service that refuses the file
// starts afresh while the file stays. Its arguments are the file and the new name, which is the file name, ".aside-"
// and a UTC time stamp. It exists because the file actions protect /etc, where the configuration of the webhook
// receiver lies, and a state file must not widen that protection: this action takes no other path.
const ActionStateAside = "state.set-aside"

// asideSuffix is what follows ".aside-" in the new name: a UTC time stamp, with a counter for a second name.
var asideSuffix = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}Z(-[0-9]{1,3})?$`)

// stateAsideRoot is prepended to the paths of the state files; tests point it at a temporary root.
var stateAsideRoot = ""

// AsideName is the name a state file gets when it is set aside at time stamp.
func AsideName(path, stamp string) string { return path + ".aside-" + stamp }

func registerStateAsideAction(r *Registry) error {
	return r.Register(Definition{ID: ActionStateAside, Plan: planStateAside, Inverse: inverseStateAside, CutOff: cutOff(cutOffRename)})
}

// isStateFile reports whether path is a file below one of the state directories of the deploy service
// (/var/lib/qhost-deploy and /var/lib/qhost-deploy-<user>) or the configuration directories /etc/qhost-deploy and
// /etc/qhost-hook, or the file of what the control stations may run without an approval, which permits nothing once it
// is gone.
func isStateFile(path string) bool {
	if !strings.HasPrefix(path, stateAsideRoot+"/") {
		return false
	}
	if path == stateAsideRoot+stationperms.FilePath {
		return true
	}
	parts := strings.Split(strings.TrimPrefix(path, stateAsideRoot+"/"), "/")
	switch parts[0] {
	case "etc":
		return len(parts) >= 3 && (parts[1] == "qhost-deploy" || parts[1] == "qhost-hook")
	case "var":
		return len(parts) >= 4 && parts[1] == "lib" && (parts[2] == "qhost-deploy" ||
			(strings.HasPrefix(parts[2], "qhost-deploy-") && len(parts[2]) > len("qhost-deploy-")))
	}
	return false
}

func checkAsidePaths(src, dst string) error {
	if err := checkCleanPath(src); err != nil {
		return err
	}
	if !isStateFile(src) {
		return Refusef("%s is not a stored state file of qhost; only those are set aside"+reasonStateFile, src)
	}
	if rest, ok := strings.CutPrefix(dst, src+".aside-"); !ok || !asideSuffix.MatchString(rest) {
		return Argf("the new name must be the file name, \".aside-\" and a UTC time stamp such as 20300102T030405Z")
	}
	return nil
}

func planStateAside(args []string, _ []byte) (Plan, error) {
	if len(args) != 2 {
		return Plan{}, Argf("%s needs a state file and its new name", ActionStateAside)
	}
	src, dst := args[0], args[1]
	if err := checkAsidePaths(src, dst); err != nil {
		return Plan{}, err
	}
	plan, err := planRename([]string{src, dst, optionSystemPath}, nil)
	if err != nil {
		return Plan{}, err
	}
	plan.Sentence = fmt.Sprintf("Rename the state file %s to %s, so that qhost starts afresh without it; the file is kept, "+
		"never deleted, and nothing that exists at %s is replaced.", src, dst, dst)
	capture := plan.Capture
	plan.Capture = func(ctx context.Context) (json.RawMessage, error) {
		if err := requirePlainFile(src); err != nil {
			return nil, err
		}
		return capture(ctx)
	}
	return plan, nil
}

// requirePlainFile refuses a link, a folder and anything else that is not a regular file; a link is not followed.
func requirePlainFile(path string) error {
	dir, name, err := openParentDir(path)
	if err != nil {
		return err
	}
	defer unix.Close(dir)
	n, err := statxAt(dir, name)
	switch {
	case errors.Is(err, errNoEntry):
		return Refusef("%s does not exist", path)
	case err != nil:
		return fmt.Errorf("read %s: %w", path, err)
	case n.kind != kindFile:
		return Refusef("%s is not a regular file (a link is not followed); it is not set aside"+reasonStateLink, path)
	}
	return nil
}

func inverseStateAside(prev json.RawMessage) (Plan, error) {
	var st fileRenameState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	if checkAsidePaths(st.Source, st.Target) != nil {
		return Plan{}, errors.New("the recorded state of the change is not usable")
	}
	return inverseRename(prev)
}
