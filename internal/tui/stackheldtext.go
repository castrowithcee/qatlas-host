package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the new stacks a limit holds back, and of actions that go over a limit.
const (
	textKeyHeld      kittui.TextID = "key.held"
	textKeyHeldNext  kittui.TextID = "key.held.next"
	textKeyHeldLeave kittui.TextID = "key.held.leave"
	textKeyAdmit     kittui.TextID = "key.admit"
	textKeyAdmitAll  kittui.TextID = "key.admit.all"
	textKeyRaise     kittui.TextID = "key.held.raise"

	textHeldWaits    kittui.TextID = "held.waits"
	textHeldWaitsOne kittui.TextID = "held.waits.one"
	textHeldLimit    kittui.TextID = "held.limit"
	textLimitTotal   kittui.TextID = "held.limit.total"
	textLimitNew     kittui.TextID = "held.limit.new"
	textHeldMany     kittui.TextID = "held.many"
	textHeldOne      kittui.TextID = "held.one"
	textOvHeld       kittui.TextID = "ov.held"

	textHeldTitle      kittui.TextID = "held.title"
	textHeldSince      kittui.TextID = "held.since"
	textHeldSinceOne   kittui.TextID = "held.since.one"
	textHeldHint       kittui.TextID = "held.hint"
	textHeldCut        kittui.TextID = "held.cut"
	textHeldEmpty      kittui.TextID = "held.empty"
	textHeldGone       kittui.TextID = "held.gone"
	textHeldTickOne    kittui.TextID = "held.tickone"
	textHeldOther      kittui.TextID = "held.other"
	textColHeldState   kittui.TextID = "col.heldstate"
	textHeldStarts     kittui.TextID = "held.starts"
	textHeldUnreadable kittui.TextID = "held.unreadable"
	textHeldChanged    kittui.TextID = "held.changed"
	textHeldCollision  kittui.TextID = "held.collision"
	textHeldBlocked    kittui.TextID = "held.blocked"

	textTitleAdmit       kittui.TextID = "title.held.admit"
	textAskAdmitMany     kittui.TextID = "ask.held.admit"
	textAskAdmitOne      kittui.TextID = "ask.held.admit.one"
	textStartsMany       kittui.TextID = "held.starts.many"
	textStartsOne        kittui.TextID = "held.starts.one"
	textStartsNone       kittui.TextID = "held.starts.none"
	textAdmitBlockedMany kittui.TextID = "held.admit.blocked"
	textAdmitBlockedOne  kittui.TextID = "held.admit.blocked.one"
	textHeldLeftMany     kittui.TextID = "held.left"
	textHeldLeftOne      kittui.TextID = "held.left.one"
	textAdmitOnce        kittui.TextID = "held.admit.once"
	textDoneAdmitMany    kittui.TextID = "done.held.admit"
	textDoneAdmitOne     kittui.TextID = "done.held.admit.one"

	textOver      kittui.TextID = "over.text"
	textOverTotal kittui.TextID = "over.total"
	textOverNew   kittui.TextID = "over.new"
	textOverBoth  kittui.TextID = "over.both"
)

var heldTexts = map[kittui.TextID][2]string{
	textKeyHeld:      {"held back stacks", "angehaltene Stacks"},
	textKeyHeldNext:  {"next source", "nächste Quelle"},
	textKeyHeldLeave: {"leave as it is", "so lassen"},
	textKeyAdmit:     {"let ticked start", "markierte starten lassen"},
	textKeyAdmitAll:  {"let all start", "alle starten lassen"},
	textKeyRaise:     {"raise limit", "Grenze anheben"},

	textHeldWaits:    {"%d new stacks in %s are held back and wait for your decision.", "%d neue Stacks in %s sind angehalten und warten auf deine Entscheidung."},
	textHeldWaitsOne: {"1 new stack in %s is held back and waits for your decision.", "1 neuer Stack in %s ist angehalten und wartet auf deine Entscheidung."},
	textHeldLimit:    {"Over the limit: %s.", "Über der Grenze: %s."},
	textLimitTotal:   {"%d stacks in total", "%d Stacks insgesamt"},
	textLimitNew:     {"%d new stacks at once", "%d neue Stacks auf einmal"},
	textHeldMany:     {"%d new stacks in %s", "%d neue Stacks in %s"},
	textHeldOne:      {"1 new stack in %s", "1 neuer Stack in %s"},
	textOvHeld:       {"held back", "angehalten"},

	textHeldTitle:      {"New stacks held back in %s", "Angehaltene neue Stacks in %s"},
	textHeldSince:      {"%d new stacks wait for your decision, none of them runs. Held back since", "%d neue Stacks warten auf deine Entscheidung, keiner davon läuft. Angehalten seit"},
	textHeldSinceOne:   {"%d new stack waits for your decision and does not run. Held back since", "%d neuer Stack wartet auf deine Entscheidung und läuft nicht. Angehalten seit"},
	textHeldHint:       {"Let them start once, raise the limit or leave them as they are. The other stacks run as before.", "Lass sie einmalig starten, hebe die Grenze an oder lass sie, wie sie sind. Die übrigen Stacks laufen weiter wie bisher."},
	textHeldCut:        {"The list shows the first %d of %d. All of them start only with the choice of all.", "Die Liste zeigt die ersten %d von %d. Alle startet nur die Auswahl aller Stacks."},
	textHeldEmpty:      {"No stack is held back.", "Kein Stack ist angehalten."},
	textHeldGone:       {"No stack in %s is held back any more.", "In %s ist kein Stack mehr angehalten."},
	textHeldTickOne:    {"Tick at least one stack.", "Markiere mindestens einen Stack."},
	textHeldOther:      {"The held back stacks changed meanwhile, nothing was let in. Check the new list and decide again.", "Die angehaltenen Stacks haben sich inzwischen geändert, nichts wurde zugelassen. Prüfe die neue Liste und entscheide erneut."},
	textColHeldState:   {"when let in", "nach dem Zulassen"},
	textHeldStarts:     {"starts", "startet"},
	textHeldUnreadable: {"cannot start: not readable", "kann nicht starten: nicht lesbar"},
	textHeldChanged:    {"cannot start: uncommitted changes", "kann nicht starten: nicht committete Änderungen"},
	textHeldCollision:  {"cannot start: name already taken", "kann nicht starten: Name schon vergeben"},
	textHeldBlocked:    {"cannot start: %s", "kann nicht starten: %s"},

	textTitleAdmit:       {"Let new stacks start", "Neue Stacks starten lassen"},
	textAskAdmitMany:     {"Let %d new stacks in past the limit?", "%d neue Stacks trotz der Grenze zulassen?"},
	textAskAdmitOne:      {"Let %d new stack in past the limit?", "%d neuen Stack trotz der Grenze zulassen?"},
	textStartsMany:       {"After this %d stacks start.", "Danach starten %d Stacks."},
	textStartsOne:        {"After this %d stack starts.", "Danach startet %d Stack."},
	textStartsNone:       {"After this no stack starts.", "Danach startet kein Stack."},
	textAdmitBlockedMany: {"%d of them cannot start yet, the list of stacks then says why.", "%d davon können noch nicht starten, die Liste der Stacks nennt dann den Grund."},
	textAdmitBlockedOne:  {"%d of them cannot start yet, the list of stacks then says why.", "%d davon kann noch nicht starten, die Liste der Stacks nennt dann den Grund."},
	textHeldLeftMany:     {"%d stacks stay held back.", "%d Stacks bleiben angehalten."},
	textHeldLeftOne:      {"%d stack stays held back.", "%d Stack bleibt angehalten."},
	textAdmitOnce:        {"The limits stay as they are.", "Die Grenzen bleiben, wie sie sind."},
	textDoneAdmitMany:    {"%d new stacks are let in.", "%d neue Stacks sind zugelassen."},
	textDoneAdmitOne:     {"%d new stack is let in.", "%d neuer Stack ist zugelassen."},

	textOver:      {"This goes over %s. You can confirm it anyway.", "Das überschreitet %s. Du kannst es trotzdem bestätigen."},
	textOverTotal: {"the limit of stacks in total (%d, at most %d)", "die Grenze für Stacks insgesamt (%d, höchstens %d)"},
	textOverNew:   {"the limit of new stacks at once (%d, at most %d)", "die Grenze für neue Stacks auf einmal (%d, höchstens %d)"},
	textOverBoth:  {"%s and %s", "%s und %s"},
}

func heldEnglish() map[kittui.TextID]string { return pickTexts(heldTexts, 0) }
func heldGerman() map[kittui.TextID]string  { return pickTexts(heldTexts, 1) }
