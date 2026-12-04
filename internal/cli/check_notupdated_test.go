package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func fiveNotUpdated() control.StacksCheckResult {
	var list []control.NotUpdatedImage
	for i := 1; i <= 5; i++ {
		list = append(list, control.NotUpdatedImage{Service: fmt.Sprintf("svc%d", i), Image: fmt.Sprintf("registry.example.test/demo/img%d", i),
			Kind: "fixed-tag", Reason: fmt.Sprintf("reason %d", i), Fix: fmt.Sprintf("fix %d", i)})
	}
	return control.StacksCheckResult{Stacks: []control.StackReport{{Stack: "demo", Functions: []control.StackFunction{
		{Function: "deploy", Works: true, Reason: "ok"},
		{Function: "update", Works: true, Mode: "manual", Reason: "short; not updated: svc1 (4 more image(s))", NotUpdated: list},
	}}}}
}

func TestCheckTableCountsAndDetailListsEveryNotUpdatedImage(t *testing.T) {
	var table, detail bytes.Buffer
	if err := encodeCheck(&table, output.FormatJSON, fiveNotUpdated(), nil, false); err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(table.String(), `"svc`); got != 5 {
		t.Errorf("JSON lists %d images, want 5: %s", got, table.String())
	}
	if err := encodeCheck(&detail, output.FormatCompact, fiveNotUpdated(), nil, true); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 5; i++ {
		for _, want := range []string{fmt.Sprintf("svc%d", i), fmt.Sprintf("reason %d", i), fmt.Sprintf("fix %d", i)} {
			if !strings.Contains(detail.String(), want) {
				t.Errorf("the detail lacks %q: %s", want, detail.String())
			}
		}
	}
	var counted bytes.Buffer
	if err := encodeCheck(&counted, output.FormatCompact, fiveNotUpdated(), nil, false); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(counted.String(), "not-updated") || !strings.Contains(counted.String(), "not_updated") {
		t.Errorf("the table of all stacks has a row per image or no count column: %s", counted.String())
	}
}

func TestStackListHasTheNotUpdatedCount(t *testing.T) {
	rows := stackRows("e", []control.StackInfo{{Name: "s", NotUpdated: 5}}, nil)
	if got := rows[0]["not_updated"]; got != int64(5) {
		t.Fatalf("not_updated = %v", got)
	}
	var buf bytes.Buffer
	if err := output.Encode(&buf, output.FormatJSON, output.Collection{Columns: []string{"stack", "not_updated"}, Rows: rows}); err != nil {
		t.Fatal(err)
	}
	var got any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil || !strings.Contains(buf.String(), `"not_updated":5`) {
		t.Errorf("output %s (%v)", buf.String(), err)
	}
}
