package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// suggestFake is the state of the suggestion calls: suggests records them; suggestAll answers a call without a
// filter or variable, suggestOne answers a preview by variable.
type suggestFake struct {
	suggests   []control.UpdatesSuggestArgs
	suggestAll []control.VariableSuggestion
	suggestOne map[string]control.VariableSuggestion
	// checkSuggest answers CheckSuggest; checkSuggests records the calls.
	checkSuggest  control.CheckSuggestResult
	checkSuggests []control.CheckSuggestArgs
}

func (f *fakeBackend) CheckSuggest(_ context.Context, a control.CheckSuggestArgs) (control.CheckSuggestResult, error) {
	f.count("checksuggest")
	if err := f.fail("checksuggest", a.Stack); err != nil {
		return control.CheckSuggestResult{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.checkSuggests = append(f.checkSuggests, a)
	res := f.checkSuggest
	res.Stack = a.Stack
	res.Suggestions = nil
	for _, s := range f.checkSuggest.Suggestions {
		if a.Service != "" && s.Service != a.Service {
			continue
		}
		if !a.Probe {
			s.Probe = nil
		}
		res.Suggestions = append(res.Suggestions, s)
	}
	return res, nil
}

func (f *fakeBackend) UpdatesSuggest(_ context.Context, a control.UpdatesSuggestArgs) (control.UpdatesSuggestResult, error) {
	f.count("suggest")
	if err := f.fail("suggest", a.Stack); err != nil {
		return control.UpdatesSuggestResult{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.suggests = append(f.suggests, a)
	res := control.UpdatesSuggestResult{Stack: a.Stack}
	if a.Variable == "" {
		res.Variables = f.suggestAll
	} else if v, ok := f.suggestOne[a.Variable]; ok {
		res.Variables = []control.VariableSuggestion{v}
	}
	return res, nil
}

// suggestedBackend proposes a filter and a changelog repository for the variable of the first stack and answers
// every preview with three tags.
func suggestedBackend() *fakeBackend {
	b := settingsBackend()
	b.suggestAll = []control.VariableSuggestion{{Variable: "APP_VERSION", Image: "example/app", Current: "1.4.2",
		Suggested: `^[0-9]+\.[0-9]+\.[0-9]+$`, Sentence: "Allows tags like 1.4.2: three numbers and nothing else.",
		Tags: []string{"1.5.0"}, ChangelogSource: "example/app"}}
	b.suggestOne = map[string]control.VariableSuggestion{"APP_VERSION": {Variable: "APP_VERSION", Image: "example/app", Current: "1.4.2",
		Tags: []string{"1.5.0", "1.4.3", "1.4.2"}, TagsOmitted: 7, Selected: "1.5.0"}}
	return b
}
