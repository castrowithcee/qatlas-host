package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// portFiles are the drop-ins the recorded change wrote; it refuses a state that an undo cannot use.
func (h SSHHost) portFiles(st sshPortState) ([]fileState, error) {
	bad := errors.New("the recorded state of the SSH port is not usable")
	if st.Socket != (st.Unit != nil) || len(st.Ports) == 0 || st.Port < 1 || st.Port > 65535 {
		return nil, bad
	}
	if st.Service != "" && st.Service != "ssh" && st.Service != "sshd" {
		return nil, bad
	}
	files, paths := []fileState{st.Config}, []string{h.Root + SSHPortDropIn}
	if st.Unit != nil {
		files, paths = append(files, *st.Unit), append(paths, h.Root+SSHSocketDropIn)
	}
	for i, f := range files {
		if checkFileState(f) != nil || f.Path != paths[i] {
			return nil, bad
		}
	}
	return files, nil
}

// cutOffPort completes the state of a move of the port that did not finish.
func (h SSHHost) cutOffPort(ctx context.Context, st *sshPortState) error {
	h.sealLabel(ctx, st)
	if err := st.Config.settle(nil); err != nil || st.Unit == nil {
		return err
	}
	err := st.Unit.settle(nil)
	st.NewDir = st.NewDir && !st.Unit.Left
	return err
}

func (h SSHHost) inversePort(prev json.RawMessage) (Plan, error) {
	var st sshPortState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	files, err := h.portFiles(st)
	if err != nil {
		return Plan{}, err
	}
	var cmds []Command
	for _, f := range files {
		if !f.Existed && f.After != nil && !f.After.Exists {
			continue // the change never wrote it
		}
		input, err := json.Marshal(f)
		if err != nil {
			return Plan{}, err
		}
		label := previousContentLabel
		if !f.Existed {
			label = recordedStateLabel
		}
		cmds = append(cmds, Command{Argv: []string{stepFileRestore, f.Path}, Builtin: true, Secret: input, SecretLabel: label})
	}
	cmds = append(cmds, reloadSSH(st.Socket, st.Service)...)
	if st.Label {
		cmds = append(cmds, unlabelCommand(st.Port))
	}
	if st.NewDir {
		cmds = append(cmds, Command{Argv: []string{stepFolderRemove, h.Root + sshSocketDir}, Builtin: true})
	}
	return Plan{Sentence: st.undoSentence(), Commands: cmds}, nil
}

func (st sshPortState) undoSentence() string {
	ports := make([]string, len(st.Ports))
	for i, p := range st.Ports {
		ports[i] = strconv.Itoa(p)
	}
	what := fmt.Sprintf("put %s and, where ssh.socket starts SSH, %s back as they were and reload ssh", SSHPortDropIn, SSHSocketDropIn)
	if st.Service == "sshd" {
		what = fmt.Sprintf("put %s back as it was and reload sshd", SSHPortDropIn)
	}
	sentence := fmt.Sprintf("Take the change of the SSH port back: %s, so that SSH listens on port %s again. Sessions that are open stay open.",
		what, strings.Join(ports, " and "))
	if st.Label {
		sentence += fmt.Sprintf(" Port %d then loses the SELinux type of SSH that the change gave it.", st.Port)
	}
	return sentence
}
