package control

import "time"

// UpdatesSuggestCommand shows, per image version variable of one stack, the tag filter derived from the
// running version and which registry tags pass a given or that filter. It asks the registry like a refresh
// but only reads: no stack setting and no state is written.
const UpdatesSuggestCommand = "updates.suggest"

// Bounds of UpdatesSuggestCommand.
const (
	// MaxSuggestFilterLen bounds a given filter, in bytes.
	MaxSuggestFilterLen = 512
	// MaxSuggestTags bounds the tags listed per variable.
	MaxSuggestTags = 20
	// SuggestTimeout bounds how long the service spends asking registries for one request.
	SuggestTimeout = 2 * time.Minute
)

// UpdatesSuggestArgs are the arguments of UpdatesSuggestCommand. An empty Variable means every variable of the
// stack; an empty Filter means the suggested one.
type UpdatesSuggestArgs struct {
	Stack    string `json:"stack"`
	Variable string `json:"variable,omitempty"`
	Filter   string `json:"filter,omitempty"`
}

// UpdatesSuggestResult answers UpdatesSuggestCommand.
type UpdatesSuggestResult struct {
	Stack     string               `json:"stack"`
	Variables []VariableSuggestion `json:"variables"`
}

// VariableSuggestion is the preview for one image version variable. Filter is the one applied: the given one,
// else Suggested. Sentence says what Suggested allows. Tags are the tags passing Filter that a selection
// considers, newest first, at most MaxSuggestTags; TagsOmitted counts the rest. Selected is the version qhost
// would choose with Filter and the ceiling of the stack. ChangelogSource is the GitHub repository (owner/name)
// the image label org.opencontainers.image.source of that version names, empty if none. Error is a fixed text
// that says why no preview could be made.
type VariableSuggestion struct {
	Variable        string   `json:"variable"`
	Image           string   `json:"image"`
	Current         string   `json:"current"`
	Filter          string   `json:"filter,omitempty"`
	Suggested       string   `json:"suggested,omitempty"`
	Sentence        string   `json:"sentence,omitempty"`
	Tags            []string `json:"tags"`
	TagsOmitted     int      `json:"tags_omitted,omitempty"`
	Selected        string   `json:"selected,omitempty"`
	ChangelogSource string   `json:"changelog_source,omitempty"`
	Error           string   `json:"error,omitempty"`
}
