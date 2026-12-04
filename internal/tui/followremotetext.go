package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of following the remote of a stack folder.
const (
	textKeyFollow         kittui.TextID = "key.follow"
	textTitleFollow       kittui.TextID = "title.follow"
	textFollowNone        kittui.TextID = "follow.none"
	textAskFollowPreview  kittui.TextID = "ask.followpreview"
	textWhatFollowPreview kittui.TextID = "what.followpreview"
	textAskFollow         kittui.TextID = "ask.follow"
	textWhatFollow        kittui.TextID = "what.follow"
	textFollowCommit      kittui.TextID = "follow.commit"
	textFollowMore        kittui.TextID = "follow.more"
	textFollowRedeploy    kittui.TextID = "follow.redeploy"
	textDoneFollowed      kittui.TextID = "done.followed"
)

func followEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyFollow:         "follow remote",
		textTitleFollow:       "Follow the remote",
		textFollowNone:        "The working copy of %s has no commits its remote lacks.",
		textAskFollowPreview:  "Show what following the remote of %s would do?",
		textWhatFollowPreview: "The working copy has commits the remote branch lacks. Nothing changes yet.",
		textAskFollow:         "Follow the remote of %[2]s and leave %[1]d local commit(s) behind?",
		textWhatFollow: "The commits are kept under a ref of their own and the branch moves to the remote commit. Changes that are not " +
			"committed stay. Afterwards the next poll deploys the stacks named below again.",
		textFollowCommit:   "%s %s (%s)",
		textFollowMore:     "More local commits than are listed.",
		textFollowRedeploy: "Deployed again: %s",
		textDoneFollowed:   "%s follows its remote again. The local commits are kept under this ref:",
	}
}

func followGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyFollow:         "Remote folgen",
		textTitleFollow:       "Dem Remote folgen",
		textFollowNone:        "Die Arbeitskopie von %s hat keine Commits, die ihr Remote nicht hat.",
		textAskFollowPreview:  "Zeigen, was das Folgen des Remotes von %s täte?",
		textWhatFollowPreview: "Die Arbeitskopie hat Commits, die dem Remote-Zweig fehlen. Noch ändert sich nichts.",
		textAskFollow:         "Dem Remote von %[2]s folgen und %[1]d lokale(n) Commit(s) zurücklassen?",
		textWhatFollow: "Die Commits bleiben unter einem eigenen Ref erhalten, und der Zweig wechselt auf den Remote-Commit. Nicht " +
			"committete Änderungen bleiben. Danach rollt der nächste Abruf die unten genannten Stacks neu aus.",
		textFollowCommit:   "%s %s (%s)",
		textFollowMore:     "Mehr lokale Commits, als aufgelistet sind.",
		textFollowRedeploy: "Neu ausgerollt: %s",
		textDoneFollowed:   "%s folgt wieder seinem Remote. Die lokalen Commits liegen unter diesem Ref:",
	}
}
