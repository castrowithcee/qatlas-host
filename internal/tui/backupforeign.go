package tui

import (
	"strings"
	"time"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/backupforeign"
)

// maxForeignShown is how many found backups the page lists; 'qhost backup found' lists all.
const maxForeignShown = 5

// readForeignBackupsSystem looks for backups of restic and borg that qhost does not run, with the rights of the
// interface: what only root may read comes back as unreadable.
func readForeignBackupsSystem() backupforeign.Result { return backupforeign.Detect("/") }

var foreignTriggerTexts = map[string]kittui.TextID{
	backupforeign.TriggerTimer: textBkfTimer, backupforeign.TriggerCron: textBkfCron, backupforeign.TriggerConfigFile: textBkfConfig,
}

// backupForeignLines are the lines about the backups found that qhost does not run; none when there is nothing to say.
func (m *Model) backupForeignLines(width int) []string {
	r, t := &m.bk.reg, m.text
	res := r.foreign
	if !r.foreignRead || (len(res.Findings) == 0 && len(res.Unreadable) == 0) {
		return nil
	}
	out := []string{""}
	if n := len(res.Findings); n > 0 {
		out = append(out, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textBkfHead, n), width)...)
		for i, f := range res.Findings {
			if i == maxForeignShown {
				out = append(out, m.line(detailIndent, kittui.StyleHint, t.Lookup(textBkfMore, n-i), width))
				break
			}
			none := t.Lookup(textNoValue)
			repo, sched, last := orDefault(f.Repository, none), orDefault(f.Schedule, none), none
			if at, err := time.Parse(time.RFC3339, f.LastRun); err == nil {
				last = m.alertTime(at)
			}
			out = append(out, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textBkfItem, f.Tool, t.Lookup(foreignTriggerTexts[f.Trigger]), f.Source, repo, sched, last), width)...)
		}
		out = append(out, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textBkfNote), width)...)
	}
	if len(res.Unreadable) > 0 {
		out = append(out, m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textBkfUnreadable, strings.Join(res.Unreadable, ", ")), width)...)
	}
	return out
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
