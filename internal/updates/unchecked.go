package updates

import (
	"time"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// Unchecked returns, for each stack of list that CheckHinted did not finish because its context ended, a check
// whose variables failed with the timeout text, so Transient takes them for failures worth asking again. A stack
// CheckHinted skips (unreadable or deploy-only) and one already in done are left out.
func Unchecked(list []stacks.Stack, done map[string]engine.UpdateCheck, at time.Time) map[string]engine.UpdateCheck {
	out := map[string]engine.UpdateCheck{}
	for _, st := range list {
		if _, ok := done[st.Name]; ok || st.Err != nil || st.EnvErr != nil {
			continue
		}
		check := engine.UpdateCheck{Checked: at.UTC()}
		seen := map[[2]string]bool{}
		for _, img := range st.Images {
			key := [2]string{img.Var, img.Image}
			if seen[key] || len(check.Items) == engine.MaxUpdateItems {
				continue
			}
			seen[key] = true
			check.Items = append(check.Items, engine.UpdateItem{
				Variable: clip(img.Var), Image: clip(img.Image), Current: clip(img.Value),
				Status: engine.UpdateError, Error: textTimeout,
			})
		}
		out[st.Name] = check
	}
	return out
}
