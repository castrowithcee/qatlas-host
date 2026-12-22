package tui

import (
	"encoding/json"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// A target can use a repository that qhost made before, such as that of a lost host: the first form chooses it, and the
// last one asks for its key, typed once and never shown, instead of showing a new one.

// formBackupAttachKey asks for the key of the repository that exists.
const formBackupAttachKey formKind = 940

// The choices of the first form: a new repository or one that exists.
const (
	bkRepoNew      = "new"
	bkRepoExisting = "existing"
)

// actBackupSnapshots reads the snapshots of the marked target. s is taken on the page, and browsing is what follows.
const actBackupSnapshots kittui.ActionID = "bksnapshots"

func backupRepoField() kittui.FormField {
	return kittui.FormField{ID: "repository", Kind: kittui.FieldChoice, Label: textFieldBkRepo, Hint: textHintBkRepo, Choices: []kittui.Choice{
		choice(bkRepoNew, textBkRepoNew), choice(bkRepoExisting, textBkRepoExisting)}}
}

func (m *Model) backupAttachKeyForm(d backupDraft) *settingsForm {
	f := m.newSettingsForm(formBackupAttachKey, textTitleBkAttachKey, []kittui.FormField{maskedField("key", textFieldBkKey, textHintBkAttachKey)})
	if f != nil {
		f.form.SetLead(textLeadBkAttachKey)
		f.titleArg, f.bk = d.name, &d
	}
	return f
}

// submitBackupAttachKey checks the form of the key as the action will, then asks the change. The form closes with the
// question. A target that was set up shows its snapshots.
func (m *Model) submitBackupAttachKey(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	d, t := f.bk, m.text
	in := backuptarget.Input{Key: v["key"].Text, Access: d.access}
	secret, err := json.Marshal(in)
	if err == nil {
		_, err = backuptarget.ParseExistingInput(secret)
	}
	if err != nil {
		zeroAll(secret)
		f.problem(err.Error(), t.Lookup(textFormFix))
		return nil
	}
	name := d.name
	a := hostAsk{id: hostchange.ActionBackupAttachTarget, args: append([]string{name}, d.target.Args()...), secret: secret,
		mask:     append(in.Secrets(), secretLines([]byte(d.access.PrivateKey))...),
		question: t.Lookup(textAskBkAttach, name, kittui.Escape(d.target.Repository())), note: t.Lookup(textNoteBkAttach),
		then: func(applied bool) tea.Cmd {
			if !applied {
				return m.readBackupTargets()
			}
			if m.guideShown() {
				return tea.Batch(m.readBackupTargets(), m.guideTargetAdded(name))
			}
			return tea.Batch(m.readBackupTargets(), m.runSudo(targetSnapshotsArgs(name), m.showTargetSnapshots(name)))
		}}
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}

// targetSnapshots is the list of the snapshots of every host in the repository of a target, as it was read now.
type targetSnapshots struct {
	target string
	at     time.Time
	list   []control.HostBackupSnapshot
	others []string
}

func targetSnapshotsArgs(name string) []string {
	return []string{"backup", "target", "snapshots", "--confirm", "--output", "json", "--", name}
}

// askTargetSnapshots asks to read the snapshots of a target. Only root decrypts its key, so it runs through sudo.
func (m *Model) askTargetSnapshots(name string) {
	t := m.text
	m.askSudo(sudoAsk{title: textTitleBkSnapshots, question: t.Lookup(textAskBkSnapshots, name), consequence: t.Lookup(textWhatBkSnapshots),
		args: targetSnapshotsArgs(name), done: m.showTargetSnapshots(name)})
}

// targetReport is what the command that reads the snapshots of a target prints.
type targetReport struct {
	Result    string                       `json:"result"`
	Error     string                       `json:"error"`
	Snapshots []control.HostBackupSnapshot `json:"snapshots"`
	Others    []string                     `json:"other_hosts"`
}

// snapshotsReport reads the report, or says why there is none.
func snapshotsReport(r sudoRun) (rep targetReport, why string) {
	if r.decode(&rep) && rep.Result == hostchange.ResultApplied && r.code == "" {
		return rep, ""
	}
	if rep.Error != "" {
		return rep, kittui.Escape(rep.Error)
	}
	return rep, r.problem
}

// showTargetSnapshots shows the snapshots of the report on the page of the regular backup, whose actions then act on
// them, until the page is read again.
func (m *Model) showTargetSnapshots(name string) func(sudoRun) tea.Cmd {
	return func(r sudoRun) tea.Cmd {
		rep, why := snapshotsReport(r)
		if why != "" {
			m.hostNotice(m.text.Lookup(textBkSnapshotsFailed, name), []kittui.DialogLine{{Text: why, Style: kittui.StyleWarn}})
			return nil
		}
		m.bk.reg.shown = &targetSnapshots{target: name, at: m.now(), list: rep.Snapshots, others: rep.Others}
		m.bk.page = bkRegular
		m.fillBackupSnapshots()
		return m.readBackupRegular()
	}
}

// listed is the target whose snapshots the page lists and the snapshots: those read from a target, otherwise those the
// last run of the regular backup saw.
func (r *regularBackup) listed() (target string, list []control.HostBackupSnapshot) {
	if r.shown != nil {
		return r.shown.target, r.shown.list
	}
	if !r.read || r.err != nil {
		return "", r.res.Snapshots
	}
	return r.res.Target, r.res.Snapshots
}

// severalHosts tells whether the list needs the host of each snapshot: a snapshot restored from another host would
// bring its files here.
func (r *regularBackup) severalHosts() bool {
	_, list := r.listed()
	for _, s := range list {
		if s.Host != list[0].Host {
			return true
		}
	}
	return r.shown != nil && len(r.shown.others) > 0
}

// shownHead says which target the list was read from and warns about the snapshots of other hosts.
func (m *Model) shownHead(width int) []string {
	s, t := m.bk.reg.shown, m.text
	out := append([]string{""}, m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textBkSnapshotsOf, s.target, m.alertTime(s.at)), width)...)
	if len(s.others) > 0 {
		out = append(out, m.wrapped(detailMargin, kittui.StyleWarn, t.Lookup(textBkOtherHosts, kittui.Escape(strings.Join(s.others, ", "))), width)...)
	}
	return out
}
