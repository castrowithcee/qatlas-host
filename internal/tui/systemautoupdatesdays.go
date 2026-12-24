package tui

import (
	"strings"
	"time"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The days of the automatic updates in words, for the sentences of Host > Updates.

const (
	textDaysDaily    kittui.TextID = "autoupdates.days.daily"
	textDaysWeekdays kittui.TextID = "autoupdates.days.weekdays"
	textDaysExcept   kittui.TextID = "autoupdates.days.except"
	textDaysOn       kittui.TextID = "autoupdates.days.on"
	textDaysAnd      kittui.TextID = "autoupdates.days.and"
)

// longDayTexts are the full names of the weekdays, Sunday first like time.Weekday.
var longDayTexts = [...]kittui.TextID{"autoupdates.day.sun", "autoupdates.day.mon", "autoupdates.day.tue",
	"autoupdates.day.wed", "autoupdates.day.thu", "autoupdates.day.fri", "autoupdates.day.sat"}

// dayPhrase says the days of a schedule as part of a sentence. A list with a word that is no weekday stays as given.
func (m *Model) dayPhrase(days []string) string {
	var on [7]bool
	for _, d := range days {
		wd, ok := dayWords[d]
		if !ok {
			return m.dayList(days)
		}
		on[wd] = true
	}
	var named, missing []string
	for i := range on {
		wd := (time.Monday + time.Weekday(i)) % 7
		if on[wd] {
			named = append(named, m.text.Lookup(longDayTexts[wd]))
		} else {
			missing = append(missing, m.text.Lookup(longDayTexts[wd]))
		}
	}
	switch {
	case len(missing) == 0:
		return m.text.Lookup(textDaysDaily)
	case len(named) == 0:
		return m.dayList(days)
	case len(named) == 5 && !on[time.Saturday] && !on[time.Sunday]:
		return m.text.Lookup(textDaysWeekdays)
	case len(missing) <= 2:
		return m.text.Lookup(textDaysExcept, m.andList(missing))
	}
	return m.text.Lookup(textDaysOn, m.andList(named))
}

// andList joins words as a sentence does: commas, and "and" before the last one.
func (m *Model) andList(words []string) string {
	last := len(words) - 1
	if last == 0 {
		return words[0]
	}
	return m.text.Lookup(textDaysAnd, strings.Join(words[:last], ", "), words[last])
}

func autoDaysEnglish() map[kittui.TextID]string {
	return dayTexts("daily", "on weekdays", "daily except %s", "on %s", "%s and %s",
		"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday")
}

func autoDaysGerman() map[kittui.TextID]string {
	return dayTexts("täglich", "werktags", "täglich außer %s", "jeden %s", "%s und %s",
		"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag")
}

func dayTexts(daily, weekdays, except, on, and string, names ...string) map[kittui.TextID]string {
	out := map[kittui.TextID]string{textDaysDaily: daily, textDaysWeekdays: weekdays, textDaysExcept: except,
		textDaysOn: on, textDaysAnd: and}
	for i, n := range names {
		out[longDayTexts[i]] = n
	}
	return out
}
