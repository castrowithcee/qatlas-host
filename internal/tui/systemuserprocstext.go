package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of ending the processes of a user while locking or deleting. Names come in as arguments.
const (
	textTitleLockUser  kittui.TextID = "title.lockuser"
	textLeadLockUser   kittui.TextID = "lead.lockuser"
	textFieldSessions  kittui.TextID = "field.sessions"
	textHintSessions   kittui.TextID = "hint.sessions"
	textSessionsKeep   kittui.TextID = "sessions.keep"
	textSessionsEnd    kittui.TextID = "sessions.end"
	textAskLockEnd     kittui.TextID = "ask.lockend"
	textAskDeleteChain kittui.TextID = "ask.deletechain"
	textProcessesEnd   kittui.TextID = "host.processes.end"
	textProcessesMore  kittui.TextID = "host.processes.more"
)

func userProcsEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textTitleLockUser:  "Lock user",
		textLeadLockUser:   "This user has running processes. Locking keeps them running until they end.",
		textFieldSessions:  "Running sessions",
		textHintSessions:   "keep them open, or end all processes of the user after the lock; ending cannot be undone",
		textSessionsKeep:   "keep them open",
		textSessionsEnd:    "end them",
		textAskLockEnd:     "Lock %s and end all of its processes.",
		textAskDeleteChain: "Lock %s and end its running processes first, which cannot be undone. %s",
		textProcessesEnd:   "Processes to end (%d), first by logout, then with SIGTERM:",
		textProcessesMore:  "and %d more",
	}
}

func userProcsGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textTitleLockUser:  "Benutzer sperren",
		textLeadLockUser:   "Dieser Benutzer hat laufende Prozesse. Sperren lässt sie weiterlaufen, bis sie enden.",
		textFieldSessions:  "Laufende Sitzungen",
		textHintSessions:   "offen lassen oder nach dem Sperren alle Prozesse des Benutzers beenden; das Beenden lässt sich nicht rückgängig machen",
		textSessionsKeep:   "offen lassen",
		textSessionsEnd:    "beenden",
		textAskLockEnd:     "%s sperren und alle Prozesse beenden.",
		textAskDeleteChain: "%s zuerst sperren und die laufenden Prozesse beenden, was sich nicht rückgängig machen lässt. %s",
		textProcessesEnd:   "Zu beendende Prozesse (%d), zuerst per Abmeldung, dann mit SIGTERM:",
		textProcessesMore:  "und %d weitere",
	}
}
