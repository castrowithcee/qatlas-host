package control

import "time"

// CheckSuggestCommand proposes an HTTP check for one stack that has none: service and port from the compose
// files and the running container, path and texts from the program's list of images. It only reads. With Probe
// it also makes one request per suggestion at the container of the own stack and answers the status and
// whether the texts were found, never a byte of the response. Nothing is stored; the suggestion becomes a
// setting only when a person saves it.
const CheckSuggestCommand = "check.suggest"

// CheckSuggestTimeout bounds how long the service spends on one CheckSuggestCommand, requests included.
const CheckSuggestTimeout = 30 * time.Second

// CheckSuggestArgs are the arguments of CheckSuggestCommand. A Service narrows the answer to the suggestions
// for that service of the stack, a Port with it to the one for that port, so a probe asks only once; neither
// names an address.
type CheckSuggestArgs struct {
	Stack   string `json:"stack"`
	Service string `json:"service,omitempty"`
	Port    int    `json:"port,omitempty"`
	Probe   bool   `json:"probe,omitempty"`
}

// CheckSuggestResult answers CheckSuggestCommand. Existing says the stack already has an HTTP check, so there
// is no suggestion. Choose says there are several suggestions and a person picks one. Reason is a fixed text
// that says why there is none, when there is none and the stack has no check.
type CheckSuggestResult struct {
	Stack       string            `json:"stack"`
	Existing    bool              `json:"existing,omitempty"`
	Choose      bool              `json:"choose,omitempty"`
	Reason      string            `json:"reason,omitempty"`
	Suggestions []CheckSuggestion `json:"suggestions"`
}

// CheckSuggestion is one proposed check. PortSource is compose-expose, compose-ports or container (the ports
// of the image as the running container reports them). Weak says the image has no entry in the list, so only
// the path / and the status 200 are proposed, which shows that something answers and not that the application
// is ready. Probe is set with Probe in the arguments.
type CheckSuggestion struct {
	Service    string      `json:"service"`
	Image      string      `json:"image,omitempty"`
	Port       int         `json:"port"`
	PortSource string      `json:"port_source"`
	Path       string      `json:"path"`
	Status     int         `json:"status"`
	Contains   string      `json:"contains,omitempty"`
	Excludes   string      `json:"excludes,omitempty"`
	Weak       bool        `json:"weak,omitempty"`
	Probe      *CheckProbe `json:"probe,omitempty"`
}

// CheckProbe is the outcome of one request. Status is 0 without an answer, then Failure says why in a fixed
// text. ContainsFound and ExcludesFound are set only for a suggestion with that text. Matches says the status
// is the wanted one, the text was found and the excluded text was not.
type CheckProbe struct {
	Status        int    `json:"status"`
	ContainsFound *bool  `json:"contains_found,omitempty"`
	ExcludesFound *bool  `json:"excludes_found,omitempty"`
	Matches       bool   `json:"matches"`
	Failure       string `json:"failure,omitempty"`
}
