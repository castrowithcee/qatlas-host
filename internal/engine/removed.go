package engine

// stopAfterRemoval returns the stop mark of a stack that is no longer listed. The mark ends with the stack when its
// folder is really gone, so that the stack runs again when it reappears; a stack whose folder is still there, unreadable
// or under a new name, keeps it. A stack that is only stopped is listed and never gets here.
func stopAfterRemoval(stopped *Hold, folder string, unreadable map[string]bool, renamed map[string]string) *Hold {
	if unreadable[folder] || renamed[folder] != "" {
		return stopped
	}
	return nil
}
