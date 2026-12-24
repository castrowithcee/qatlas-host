package tui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// The profile source is the one Git repository that profiles are taken from. The Profiles page shows it with the state
// of each layer whose profile came from there. Reading it is free for an administrator and goes to the host service.
// Setting, removing and reading it anew need root and run as `sudo qhost profile source …` after a question with the
// exact command, like the other changes of the host. Taking a file for a layer is a change of the host, see
// profilesourcetake.go.

// HostProfileSource reads the profile source of the host service.
type HostProfileSource interface {
	ProfileSource(ctx context.Context) (control.ProfileSourceResult, error)
	ProfileSourceFile(ctx context.Context, args control.ProfileSourceFileArgs) (control.ProfileSourceFileResult, error)
}

// ProfileSource implements HostProfileSource.
func (h *HostChannel) ProfileSource(ctx context.Context) (res control.ProfileSourceResult, err error) {
	err = client.Do(ctx, h.endpoint, client.CallTimeout, control.ProfileSourceCommand, nil, &res)
	return res, err
}

// ProfileSourceFile implements HostProfileSource.
func (h *HostChannel) ProfileSourceFile(ctx context.Context, args control.ProfileSourceFileArgs) (res control.ProfileSourceFileResult, err error) {
	err = client.Do(ctx, h.endpoint, client.CallTimeout, control.ProfileSourceFileCommand, args, &res)
	return res, err
}

const (
	actProfileSource       kittui.ActionID = "profilesource"
	actProfileSourceRemove kittui.ActionID = "profilesourceremove"
	actProfileTake         kittui.ActionID = "profiletake"
)

func profileSourceKeys() []kittui.Action {
	return []kittui.Action{act(actProfileSource, kittui.LevelLetter, textKeyProfileSource, "b"),
		act(actProfileSourceRemove, kittui.LevelLetter, textKeyProfileSourceEnd, "z"),
		act(actProfileTake, kittui.LevelLetter, textKeyProfileTake, "E")}
}

// sourceHints are the keys of the profile source: setting needs the host service, the others a source.
func (m *Model) sourceHints() []kittui.Hint {
	p := m.set.profilePage
	if p.host == nil || p.srcErr != nil {
		return nil
	}
	hints := []kittui.Hint{{Action: actProfileSource, Label: textKeyProfileSource, Priority: 3}}
	if !p.src.Set {
		return hints
	}
	hints = append(hints, kittui.Hint{Action: actFetch, Label: textKeyFetch, Priority: 3})
	if len(m.sourceFiles()) > 0 {
		hints = append(hints, kittui.Hint{Action: actProfileTake, Label: textKeyProfileTake, Priority: 3})
	}
	return append(hints, kittui.Hint{Action: actProfileSourceRemove, Label: textKeyProfileSourceEnd, Priority: 3, Button: kittui.ButtonDanger})
}

// sourceFiles are the files of the last state that fit as a stored profile.
func (m *Model) sourceFiles() []string {
	var out []string
	for _, f := range m.set.profilePage.src.Files {
		if f.Fits {
			out = append(out, f.Path)
		}
	}
	return out
}

// sourceAction opens the question or the form of a key of the profile source.
func (m *Model) sourceAction(id kittui.ActionID) tea.Cmd {
	switch id {
	case actProfileSource:
		f := m.newSettingsForm(formProfileSource, textTitleProfileSource, []kittui.FormField{
			textField("source", textFieldProfileSource, textHintProfileSource, "")})
		if f != nil {
			f.form.SetLead(textLeadProfileSource)
		}
		return m.openForm(f)
	case actProfileSourceRemove:
		m.askSourceRemove()
	case actFetch:
		m.askSourceFetch()
	case actProfileTake:
		return m.openForm(m.takeForm())
	}
	return nil
}

func (m *Model) submitSourceForm(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	switch f.kind {
	case formProfileSource:
		return m.submitProfileSource(f, strings.TrimSpace(v["source"].Text))
	case formProfileHostKey:
		return m.submitSourceHostKey(f, strings.TrimSpace(v["fingerprint"].Text))
	}
	return m.submitTake(f, v)
}

// profileSourceLines are the lines of the profile source above the layers; none where the interface cannot reach the host
// service.
func (m *Model) profileSourceLines(width int) []string {
	p, t := m.set.profilePage, m.text
	if p.host == nil {
		return nil
	}
	out := []string{m.heading(textSourceHeading, width)}
	switch {
	case p.srcErr != nil:
		out = append(out, m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textSourceUnreachable, m.serviceText(p.srcErr)), width)...)
	case !p.src.Set:
		out = append(out, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textSourceNone), width)...)
	default:
		out = append(out, m.sourceDetail(p.src, width)...)
	}
	return append(out, "")
}

func (m *Model) sourceDetail(res control.ProfileSourceResult, width int) []string {
	t := m.text
	kind := textSourceServer
	if res.Local {
		kind = textSourceFolder
	}
	out := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(kind, res.Source), width)
	if res.FetchedAt != nil {
		out = append(out, m.line(detailIndent, kittui.StyleText, t.Lookup(textSourceState, short(res.Commit), m.sourceTime(res.FetchedAt)), width))
	} else {
		out = append(out, m.line(detailIndent, kittui.StyleHint, t.Lookup(textSourceNotRead), width))
	}
	if res.Error != "" {
		out = append(out, m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(textSourceError, m.sourceTime(res.CheckedAt), res.Error), width)...)
	}
	misfit := 0
	for _, f := range res.Files {
		if !f.Fits {
			misfit++
		}
	}
	out = append(out, m.line(detailIndent, kittui.StyleText, t.Lookup(textSourceFiles, len(res.Files), misfit), width))
	if res.Skipped > 0 {
		out = append(out, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textSourceSkipped, res.Skipped), width)...)
	}
	if res.PublicKey != "" {
		out = append(out, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textSourceKey, res.PublicKey), width)...)
	}
	if res.HostKey != "" {
		out = append(out, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textSourceHostKey, res.HostKey), width)...)
	}
	return out
}

// sourceTime is the time of an attempt, or the word for none.
func (m *Model) sourceTime(at *time.Time) string {
	if at == nil {
		return m.text.Lookup(textNoValue)
	}
	return at.In(m.loc).Format(modifiedLayout)
}

// layerOriginLines say, under a layer, which control station proposed its profile, or which file of the source it came
// from, at which commit, and how that compares with the last state. A new state is the one that stands out.
func (m *Model) layerOriginLines(l profile.Layer, width int) []string {
	t := m.text
	if station := m.set.profilePage.stations[l]; station != "" {
		return m.wrapped(detailIndent+2, kittui.StyleHint, t.Lookup(textOriginStation, station), width)
	}
	for _, o := range m.set.profilePage.src.Layers {
		if o.Layer != string(l) {
			continue
		}
		state, style := t.Lookup(textStateUnknown), kittui.StyleHint
		switch {
		case o.State == control.ProfileLayerCurrent:
			state, style = t.Lookup(textStateCurrent), kittui.StyleOK
		case o.State == control.ProfileLayerNewer:
			state, style = t.Lookup(textStateNewer), kittui.StyleWarn
		case o.State == control.ProfileLayerGone:
			state, style = t.Lookup(textStateGone), kittui.StyleWarn
		case o.Problem != "":
			state = t.Lookup(textStateUnknownWhy, o.Problem)
		}
		return m.wrapped(detailIndent+2, style, t.Lookup(textOrigin, o.Path, short(o.Commit), state), width)
	}
	return nil
}
