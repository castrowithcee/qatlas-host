package controlview

import (
	"fmt"
	"maps"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The fixed texts of the pages of a move. Those by a code are in movecodes.go.
const (
	textKeyMove        kittui.TextID = "key.ctlmove"
	textKeyMoves       kittui.TextID = "key.ctlmoves"
	textKeyMoveCancel  kittui.TextID = "key.ctlmovecancel"
	textKeyMoveTick    kittui.TextID = "key.ctlmovetick"
	textKeyMoveNext    kittui.TextID = "key.ctlmovenext"
	textKeyMoveChoose  kittui.TextID = "key.ctlmovechoose"
	textKeyMoveStart   kittui.TextID = "key.ctlmovestart"
	textKeyMoveDetails kittui.TextID = "key.ctlmovedetails"

	textTitleCtlMoveStart  kittui.TextID = "title.ctlmovestart"
	textTitleCtlMoveCancel kittui.TextID = "title.ctlmovecancel"
	textAskMoveStart       kittui.TextID = "move.ask.start"
	textAskMoveCancel      kittui.TextID = "move.ask.cancel"
	textAnswerMoveStart    kittui.TextID = "move.answer.start"
	textAnswerMoveCancel   kittui.TextID = "move.answer.cancel"
	textMoveStartNote      kittui.TextID = "move.start.note"
	textMoveStartFailed    kittui.TextID = "move.start.failed"
	textMoveCancelFailed   kittui.TextID = "move.cancel.failed"
	textMoveCancelNote     kittui.TextID = "move.cancel.note"
	textMoveCancelBack     kittui.TextID = "move.cancel.back"
	textMoveCancelOn       kittui.TextID = "move.cancel.on"
	textMoveCancelMoved    kittui.TextID = "move.cancel.moved"
	textMoveCancelOpen     kittui.TextID = "move.cancel.open"

	textMoveSelectTitle  kittui.TextID = "move.select.title"
	textMoveSelectNote   kittui.TextID = "move.select.note"
	textMoveTicked       kittui.TextID = "move.ticked"
	textMoveNoStacks     kittui.TextID = "move.nostacks"
	textMoveTickOne      kittui.TextID = "move.tickone"
	textMoveTooMany      kittui.TextID = "move.toomany"
	textColMoveStack     kittui.TextID = "move.col.stack"
	textColMoveEngine    kittui.TextID = "move.col.engine"
	textMoveTargetTitle  kittui.TextID = "move.target.title"
	textMoveTargetNote   kittui.TextID = "move.target.note"
	textMoveNoTargets    kittui.TextID = "move.notargets"
	textColMoveTakes     kittui.TextID = "move.col.takes"
	textMoveReady        kittui.TextID = "move.ready"
	textMoveReadRole     kittui.TextID = "move.host.readrole"
	textMoveTooOld       kittui.TextID = "move.host.tooold"
	textMoveCellReadRole kittui.TextID = "move.cell.readrole"
	textMoveCellTooOld   kittui.TextID = "move.cell.tooold"
	textMoveEarlier      kittui.TextID = "move.host.earlier"
	textMoveNoAnswerHost kittui.TextID = "move.host.noanswer"
	textMoveAHost        kittui.TextID = "move.ahost"

	textMovePreviewTitle   kittui.TextID = "move.preview.title"
	textMoveComparing      kittui.TextID = "move.comparing"
	textMoveCannotStart    kittui.TextID = "move.cannotstart"
	textMoveNotBlocking    kittui.TextID = "move.notblocking"
	textHeadMoveStacks     kittui.TextID = "move.head.stacks"
	textHeadMoveConflicts  kittui.TextID = "move.head.conflicts"
	textHeadMoveNotes      kittui.TextID = "move.head.notes"
	textHeadMoveFits       kittui.TextID = "move.head.fits"
	textMoveNoBlock        kittui.TextID = "move.noblock"
	textMoveBlocked        kittui.TextID = "move.blocked"
	textMoveStackSilent    kittui.TextID = "move.silent"
	textMoveBlockLine      kittui.TextID = "move.line.block"
	textMoveUncheckedLine  kittui.TextID = "move.line.unchecked"
	textMoveUncheckedBlock kittui.TextID = "move.line.uncheckedblock"
	textMoveWarnLine       kittui.TextID = "move.line.warn"
	textMoveBasis          kittui.TextID = "move.line.basis"

	textMoveProgressTitle kittui.TextID = "move.progress.title"
	textMoveSummary       kittui.TextID = "move.progress.summary"
	textMoveOnlyWhileOpen kittui.TextID = "move.onlywhileopen"
	textMoveReading       kittui.TextID = "move.reading"
	textMovePercent       kittui.TextID = "move.percent"
	textMoveKept          kittui.TextID = "move.kept"
	textMoveRetry         kittui.TextID = "move.retry"
	textMoveBroken        kittui.TextID = "move.broken"
	textMoveApprove       kittui.TextID = "move.approve"
	textMoveFingerprint   kittui.TextID = "move.fingerprint"
	textMoveChecksum      kittui.TextID = "move.checksum"
	textMoveStandsStill   kittui.TextID = "move.standsstill"
	textMoveRemovalNote   kittui.TextID = "move.removalnote"
	textMoveDecide        kittui.TextID = "move.decide"
	textMoveHandover      kittui.TextID = "move.handover"
	textHeadMoveTodo      kittui.TextID = "move.head.todo"

	textMovesTitle     kittui.TextID = "move.list.title"
	textMoveNone       kittui.TextID = "move.list.none"
	textColMoveWay     kittui.TextID = "move.col.way"
	textColMoveMoved   kittui.TextID = "move.col.moved"
	textColMoveStarted kittui.TextID = "move.col.started"
	textMoveOf         kittui.TextID = "move.of"
)

var fixedMoveTexts = map[kittui.TextID]tuiparts.Pair{
	textKeyMove:        {"move stacks", "Stacks umziehen"},
	textKeyMoves:       {"moves", "Umzüge"},
	textKeyMoveCancel:  {"cancel move", "Umzug abbrechen"},
	textKeyMoveTick:    {"tick", "anhaken"},
	textKeyMoveNext:    {"choose target", "Ziel wählen"},
	textKeyMoveChoose:  {"compare", "vergleichen"},
	textKeyMoveStart:   {"start move", "Umzug starten"},
	textKeyMoveDetails: {"show progress", "Fortschritt zeigen"},

	textTitleCtlMoveStart:  {"Start the move", "Umzug starten"},
	textTitleCtlMoveCancel: {"Cancel the move", "Umzug abbrechen"},
	textAskMoveStart:       {"Move %d stacks from %s to %s?", "%d Stacks von %s nach %s umziehen?"},
	textAskMoveCancel:      {"Cancel the move from %s to %s?", "Den Umzug von %s nach %s abbrechen?"},
	textAnswerMoveStart:    {"start", "starten"},
	textAnswerMoveCancel:   {"end move", "Umzug beenden"},
	textMoveStartNote: {"Nothing changes on a host until an administrator there approves. A stack stands still from the approval of its export until its move is over.",
		"Auf einem Host ändert sich nichts, bis ein Admin dort freigibt. Ein Stack steht ab der Freigabe seines Exports, bis sein Umzug vorbei ist."},
	textMoveStartFailed:  {"The move did not start", "Der Umzug hat nicht begonnen"},
	textMoveCancelNote:   {"No further stack begins. A stack that moved is not moved back.", "Kein weiterer Stack beginnt. Ein umgezogener Stack wird nicht zurückgeholt."},
	textMoveCancelFailed: {"The move was not cancelled", "Der Umzug wurde nicht abgebrochen"},
	textMoveCancelBack:   {"%s goes back to %s, which starts it again when it ran before.", "%s geht zurück auf %s und wird dort wieder gestartet, wenn er vorher lief."},
	textMoveCancelOn:     {"%s is led to its end, because %s imports it or has it already.", "%s wird zu Ende geführt, weil %s ihn importiert oder schon hat."},
	textMoveCancelMoved:  {"Stacks already moved: %d. They stay on %s.", "Schon umgezogene Stacks: %d. Sie bleiben auf %s."},
	textMoveCancelOpen:   {"Stacks not yet begun: %d. They stay on %s.", "Noch nicht begonnene Stacks: %d. Sie bleiben auf %s."},

	textMoveSelectTitle:  {"Move stacks of %s", "Stacks von %s umziehen"},
	textMoveSelectNote:   {"Tick the stacks that move, then choose the target.", "Hake die Stacks an, die umziehen, und wähle dann das Ziel."},
	textMoveTicked:       {"%d ticked", "%d angehakt"},
	textMoveNoStacks:     {"This host reports no stacks.", "Dieser Host meldet keine Stacks."},
	textMoveTickOne:      {"Tick at least one stack first.", "Hake zuerst mindestens einen Stack an."},
	textMoveTooMany:      {"A move takes at most %d stacks.", "Ein Umzug nimmt höchstens %d Stacks."},
	textColMoveStack:     {"Stack", "Stack"},
	textColMoveEngine:    {"Engine", "Engine"},
	textMoveTargetTitle:  {"Target for %d stacks of %s", "Ziel für %d Stacks von %s"},
	textMoveTargetNote:   {"Choose the host that takes the stacks.", "Wähle den Host, der die Stacks übernimmt."},
	textMoveNoTargets:    {"No other host is coupled. Couple one first.", "Kein weiterer Host ist gekoppelt. Kopple zuerst einen."},
	textColMoveTakes:     {"Move", "Umzug"},
	textMoveReady:        {"possible", "möglich"},
	textMoveReadRole:     {"This station only has the role read there. A move needs the role propose.", "Diese Leitstelle hat dort nur die Rolle lesen. Ein Umzug braucht die Rolle anfragen."},
	textMoveCellReadRole: {"role read only", "nur Rolle lesen"},
	textMoveCellTooOld:   {"needs %s", "braucht %s"},
	textMoveTooOld:       {"Runs %s and needs %s or newer.", "Läuft mit %s und braucht %s oder neuer."},
	textMoveEarlier:      {"an earlier release", "einer früheren Version"},
	textMoveNoAnswerHost: {"No answer: %s", "Keine Antwort: %s"},
	textMoveAHost:        {"a host", "ein Host"},

	textMovePreviewTitle:   {"Compare %d stacks: %s to %s", "%d Stacks vergleichen: %s nach %s"},
	textMoveComparing:      {"Asking both hosts. This can take a few minutes.", "Beide Hosts werden gefragt. Das kann ein paar Minuten dauern."},
	textMoveCannotStart:    {"The move cannot start.", "Der Umzug kann nicht beginnen."},
	textMoveNotBlocking:    {"Findings do not stop the start. A stack the source blocks stays there.", "Befunde halten den Start nicht auf. Ein Stack, den die Quelle sperrt, bleibt dort."},
	textHeadMoveStacks:     {"Stacks", "Stacks"},
	textHeadMoveConflicts:  {"Possible conflicts", "Mögliche Konflikte"},
	textHeadMoveNotes:      {"Notes", "Hinweise"},
	textHeadMoveFits:       {"What fits", "Was passt"},
	textMoveNoBlock:        {"no block", "keine Sperre"},
	textMoveBlocked:        {"blocked", "gesperrt"},
	textMoveStackSilent:    {"unknown, the source did not tell", "unbekannt, die Quelle hat nichts gesagt"},
	textMoveBlockLine:      {"Block: %s", "Sperre: %s"},
	textMoveUncheckedLine:  {"Not checked: %s", "Nicht geprüft: %s"},
	textMoveUncheckedBlock: {"Not checked, a block may hide here: %s", "Nicht geprüft, hier kann sich eine Sperre verbergen: %s"},
	textMoveWarnLine:       {"Warnings: %s", "Warnungen: %s"},
	textMoveBasis:          {"Based on %s", "Grundlage: %s"},

	textMoveProgressTitle: {"Move from %s to %s", "Umzug von %s nach %s"},
	textMoveSummary:       {"%s, started %s, moved %d of %d, open %d", "%s, begonnen %s, umgezogen %d von %d, offen %d"},
	textMoveOnlyWhileOpen: {"A move goes on only while this program stays open.", "Ein Umzug läuft nur weiter, solange dieses Programm offen ist."},
	textMoveReading:       {"Reading the move.", "Der Umzug wird gelesen."},
	textMovePercent:       {" (%d %%)", " (%d %%)"},
	textMoveKept:          {"%s still has it, stopped.", "%s hat ihn noch, angehalten."},
	textMoveRetry:         {"The last try did not succeed and is repeated: %s", "Der letzte Versuch ging nicht und wird wiederholt: %s"},
	textMoveBroken:        {"The connection broke off. The transfer goes on in a moment.", "Die Verbindung ist abgebrochen. Die Übertragung geht gleich weiter."},
	textMoveApprove:       {"An administrator of %s approves this in Deployment, Proposals there.", "Ein Admin von %s gibt das dort unter Deployment, Vorschläge frei."},
	textMoveFingerprint:   {"Compare with the key fingerprint %s shows for this handover before approving:", "Vergleiche vor der Freigabe mit dem Schlüssel-Fingerabdruck, den %s zu dieser Übergabe zeigt:"},
	textMoveChecksum:      {"Compare with the SHA-256 checksum %s shows for this handover before approving:", "Vergleiche vor der Freigabe mit der SHA-256-Prüfsumme, die %s zu dieser Übergabe zeigt:"},
	textMoveStandsStill:   {"From the approval on the stack stands still until its move is over.", "Ab der Freigabe steht der Stack, bis sein Umzug vorbei ist."},
	textMoveRemovalNote:   {"Without it the stack stays on the source, stopped.", "Ohne sie bleibt der Stack angehalten auf der Quelle."},
	textMoveDecide: {"Find out where the stack runs before anything else. Start it on %s only when it does not run on %s.",
		"Finde zuerst heraus, wo der Stack läuft. Starte ihn auf %s nur, wenn er nicht auf %s läuft."},
	textMoveHandover: {"Handover %s", "Übergabe %s"},
	textHeadMoveTodo: {"To do outside of Qatlas Host", "Außerhalb von Qatlas Host zu tun"},

	textMovesTitle:     {"Moves of stacks", "Umzüge von Stacks"},
	textMoveNone:       {"No stacks were moved yet. Open a host and choose move stacks.", "Noch wurden keine Stacks umgezogen. Öffne einen Host und wähle Stacks umziehen."},
	textColMoveWay:     {"Move", "Umzug"},
	textColMoveMoved:   {"Moved", "Umgezogen"},
	textColMoveStarted: {"Started", "Begonnen"},
	textMoveOf:         {"%d of %d", "%d von %d"},
}

// moveTexts are all texts of the moves, the fixed ones and those by a code.
func moveTexts() map[kittui.TextID]tuiparts.Pair {
	all := maps.Clone(fixedMoveTexts)
	for family, codes := range map[string]map[string]tuiparts.Pair{"step": moveStepTexts, "result": moveResultTexts, "reason": moveReasonTexts,
		"state": moveStateTexts, "todo": moveTodoTexts, "issue": moveIssueWords, "unchecked": moveUncheckedWords, "problem": moveProblemTexts} {
		for code, p := range codes {
			all[codeID(family, code)] = p
		}
	}
	for family, rules := range map[string]map[string]ruleText{"finding": moveFindingTexts, "fit": moveFitTexts, "basis": moveBasisTexts} {
		for rule, r := range rules {
			all[codeID(family, rule)] = r.text
		}
	}
	for place, p := range movePlaceTexts {
		all[codeID("place", place)] = p
	}
	return all
}

func codeID(family, code string) kittui.TextID { return kittui.TextID("move." + family + "." + code) }

// codeText is the text of code in table, formatted with args; fallback for a code this version does not know.
func (m *View) codeText(table map[string]tuiparts.Pair, family, code, fallback string, args ...any) string {
	if _, known := table[code]; !known {
		return fallback
	}
	words := m.Text().Lookup(codeID(family, code))
	if len(args) > 0 && strings.Contains(words, "%") {
		return fmt.Sprintf(words, args...)
	}
	return words
}

func (m *View) issueText(code string) string {
	return m.codeText(moveIssueWords, "issue", code, kittui.Escape(code))
}

func (m *View) uncheckedText(what string) string {
	return m.codeText(moveUncheckedWords, "unchecked", what, kittui.Escape(what))
}

func (m *View) problemText(problem string) string {
	return m.codeText(moveProblemTexts, "problem", problem, kittui.Escape(problem))
}

// ruleWords words the MoveText of a rule with its values; an unknown rule, or one with other values than this version
// knows, shows the English text of the answer.
func (m *View) ruleWords(rules map[string]ruleText, family string, x control.MoveText) string {
	r, known := rules[x.Rule]
	if !known || len(x.Values) != r.values {
		return kittui.Escape(x.Text)
	}
	words := m.Text().Lookup(codeID(family, x.Rule))
	if r.values == 0 {
		return words
	}
	args := make([]any, len(x.Values))
	for i, v := range x.Values {
		args[i] = kittui.Escape(v)
	}
	if i := r.place; i > 0 {
		engine := args[r.engine]
		args[i-1] = m.codeText(movePlaceTexts, "place", x.Values[i-1], kittui.Escape(x.Values[i-1]), engine)
	}
	return fmt.Sprintf(words, args...)
}

func (m *View) findingText(x control.MoveText) string {
	return m.ruleWords(moveFindingTexts, "finding", x)
}
func (m *View) fitText(x control.MoveText) string   { return m.ruleWords(moveFitTexts, "fit", x) }
func (m *View) basisText(x control.MoveText) string { return m.ruleWords(moveBasisTexts, "basis", x) }
