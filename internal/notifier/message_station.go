package notifier

import "strings"

// EventStationAction is an action a control station ran on this host without an approval, by a permission an
// administrator gave it. Only the channels of the host select it; it comes from the host service once for each order,
// after its run ended, also when that failed or broke off.
const EventStationAction = "station-action"

const (
	// CauseActionFailed is a station-action that did not succeed.
	CauseActionFailed = "action-failed"
	// CauseActionUnclear is a station-action whose run broke off, so it may have happened or not.
	CauseActionUnclear = "action-unclear"
)

var stationActionStates = map[string]string{"": "done", CauseActionFailed: "failed", CauseActionUnclear: "unclear"}

func stationActionMessage(ev Event) (string, []string) {
	what := strings.TrimSpace(ev.Action + " " + ev.Unit)
	text := map[string]string{
		"":                 "The control station " + ev.Station + " ran " + what + " without an approval, as you permitted it.",
		CauseActionFailed:  "The control station " + ev.Station + " started " + what + " without an approval, as you permitted it, and it failed.",
		CauseActionUnclear: "The control station " + ev.Station + " started " + what + " without an approval, as you permitted it. The run broke off, so it is unclear whether it happened. It does not run again.",
	}[ev.Cause]
	lines := []string{text}
	if ev.JournalID != "" {
		lines = append(lines, "Change: "+ev.JournalID)
	}
	return "Control station " + ev.Station + ": " + what + " " + stationActionStates[ev.Cause],
		append(lines, "Time: "+utc(ev.Time))
}

// stationActionState is the state cell of a station-action event in a digest.
func stationActionState(ev Event) string {
	return ev.Action + " by control station " + ev.Station + ": " + stationActionStates[ev.Cause]
}
