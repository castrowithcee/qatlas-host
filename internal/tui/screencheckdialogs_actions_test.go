package tui

// actionDialogCases are the confirmations of the stack actions, each opened by the key of its action on the list.
func actionDialogCases() []screenCase {
	var cases []screenCase
	for _, a := range []struct{ id, key string }{
		{"check", "G"}, {"checkall", "K"}, {"deploy", "a"}, {"pause", "p"}, {"pin", "y"}, {"stackrestart", "ctrl+r"},
		{"stackstart", "s"}, {"stackstop", "S"}, {"stackupdate", "u"}, {"unpause", "P"}, {"unpin", "Y"},
	} {
		cases = append(cases, screenCase{id: "action:" + a.id, window: true, open: pressKeys(a.key)})
	}
	// Resume is offered for the stack that is paused after a rollback, the third one below the first.
	return append(cases, screenCase{id: "action:resume", window: true, open: pressKeys("down", "down", "down", "g")})
}
