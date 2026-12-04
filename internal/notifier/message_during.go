package notifier

// duringPhrase names the work of another stack that went on when the monitor found the event, empty for an
// event without one. The link is in time only, so it never says "because".
func duringPhrase(ev Event) string {
	switch {
	case ev.DuringStack == "":
		return ""
	case ev.DuringRun != "":
		return "during the run " + ev.DuringRun + " of stack " + ev.DuringStack
	}
	return "during the action " + ev.DuringAction + " of stack " + ev.DuringStack
}

// duringText is the line a message adds for the work of another stack, none without one.
func duringText(ev Event) []string {
	if p := duringPhrase(ev); p != "" {
		return []string{"Found " + p + "."}
	}
	return nil
}

// duringGroups gives each stack the group of its first event: the work it was found during, "" for none.
func duringGroups(ps []pending) map[string]string {
	g := map[string]string{}
	for _, p := range ps {
		if _, ok := g[p.ev.Stack]; !ok {
			g[p.ev.Stack] = duringPhrase(p.ev)
		}
	}
	return g
}
