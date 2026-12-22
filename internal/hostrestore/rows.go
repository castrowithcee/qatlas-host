package hostrestore

import (
	"encoding/json"
)

// The commands of the steps print their entries and results as these rows, and the interface reads the JSON of them
// back with ParseEntries and ParseResults.
var (
	EntryColumns  = []string{"id", "kind", "name", "detail", "state", "selected", "reason"}
	ResultColumns = []string{"id", "kind", "name", "status", "reason"}
)

// EntryRows are the entries as the rows of a table.
func EntryRows(entries []Entry) []map[string]any {
	rows := make([]map[string]any, len(entries))
	for i, e := range entries {
		selected := "no"
		if e.Selected {
			selected = "yes"
		}
		rows[i] = map[string]any{"id": e.ID, "kind": e.Kind, "name": e.Name, "detail": e.Detail, "state": string(e.State),
			"selected": selected, "reason": e.Reason}
	}
	return rows
}

// ParseEntries reads the JSON of EntryRows.
func ParseEntries(data []byte) ([]Entry, error) {
	var rows []struct {
		ID, Kind, Name, Detail, Selected, Reason string
		State                                    State
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, err
	}
	out := make([]Entry, len(rows))
	for i, r := range rows {
		out[i] = Entry{ID: r.ID, Kind: r.Kind, Name: r.Name, Detail: r.Detail, State: r.State, Selected: r.Selected == "yes", Reason: r.Reason}
	}
	return out, nil
}

// ResultRows are the results as the rows of a table.
func ResultRows(results []Result) []map[string]any {
	rows := make([]map[string]any, len(results))
	for i, r := range results {
		rows[i] = map[string]any{"id": r.ID, "kind": r.Kind, "name": r.Name, "status": r.Status, "reason": r.Reason}
	}
	return rows
}

// ParseResults reads the JSON of ResultRows.
func ParseResults(data []byte) ([]Result, error) {
	var out []Result
	err := json.Unmarshal(data, &out)
	return out, err
}
