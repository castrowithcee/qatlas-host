package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostsecurity"
)

// The accept actions keep which findings of the security assessment a person accepted on purpose, in
// hostsecurity.File. They write only that file and change nothing else on the host.
const (
	// ActionSecurityAccept is "security.accept <finding-id> <reason>", which also changes a reason.
	ActionSecurityAccept = "security.accept"
	// ActionSecurityUnaccept is "security.unaccept <finding-id>".
	ActionSecurityUnaccept = "security.unaccept"
)

// SecurityHost names what the security actions read and write. Tests point it at an invented host.
type SecurityHost struct {
	// Root is put in front of the file path; empty is the real root.
	Root string
	// Now is the time an acceptance is recorded with.
	Now func() time.Time
}

// DefaultSecurityHost is the real host.
func DefaultSecurityHost() SecurityHost { return SecurityHost{Now: time.Now} }

// RegisterSecurityActions adds the accept actions and the switch of the automatic reaction, reading the host through h.
func RegisterSecurityActions(r *Registry, h SecurityHost) error {
	if err := r.Register(Definition{ID: ActionSecurityReaction, Plan: h.planReaction, Inverse: h.inverseReaction, CutOff: cutOff(cutOffFile)}); err != nil {
		return err
	}
	if err := r.Register(Definition{ID: ActionSecurityAccept, Plan: h.plan(true), Inverse: h.inverse, CutOff: cutOff(cutOffSecurity)}); err != nil {
		return err
	}
	return r.Register(Definition{ID: ActionSecurityUnaccept, Plan: h.plan(false), Inverse: h.inverse, CutOff: cutOff(cutOffSecurity)})
}

// securityState is the journaled state: the finding and the file before the change.
type securityState struct {
	ID     string    `json:"id"`
	Reason string    `json:"reason,omitempty"`
	File   fileState `json:"file"`
}

func (h SecurityHost) path() string { return h.Root + hostsecurity.File }

func (h SecurityHost) rootDir() string {
	if h.Root == "" {
		return "/"
	}
	return h.Root
}

func (h SecurityHost) plan(accept bool) func([]string, []byte) (Plan, error) {
	return func(args []string, _ []byte) (Plan, error) {
		want, id := 1, ActionSecurityUnaccept
		if accept {
			want, id = 2, ActionSecurityAccept
		}
		if len(args) != want {
			if accept {
				return Plan{}, Argf("%s needs the ID of a finding and a reason", id)
			}
			return Plan{}, Argf("%s needs the ID of a finding", id)
		}
		if err := hostsecurity.CheckID(args[0]); err != nil {
			return Plan{}, Argf("%v", err)
		}
		st := &securityState{ID: args[0]}
		sentence := fmt.Sprintf("Take the finding %q out of the accepted findings in %s, so that the security assessment counts it again. "+
			"Nothing else on the host changes. Undo writes the file back as it was.", st.ID, hostsecurity.File)
		if accept {
			var err error
			st.Reason, err = checkReason(args[1], "a reason is required: say why this finding is accepted, for example 'only reachable over the company VPN'")
			if err != nil {
				return Plan{}, err
			}
			sentence = fmt.Sprintf("Accept the finding %q with the reason %q in %s, so that the security assessment lists it as accepted and "+
				"no longer counts it. Nothing else on the host changes. Undo writes the file back as it was.", st.ID, st.Reason, hostsecurity.File)
		}
		c := &securityChange{h: h, accept: accept, st: st}
		return Plan{
			Sentence:     sentence,
			Commands:     c.commands(hostsecurity.Content(nil)),
			PartialSteps: true,
			Capture:      c.capture,
			Resolve:      func(context.Context) ([]Command, error) { return c.commands(c.want), nil },
			Seal: func(context.Context) (json.RawMessage, error) {
				after, err := resultOf(h.path())
				if err != nil {
					return nil, err
				}
				st.File.After = &after
				return json.Marshal(st)
			},
			Check: c.check,
		}, nil
	}
}

type securityChange struct {
	h      SecurityHost
	accept bool
	st     *securityState
	want   []byte
}

func (c *securityChange) commands(content []byte) []Command {
	in, _ := json.Marshal(writeInput{Content: content})
	return []Command{{Argv: []string{stepFileWrite, c.h.path()}, Builtin: true, Secret: in, SecretLabel: contentLabel}}
}

func (c *securityChange) capture(ctx context.Context) (json.RawMessage, error) {
	if _, err := os.Stat(c.h.Root + reasonsDir); err != nil {
		return nil, Refusef("%s does not exist; qhost does not create it", reasonsDir)
	}
	// A file of another format or a damaged one is never overwritten.
	list, _, err := hostsecurity.Read(os.DirFS(c.h.rootDir()))
	if err != nil {
		return nil, Refusef("%v; qhost leaves it as it is", err)
	}
	at := slices.IndexFunc(list, func(a hostsecurity.Accepted) bool { return a.ID == c.st.ID })
	switch {
	case !c.accept && at < 0:
		return nil, Refusef("nothing to take back: the finding %q is not accepted", c.st.ID)
	case at >= 0:
		list = slices.Delete(list, at, at+1)
	}
	if c.accept {
		now := time.Now
		if c.h.Now != nil {
			now = c.h.Now
		}
		list = append(list, hostsecurity.Accepted{ID: c.st.ID, Reason: c.st.Reason, Time: now().UTC().Truncate(time.Second)})
	}
	c.want = hostsecurity.Content(list)
	if c.st.File, err = captureFile(c.h.path()); err != nil {
		return nil, err
	}
	c.st.File.writes(ctx, c.want)
	return json.Marshal(c.st)
}

func (c *securityChange) check(context.Context) error {
	if c.want == nil {
		return nil
	}
	if got, err := os.ReadFile(c.h.path()); err != nil || string(got) != string(c.want) {
		return fmt.Errorf("%s does not hold the accepted findings after the change", hostsecurity.File)
	}
	return nil
}

func cutOffSecurity(_ context.Context, st *securityState) error { return st.File.settleOnly(nil) }

// inverse writes the recorded file back, or removes it when the change created it, only while it is unchanged since.
func (h SecurityHost) inverse(prev json.RawMessage) (Plan, error) {
	var st securityState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	if err := hostsecurity.CheckID(st.ID); err != nil {
		return Plan{}, fmt.Errorf("the recorded finding cannot be restored: %w", err)
	}
	if err := checkFileState(st.File); err != nil || st.File.Path != h.path() {
		return Plan{}, fmt.Errorf("the recorded state of %s is not usable", hostsecurity.File)
	}
	restore, err := json.Marshal(st.File)
	if err != nil {
		return Plan{}, err
	}
	return Plan{
		Sentence: fmt.Sprintf("Take the change back: write %s as it was before, for the finding %q, if nobody changed it since.", hostsecurity.File, st.ID),
		Commands: []Command{{Argv: []string{stepFileRestore, st.File.Path}, Builtin: true, Secret: restore, SecretLabel: previousContentLabel}},
	}, nil
}
