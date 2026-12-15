package cli

import (
	"fmt"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func moveCheckDemo() control.StackMoveCheckResult {
	return control.StackMoveCheckResult{
		Stack: "shop", Engine: control.EngineSystem,
		Blocks:     []control.StackMoveIssue{{Code: control.StackMoveRootStack, Reason: "the stack is the whole folder", Fix: "Import it as a new source.", Condition: control.StackMoveIntoExisting}},
		Warnings:   []control.StackMoveIssue{{Code: control.StackMoveWebhook, Reason: "a webhook calls this stack", Fix: "Add a new one.", Items: []string{"h-00000001"}}},
		Routes:     []control.StackMoveRoute{{Domain: "shop.example.test", Service: "web"}},
		Ports:      []control.StackMovePort{{Service: "web", Port: 8080, Open: true, Reason: "shop"}, {Service: "web", Port: 9090}},
		Images:     []control.StackMoveImage{{Image: "demo/web:1", Architecture: "linux/amd64"}, {Image: "demo/db:1"}},
		NotChecked: []control.StackMoveUnchecked{{What: "routes", Reason: "the list of routes could not be read"}},
	}
}

func TestMoveCheckRowsSayWhatGoesAndWhatBlocks(t *testing.T) {
	var lines []string
	for _, r := range moveCheckRows(moveCheckDemo()) {
		lines = append(lines, fmt.Sprint(r["part"], "|", r["name"], "|", r["detail"]))
	}
	text := strings.Join(lines, "\n")
	for _, want := range []string{
		"export|possible|", "import|as a source of its own only|", "block|root-stack|the stack is the whole folder (only for the import into an existing source). Import it as a new source.",
		"warning|webhook|a webhook calls this stack: h-00000001. Add a new one.", "route|shop.example.test|web",
		"port|8080|web, open in the firewall: shop", "port|9090|web, not open in the firewall", "image|demo/web:1|linux/amd64", "image|demo/db:1|unknown",
		"not checked|routes|",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("rows lack %q:\n%s", want, text)
		}
	}
}

func TestMoveCheckOutputIsRawInStructuredFormats(t *testing.T) {
	obj, ok := moveCheckOutput(output.FormatJSON, moveCheckDemo()).(output.Object)
	if !ok || obj.Fields[2].Name != "can_export" || obj.Fields[2].Value != true || obj.Fields[3].Value != false {
		t.Fatalf("output = %+v", obj)
	}
}

func TestMoveCheckRowsSayWhenSomethingIsNotClearYet(t *testing.T) {
	res := control.StackMoveCheckResult{NotChecked: []control.StackMoveUnchecked{{What: "run-active", Reason: "the state could not be read", Blocker: true}}}
	rows := moveCheckRows(res)
	if rows[0]["name"] != "not clear yet" || rows[1]["name"] != "not clear yet" || !strings.Contains(fmt.Sprint(rows[0]["detail"]), "not checked") {
		t.Fatalf("rows = %v", rows)
	}
}

func TestMoveCheckRowsDoNotCallAPortClosedWhenTheFirewallIsUnknown(t *testing.T) {
	rows := moveCheckRows(control.StackMoveCheckResult{Ports: []control.StackMovePort{{Service: "web", Port: 9090}},
		NotChecked: []control.StackMoveUnchecked{{What: control.StackMoveFirewall, Reason: "no list"}}})
	if rows[2]["detail"] != "web, firewall unknown" {
		t.Fatalf("rows = %v", rows)
	}
}
