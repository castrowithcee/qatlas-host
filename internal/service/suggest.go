package service

import (
	"context"
	"encoding/json"
	"regexp"

	"github.com/castrowithcee/qatlas-host/internal/changelog"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// handleSuggest previews a tag filter against the registry. It reads only, so it needs the right to read the
// updates of the stack, like updates.list without a refresh.
func (s *updatesService) handleSuggest(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.UpdatesSuggestArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if a.Stack == "" {
		return nil, control.NewError(control.CodeBadRequest, "a stack name is required")
	}
	var filter *regexp.Regexp
	if a.Filter != "" {
		if len(a.Filter) > control.MaxSuggestFilterLen {
			return nil, control.NewError(control.CodeInvalid, "the filter is too long")
		}
		var err error
		if filter, err = regexp.Compile(a.Filter); err != nil {
			return nil, control.NewError(control.CodeInvalid, "the filter is not a valid regular expression")
		}
	}
	list, err := s.loadStacks(a.Stack)
	if err != nil {
		return nil, err
	}
	sctx, cancel := context.WithTimeout(ctx, control.SuggestTimeout)
	defer cancel()
	previews, err := s.detector.Preview(sctx, list[0], a.Variable, filter)
	if err != nil {
		return nil, control.NewError(control.CodeBusy, "the registry query did not finish in time")
	}
	if len(previews) == 0 {
		return nil, control.NewError(control.CodeInvalid, "the stack has no such image version variable")
	}
	res := control.UpdatesSuggestResult{Stack: printable(list[0].Name), Variables: make([]control.VariableSuggestion, 0, len(previews))}
	for _, p := range previews {
		v := control.VariableSuggestion{
			Variable: printable(p.Variable), Image: printable(p.Image), Current: printable(p.Current), Filter: printable(p.Filter),
			Suggested: printable(p.Suggested.Filter), Sentence: printable(p.Suggested.Sentence), Tags: []string{},
			Selected: printable(p.Selected), Error: printable(p.Error),
		}
		if src := changelog.ParseSource(p.Label); src.GitHub {
			v.ChangelogSource = printable(src.Repo.String())
		}
		for i, tag := range p.Tags {
			if i == control.MaxSuggestTags {
				v.TagsOmitted = len(p.Tags) - i
				break
			}
			v.Tags = append(v.Tags, printable(tag))
		}
		res.Variables = append(res.Variables, v)
	}
	return res, nil
}
