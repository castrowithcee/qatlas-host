package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of Overview > Proposals.
const (
	textTabProposalsCount kittui.TextID = "inbox.tab.count"
	textColArea           kittui.TextID = "inbox.col.area"
	textInboxEmpty        kittui.TextID = "inbox.empty"
	textInboxNoMatch      kittui.TextID = "inbox.nomatch"
	textInboxFiltered     kittui.TextID = "inbox.filtered"
	textInboxHostDown     kittui.TextID = "inbox.hostdown"
	textInboxDeployDown   kittui.TextID = "inbox.deploydown"
	textInboxDeployFailed kittui.TextID = "inbox.deployfailed"
	textInboxEngineDown   kittui.TextID = "inbox.enginedown"
	textPropNoneLeft      kittui.TextID = "inbox.noneleft"
	textKeyPropFilter     kittui.TextID = "key.propfilter"
	textTitlePropFilter   kittui.TextID = "title.propfilter"
	textChoiceAll         kittui.TextID = "inbox.choice.all"
	textFieldPropArea     kittui.TextID = "inbox.field.area"
	textHintPropArea      kittui.TextID = "inbox.hint.area"
	textFieldPropSender   kittui.TextID = "inbox.field.sender"
	textHintPropSender    kittui.TextID = "inbox.hint.sender"
)

func inboxEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textTabProposalsCount: "Proposals (%d)",
		textColArea:           "area",
		textInboxEmpty:        "No proposals: people and agents without root submit them with 'qhost proposal submit', and control stations send them.",
		textInboxNoMatch:      "No proposal matches the filter.",
		textInboxFiltered:     "Filter: %s",
		textInboxHostDown:     "Host service: %s",
		textInboxDeployDown:   "The deploy service does not answer, so its proposals may be missing or old.",
		textInboxDeployFailed: "Deploy service: %s",
		textInboxEngineDown:   "The deploy service %s does not answer, its proposals are missing: %s",
		textPropNoneLeft:      "No open proposal is left.",
		textKeyPropFilter:     "filter",
		textTitlePropFilter:   "Filter proposals",
		textChoiceAll:         "All",
		textFieldPropArea:     "Area",
		textHintPropArea:      "Show the proposals of this area only.",
		textFieldPropSender:   "From",
		textHintPropSender:    "Show the proposals of this user or control station only.",
	}
}

func inboxGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textTabProposalsCount: "Vorschläge (%d)",
		textColArea:           "Bereich",
		textInboxEmpty:        "Keine Vorschläge: Menschen und Agenten ohne Root reichen sie mit „qhost proposal submit“ ein, und Leitstellen senden sie.",
		textInboxNoMatch:      "Kein Vorschlag passt zum Filter.",
		textInboxFiltered:     "Filter: %s",
		textInboxHostDown:     "Host-Dienst: %s",
		textInboxDeployDown:   "Der Deploy-Dienst antwortet nicht. Seine Vorschläge fehlen vielleicht oder sind alt.",
		textInboxDeployFailed: "Deploy-Dienst: %s",
		textInboxEngineDown:   "Der Deploy-Dienst %s antwortet nicht, seine Vorschläge fehlen: %s",
		textPropNoneLeft:      "Kein offener Vorschlag mehr.",
		textKeyPropFilter:     "filtern",
		textTitlePropFilter:   "Vorschläge filtern",
		textChoiceAll:         "Alle",
		textFieldPropArea:     "Bereich",
		textHintPropArea:      "Nur die Vorschläge dieses Bereichs zeigen.",
		textFieldPropSender:   "Von",
		textHintPropSender:    "Nur die Vorschläge dieses Benutzers oder dieser Leitstelle zeigen.",
	}
}
