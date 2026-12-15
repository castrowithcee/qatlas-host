package engine

import "fmt"

// stopAfterRemoval returns the stop mark of a stack that is no longer listed. The mark ends with the stack when its
// folder is really gone, so that the stack runs again when it reappears; a stack whose folder is still there, unreadable
// or under a new name, keeps it. A stack that is only stopped is listed and never gets here.
func stopAfterRemoval(stopped *Hold, folder string, unreadable map[string]bool, renamed map[string]string) *Hold {
	if unreadable[folder] || renamed[folder] != "" {
		return stopped
	}
	return nil
}

// removedFinding is the finding of a stack that is no longer listed. A stack without a deployed commit has nothing
// on the engine qhost put there, which is also what a removal with 'qhost stack remove' leaves.
func (e *Engine) removedFinding(cur StackState, name string, unreadable map[string]bool, renamed map[string]string) Finding {
	folder := cur.folder(name)
	if to := renamed[folder]; to != "" && cur.Deployed != "" {
		return Finding{Kind: FindingProjectRenamed, Detail: e.text(fmt.Sprintf(
			"the folder %s is now project %s; this project is not stopped or removed", folder, to))}
	}
	detail := "the folder is gone from the repository; nothing is stopped or removed"
	switch {
	case unreadable[folder]:
		detail = "the stack cannot be read; nothing is stopped or removed"
	case cur.Deployed == "":
		detail = "the folder is gone from the repository and no deployment of the stack is recorded; its runs are kept"
	}
	return Finding{Kind: FindingRemoved, Detail: detail}
}
