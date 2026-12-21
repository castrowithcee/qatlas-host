package station

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestTheSourceStartsTheStackOnlyWithTheProofOfTheTarget(t *testing.T) {
	t.Run("a rejected import ends with the proof", func(t *testing.T) {
		m := newMove(t, control.EngineSystem)
		m.proposed()
		m.b.Decide(m.args.ID, control.ProposalRejected)
		st := m.step()
		if st.Source.State != control.HandoverReturning || st.Target.State != control.HandoverRejected {
			t.Fatalf("stand %+v", st)
		}
		m.wantStack(true, 1)
		for where, text := range map[string]string{"an answer": m.seen.String(), "the log": m.log.String()} {
			if strings.Contains(text, "proof") {
				t.Errorf("%s names a proof", where)
			}
		}
	})
	t.Run("an end without proof, while the import is proposed", func(t *testing.T) {
		m := newMove(t, control.EngineSystem)
		m.proposed()
		if got := m.a.EndWithoutProof(m.args.ID); got != control.HandoverNeedsAdmin {
			t.Fatalf("the source is %s", got)
		}
		m.wantStack(false, 0)
		if st := m.show(); st.Target.State != control.HandoverImportProposed || st.Source.State != control.HandoverNeedsAdmin {
			t.Fatalf("stand %+v", st)
		}
	})
}
