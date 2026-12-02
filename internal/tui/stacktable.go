package tui

import (
	"strconv"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// stackColumns are the columns of the Stacks area; tones colours a cell by its text.
func stackColumns(t kittui.Translator, tones map[string]kittui.TextStyle) []kittui.Column {
	short := func(pairs ...kittui.TextID) map[string]string {
		m := map[string]string{}
		for i := 0; i+1 < len(pairs); i += 2 {
			if long, s := t.Lookup(pairs[i]), t.Lookup(pairs[i+1]); long != s {
				m[long] = s
			}
		}
		return m
	}
	tone := func(cell string) kittui.TextStyle {
		if t, ok := tones[cell]; ok {
			return t
		}
		return kittui.StyleText
	}
	return []kittui.Column{
		{Title: textColStack},
		{Title: textColCurrent},
		{Title: textColAvailable, Short: short(textAvailError, textAvailErrorS, textAvailNotComparable, textAvailNotComparableS)},
		{Title: textColMode, Optional: true, Tone: tone},
		{Title: textColState, Tone: tone, Short: short(textStateRollbackPause, textStateRollbackPauseS,
			textStateCtrFailed, textStateCtrFailedS, textStateRepairHalted, textStateRepairHaltedS, textStatePending, textStatePendingS, textStateNotDeployed, textStateNotDeployedS,
			textStateUnreadable, textStateUnreadableS, textStateNeedsDirs, textStateNeedsDirsS, textStateFailed, textStateFailedS, textStateNotReady, textStateNotReadyS)},
		{Title: textColLastRun, Optional: true, Tone: tone},
		{Title: textColFindings, Flex: true, Tone: tone},
	}
}

// itemIDs gives every row a list ID that holds no control character. Names that escape to the same text get a
// counter, so no row is lost.
func itemIDs(rows []stackRow) []kittui.ItemID {
	names := make([]string, len(rows))
	for i, r := range rows {
		names[i] = r.name
	}
	ids := uniqueIDs(names)
	// A name that two engines have gets the engine in its ID, so the ID names one stack of one engine.
	count := map[string]int{}
	for _, r := range rows {
		count[r.name]++
	}
	var dup []string
	var at []int
	for i, r := range rows {
		if count[r.name] > 1 {
			dup, at = append(dup, r.engine+"\x00"+r.name), append(at, i)
		}
	}
	for j, id := range uniqueIDs(dup) {
		ids[at[j]] = id
	}
	return ids
}

// uniqueIDs is itemIDs for any names.
func uniqueIDs(names []string) []kittui.ItemID {
	ids := make([]kittui.ItemID, len(names))
	used := map[kittui.ItemID]bool{}
	for i, name := range names {
		base := kittui.Escape(name)
		id := kittui.ItemID(base)
		for n := 2; used[id] || id == ""; n++ {
			id = kittui.ItemID(base + "#" + strconv.Itoa(n))
		}
		used[id] = true
		ids[i] = id
	}
	return ids
}
