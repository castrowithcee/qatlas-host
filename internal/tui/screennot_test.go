package tui

// notScreens are the IDs of the help table that cannot be opened as a screen of TestScreens, each with the reason. They
// have a help page, but no dialog or form carries them while the check runs.
var notScreens = map[string]string{
	"title:title.changeuser":   "only the heading of the list of changes of an account, a line of the page host/users/pick, never a title of a dialog",
	"title:title.conflictopen": "the title of a refusal that is shown on the message line only, so no dialog or form ever carries it",
	"title:title.hooklisten":   "the form of the receiver address is the page deployment/webhooks itself, a form of a tab page: helpScreens names the page, not the title",
	"title:title.promotepick":  "the title of the choice of the source, which is the screen detail/pick: helpScreens names the state of the page, not the title",
	"title:title.resolve":      "the title of refusals that tell their words without details, so they stand on the message line of the page and no dialog carries it",
}
