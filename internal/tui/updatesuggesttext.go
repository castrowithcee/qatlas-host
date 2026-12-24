package tui

import (
	"maps"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The texts of the proposals, previews and templates of the update rules form.
const (
	textSuggestMark         kittui.TextID = "suggest.mark"
	textSuggestTake         kittui.TextID = "suggest.take"
	textSuggestRepoSentence kittui.TextID = "suggest.reposentence"
	textSuggestUnavailable  kittui.TextID = "suggest.unavailable"

	textPreviewWait        kittui.TextID = "preview.wait"
	textPreviewInvalid     kittui.TextID = "preview.invalid"
	textPreviewFailed      kittui.TextID = "preview.failed"
	textPreviewNoAnswer    kittui.TextID = "preview.noanswer"
	textPreviewNoTags      kittui.TextID = "preview.notags"
	textPreviewTags        kittui.TextID = "preview.tags"
	textPreviewMore        kittui.TextID = "preview.more"
	textPreviewSelected    kittui.TextID = "preview.selected"
	textPreviewNoSelection kittui.TextID = "preview.noselection"

	textTemplateField  kittui.TextID = "field.template"
	textTemplateHint   kittui.TextID = "hint.template"
	textTemplateNone   kittui.TextID = "template.none"
	textTemplateSemver kittui.TextID = "template.semver"
	textTemplateCalver kittui.TextID = "template.calver"
	textTemplatePrefix kittui.TextID = "template.prefix"
	textTemplateSuffix kittui.TextID = "template.suffix"
)

func suggestEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textSuggestMark:         "suggestion",
		textSuggestTake:         "{edit} takes it over as an entry. It counts only once the form is saved.",
		textSuggestRepoSentence: "The repository is named by the image label of the running version.",
		textSuggestUnavailable:  "No suggestions: %s",

		textPreviewWait:        "Looking up the tags…",
		textPreviewInvalid:     "No preview yet: this is not a valid regular expression.",
		textPreviewFailed:      "No preview: %s",
		textPreviewNoAnswer:    "the service did not answer for this variable",
		textPreviewNoTags:      "No tag matches this pattern.",
		textPreviewTags:        "Matching tags, newest first: %s",
		textPreviewMore:        ", and %d more",
		textPreviewSelected:    "Qatlas Host would choose: %s",
		textPreviewNoSelection: "Qatlas Host would not choose a version.",

		textTemplateField:  "Template",
		textTemplateHint:   "fills the pattern, which you can edit afterwards",
		textTemplateNone:   "choose to fill the pattern",
		textTemplateSemver: "SemVer (1.2.3)",
		textTemplateCalver: "CalVer (2025.11.2)",
		textTemplatePrefix: "With prefix (v1.2.3)",
		textTemplateSuffix: "With ending (1.2.3-alpine)",
	}
}

func suggestGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textSuggestMark:         "Vorschlag",
		textSuggestTake:         "{edit} übernimmt ihn als Eintrag. Er gilt erst, wenn das Formular gespeichert ist.",
		textSuggestRepoSentence: "Das Repository nennt das Image-Label der laufenden Version.",
		textSuggestUnavailable:  "Keine Vorschläge: %s",

		textPreviewWait:        "Die Tags werden abgefragt…",
		textPreviewInvalid:     "Noch keine Vorschau: Das ist kein gültiger regulärer Ausdruck.",
		textPreviewFailed:      "Keine Vorschau: %s",
		textPreviewNoAnswer:    "der Dienst hat zu dieser Variable nicht geantwortet",
		textPreviewNoTags:      "Kein Tag passt zu diesem Muster.",
		textPreviewTags:        "Passende Tags, neueste zuerst: %s",
		textPreviewMore:        " und %d weitere",
		textPreviewSelected:    "Qatlas Host würde wählen: %s",
		textPreviewNoSelection: "Qatlas Host würde keine Version wählen.",

		textTemplateField:  "Vorlage",
		textTemplateHint:   "füllt das Muster, das du danach ändern kannst",
		textTemplateNone:   "wählen, um das Muster zu füllen",
		textTemplateSemver: "SemVer (1.2.3)",
		textTemplateCalver: "CalVer (2025.11.2)",
		textTemplatePrefix: "Mit Präfix (v1.2.3)",
		textTemplateSuffix: "Mit Endung (1.2.3-alpine)",
	}
}

// mergeTexts adds the texts of b to a; the texts of the rules form call it to take in these.
func mergeTexts(a, b map[kittui.TextID]string) map[kittui.TextID]string {
	maps.Copy(a, b)
	return a
}
