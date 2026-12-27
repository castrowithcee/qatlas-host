package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the page Limits and its form.
const (
	textPageLimits     kittui.TextID = "page.limits"
	textKeyLimits      kittui.TextID = "key.limits"
	textFieldMaxStacks kittui.TextID = "field.maxstacks"
	textFieldMaxNew    kittui.TextID = "field.maxnew"
	textHintMaxStacks  kittui.TextID = "hint.maxstacks"
	textHintMaxNew     kittui.TextID = "hint.maxnew"
	textHintLimit      kittui.TextID = "hint.limit"
	textLimitValue     kittui.TextID = "limits.value"
	textLimitsKnown    kittui.TextID = "limits.known"
	textLimitsHeldMany kittui.TextID = "limits.held"
	textLimitsHeldOne  kittui.TextID = "limits.held.one"
	textLimitsHint     kittui.TextID = "limits.hint"
	textLimitsOld      kittui.TextID = "limits.old"
	textLimitsNotRead  kittui.TextID = "limits.notread"

	textTitleLimits       kittui.TextID = "title.stacklimits"
	textTitleLimitsSet    kittui.TextID = "title.stacklimits.set"
	textLeadLimitsMany    kittui.TextID = "lead.limits"
	textLeadLimitsOne     kittui.TextID = "lead.limits.one"
	textProblemLimit      kittui.TextID = "problem.limit"
	textProblemLimitsSame kittui.TextID = "problem.limitssame"
	textAskLimits         kittui.TextID = "ask.limits"
	textAskLimitsOf       kittui.TextID = "ask.limits.of"
	textWhatLimits        kittui.TextID = "what.limits"
	textDoneLimits        kittui.TextID = "done.limits"
)

var stackLimitsTexts = map[kittui.TextID][2]string{
	textPageLimits:     {"Limits", "Limits"},
	textKeyLimits:      {"change limits", "Grenzen ändern"},
	textFieldMaxStacks: {"Stacks in total", "Stacks insgesamt"},
	textFieldMaxNew:    {"New stacks at once", "Neue Stacks auf einmal"},
	textHintMaxStacks:  {"all stacks of the service over all its sources", "alle Stacks des Dienstes über alle seine Quellen"},
	textHintMaxNew:     {"new stacks one fetch finds, with those still held back", "neue Stacks eines Abrufs, mit den noch angehaltenen"},
	textHintLimit:      {"%s, 1 to %d, default %d", "%s, 1 bis %d, Voreinstellung %d"},
	textLimitValue:     {"%s: at most %d (default %d, highest %d)", "%s: höchstens %d (Voreinstellung %d, höchster Wert %d)"},
	textLimitsKnown:    {"known stacks: %d", "bekannte Stacks: %d"},
	textLimitsHeldMany: {"%d new stacks are held back. Decide about them in Deployment > Stacks.", "%d neue Stacks sind angehalten. Entscheide darüber in Deployment > Stacks."},
	textLimitsHeldOne:  {"%d new stack is held back. Decide about it in Deployment > Stacks.", "%d neuer Stack ist angehalten. Entscheide darüber in Deployment > Stacks."},
	textLimitsHint:     {"When new stacks from Git go over a limit, none of them starts until you decide. Known stacks keep running.", "Überschreiten neue Stacks aus Git eine Grenze, startet keiner davon, bis du entscheidest. Bekannte Stacks laufen weiter."},
	textLimitsOld:      {"This version of the deploy service has no limits to set.", "Diese Version des Deploy-Dienstes hat keine Grenzen zum Einstellen."},
	textLimitsNotRead:  {"The limits of this deploy service are not known, so they cannot be changed.", "Die Grenzen dieses Deploy-Dienstes sind nicht bekannt und lassen sich darum nicht ändern."},

	textTitleLimits:       {"Limits for new stacks", "Grenzen für neue Stacks"},
	textTitleLimitsSet:    {"Change limits", "Grenzen ändern"},
	textLeadLimitsMany:    {"%d new stacks are held back. Before anything changes you see how many of them start.", "%d neue Stacks sind angehalten. Bevor sich etwas ändert, siehst du, wie viele davon starten."},
	textLeadLimitsOne:     {"%d new stack is held back. Before anything changes you see whether it starts.", "%d neuer Stack ist angehalten. Bevor sich etwas ändert, siehst du, ob er startet."},
	textProblemLimit:      {"This is no whole number from 1 to %d.", "Das ist keine ganze Zahl von 1 bis %d."},
	textProblemLimitsSame: {"Nothing differs from the limits set now.", "Nichts weicht von den jetzigen Grenzen ab."},
	textAskLimits:         {"Change the limits for new stacks?", "Die Grenzen für neue Stacks ändern?"},
	textAskLimitsOf:       {"Change the limits for new stacks of %s?", "Die Grenzen für neue Stacks von %s ändern?"},
	textWhatLimits:        {"No stack is held back now. The limits count for the stacks that Git brings in from now on.", "Zurzeit ist kein Stack angehalten. Die Grenzen gelten für Stacks, die Git ab jetzt bringt."},
	textDoneLimits:        {"The limits are changed.", "Die Grenzen sind geändert."},
}

func stackLimitsEnglish() map[kittui.TextID]string { return pickTexts(stackLimitsTexts, 0) }
func stackLimitsGerman() map[kittui.TextID]string  { return pickTexts(stackLimitsTexts, 1) }
