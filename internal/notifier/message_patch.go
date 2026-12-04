package notifier

// patchMessage writes the notification of a patch-available event: one line per service.
func patchMessage(ev Event) (string, []string) {
	var text []string
	for _, p := range ev.Patches {
		text = append(text, p.Service+" ("+p.Image+"): "+p.Current+" -> "+p.Available)
	}
	return "Patch available for stack " + ev.Stack, text
}
