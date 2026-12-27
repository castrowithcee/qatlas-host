package controlview

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/movepreview"
)

// TestEveryCodeOfAMoveHasATextInBothLanguages holds the texts to the codes a move and its preview answer with.
func TestEveryCodeOfAMoveHasATextInBothLanguages(t *testing.T) {
	codes := map[string][]string{
		"step": {control.MoveStepWaiting, control.MoveStepCheck, control.MoveStepStart, control.MoveStepApproveExport, control.MoveStepExport,
			control.MoveStepTransfer, control.MoveStepApproveImport, control.MoveStepImport, control.MoveStepApproveRemoval, control.MoveStepRemoval,
			control.MoveStepBack, control.MoveStepOver},
		"result": {control.MoveResultMoved, control.MoveResultStays, control.MoveResultDecide, control.MoveResultNotBegun},
		"reason": {control.MoveReasonBlocked, control.MoveReasonRefused, control.MoveReasonRejected, control.MoveReasonFailed, control.MoveReasonExpired,
			control.MoveReasonEnded, control.MoveReasonCancelled, control.MoveReasonNoAnswer, control.MoveReasonMismatch, control.MoveReasonImportBroke,
			control.MoveReasonForgotten, control.MoveReasonBoth, control.MoveReasonNotStarted, control.MoveReasonHeldBack, control.MoveReasonOtherHandover,
			control.MoveReasonNotCoupled},
		"state":   {control.MoveRunning, control.MoveCancelling, control.MoveOver},
		"todo":    {control.MoveTodoDNS, control.MoveTodoPorts, control.MoveTodoOldCopy},
		"problem": {control.MoveStackUnknown, control.MoveStackNoEngine, control.MoveStackFailed},
		"place":   {control.MovePlaceFolders, control.MovePlaceData, control.MovePlaceAll},
		"issue": {control.StackMoveRootStack, control.StackMoveRecipe, control.StackMoveUncommitted, control.StackMoveRunActive, control.StackMoveOutsideBind,
			control.StackMoveOutsideFile, control.StackMoveAbsoluteBind, control.StackMoveSystemPath, control.StackMoveUnreadable,
			control.StackMoveExternalNetwork, control.StackMoveExternalVolume, control.StackMoveAnonymousVolume, control.StackMoveDumpWay,
			control.StackMoveWebhook, control.StackMoveGrants, control.StackMovePromoteSource, control.StackMoveRegistryLogin},
		"unchecked": {control.StackMoveUncommitted, control.StackMoveRunActive, "unresolved-paths", "included-files", "compose-files", "networks",
			"grants", "images", "registry-logins", "routes", control.StackMoveFirewall, "webhook"},
		"finding": {"engine-unknown", "engine-missing", "name-taken", "name-unknown", "load-unknown", "memory-unknown", "memory", "memory-tight",
			"cpu-unknown", "cpu", "cpu-tight", "disk-unknown", "disk-partial", "disk-free-unknown", "disk", "disk-tight", "ports", "ports-selection",
			"ports-unknown", "ports-target-unknown"},
		"fit": {"engine", "names", "memory", "cpu", "disk", "ports"},
		"basis": {"engine-silent", "engines", "stacks", "stacks-partly", "no-history", "no-memory", "no-cores", "no-sizes", "sizes-partly", "sizes",
			"no-file-system", "ports", "ports-declared", "ports-partly", "no-ports", "peaks"},
	}
	all := map[i18n.Lang]map[string]string{}
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		all[lang] = map[string]string{}
		for id, text := range Texts(lang) {
			all[lang][string(id)] = text
		}
	}
	for family, list := range codes {
		for _, code := range list {
			id := string(codeID(family, code))
			en, de := all[i18n.English][id], all[i18n.German][id]
			if en == "" || de == "" {
				t.Errorf("%s: no text in both languages (%q, %q)", id, en, de)
			}
			if strings.Count(en, "%") != strings.Count(de, "%") {
				t.Errorf("%s: the languages take other values: %q, %q", id, en, de)
			}
		}
	}
}

// TestTheComparisonTakesAsManyValuesAsItsRules runs a comparison of invented stacks through the rules of the texts, so
// that a rule that changed its values shows.
func TestTheComparisonTakesAsManyValuesAsItsRules(t *testing.T) {
	free := uint64(1)
	stack := func(name string, data *control.StationMoveStack) control.ControlMoveStackView {
		return control.ControlMoveStackView{ControlMoveStack: control.ControlMoveStack{Stack: name, SourceEngine: "system", TargetEngine: "system"}, Data: data}
	}
	full := &control.StationMoveStack{PortsComplete: true, Ports: []control.StationMovePort{{Protocol: "tcp", From: 80, To: 80}},
		Load: &control.StationMoveLoad{MemoryBytes: 1 << 40, CPUCores: 9, Days: 3}, Size: &control.StationMoveSize{DataBytes: 1 << 30, AtLeast: true}}
	target := movepreview.Target{Stacks: &control.StationStacksResult{Stacks: []control.StationStack{{Name: "shop", Engine: "system"}}},
		Usage:   &control.HostUsageResult{},
		Engines: map[string]*control.StationMoveHost{"system": {FolderFreeBytes: &free, Ports: full.Ports, PortsComplete: true}}}
	report := movepreview.Compare([]control.ControlMoveStackView{stack("shop", full), stack("web", full), stack("blog", nil)}, target)
	check := func(family string, rules map[string]ruleText, x control.MoveText) {
		if r, ok := rules[x.Rule]; !ok || r.values != len(x.Values) {
			t.Errorf("%s %s: %d values, the text takes %d (known %v)", family, x.Rule, len(x.Values), r.values, ok)
		}
	}
	for _, f := range report.Findings {
		check("finding", moveFindingTexts, f.MoveText)
		check("basis", moveBasisTexts, f.Basis)
	}
	for _, f := range report.Fits {
		check("fit", moveFitTexts, f)
	}
}
