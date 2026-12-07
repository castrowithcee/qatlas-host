package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// formSchedule is the page of the schedule: it is the form of the schedule itself.
const formSchedule formKind = formFileCopy + 1

// deploymentPlace is the place of the schedule the window of the deploy services follows.
func (m *Model) deploymentPlace() SchedulePlace {
	for _, p := range m.set.sched.Places {
		if p.Name == placeDeployment {
			return p
		}
	}
	return SchedulePlace{}
}

// scheduleForm is the form of the schedule, filled from what the page read; nil while it cannot be read.
func (m *Model) scheduleForm() *settingsForm {
	if !m.scheduleReadable() {
		return nil
	}
	s, dep := m.set.sched, m.deploymentPlace()
	return m.newSettingsForm(formSchedule, textTitleSchedule, []kittui.FormField{
		textField("anchor", textFieldAnchor, textHintAnchor, s.Places[0].Start),
		textField("gap", textFieldGap, textHintGap, s.Gap),
		textField("days", textFieldDays, textHintScheduleDays, strings.Join(dep.Days, ",")),
		textField("duration", textFieldDuration, textHintScheduleLen, dep.Duration),
		textField("zone", textFieldZone, textHintZone, s.Zone),
	})
}

// scheduleLinesPage are the lines of the schedule page while it has no form: why it shows nothing yet, or the
// schedule or the reason it cannot be read.
func (m *Model) scheduleLinesPage(width int) []string {
	if p := m.set.schedPart; !p.loaded || p.err != nil {
		return m.partLines(p, width)
	}
	return m.scheduleLines(width)
}

// submitWindowOrSchedule submits the window form or the schedule form, which are both about when the host works.
func (m *Model) submitWindowOrSchedule(f *settingsForm, text func(string) string) tea.Cmd {
	if f.kind == formSchedule {
		return m.submitSchedule(f, text)
	}
	return m.submitWindow(f, text)
}

// submitSchedule asks for the parts of the schedule that differ from the saved one.
func (m *Model) submitSchedule(f *settingsForm, text func(string) string) tea.Cmd {
	s, dep := m.set.sched, m.deploymentPlace()
	var args ScheduleSetArgs
	var details []string
	for _, part := range []struct {
		value, current string
		set            *string
		label          kittui.TextID
	}{{text("anchor"), s.Places[0].Start, &args.Anchor, textFieldAnchor}, {text("gap"), s.Gap, &args.Gap, textFieldGap},
		{text("duration"), dep.Duration, &args.Duration, textFieldDuration}, {text("zone"), s.Zone, &args.Zone, textFieldZone}} {
		if part.value != "" && part.value != part.current {
			*part.set = part.value
			details = append(details, m.changeLine(part.label, part.current, part.value))
		}
	}
	if want := splitList(text("days")); len(want) > 0 && strings.Join(want, ",") != strings.Join(dep.Days, ",") {
		args.Days = want
		details = append(details, m.changeLine(textFieldDays, m.dayList(dep.Days), m.dayList(want)))
	}
	if len(details) == 0 {
		f.problem(m.text.Lookup(textProblemNoChange), m.text.Lookup(textFormFix))
		return nil
	}
	m.askSetting(settingChange{title: textTitleSchedule, question: m.text.Lookup(textAskSchedule),
		consequence: m.text.Lookup(textWhatSchedule), details: details, op: opWindowSet,
		direct: func(b Backend) (any, error) {
			info, err := b.ScheduleSet(m.ctx, args)
			return scheduleDone{info}, err
		},
		args: scheduleSetArgv(args), decode: decodeSchedule})
	return nil
}
