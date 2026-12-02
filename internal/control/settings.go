package control

// StackRetentionSettings keep a backup while it is among the newest Keep and younger than MaxAgeDays, for
// each limit that is set; Keep is 7 when neither is set.
type StackRetentionSettings struct {
	Keep       int `json:"keep,omitempty"`
	MaxAgeDays int `json:"max_age_days,omitempty"`
}

// StackCheckSettings say when a deployed stack counts as healthy.
type StackCheckSettings struct {
	Containers *bool              `json:"containers,omitempty"`
	HTTP       *StackHTTPSettings `json:"http,omitempty"`
}

// StackHTTPSettings are an HTTP probe: the URL, or the container port of a Service of the stack (Path "/" and
// Scheme "http" by default, "https" without checking the certificate), must answer Status (200 by default) within ReadyWithin, how
// long a run waits after the start, a Go duration from 1s to 60m (5m by default). RequestTimeout is the time
// of one request, from 1s to ReadyWithin (10s by default). Timeout is the field of format 1, which is still
// read from stored proposals and never written. Contains must appear and Excludes must not appear in the
// first 64 KiB of the response; both are fixed texts that count case.
type StackHTTPSettings struct {
	URL            string `json:"url,omitempty"`
	Service        string `json:"service,omitempty"`
	Port           int    `json:"port,omitempty"`
	Path           string `json:"path,omitempty"`
	Scheme         string `json:"scheme,omitempty"`
	Status         int    `json:"status,omitempty"`
	ReadyWithin    string `json:"ready_within,omitempty"`
	RequestTimeout string `json:"request_timeout,omitempty"`
	Timeout        string `json:"timeout,omitempty"`
	Contains       string `json:"contains,omitempty"`
	Excludes       string `json:"excludes,omitempty"`
}

// StackPromoteSettings say how a promotion into the stack is judged. CompareImages (false when left out) makes
// it refuse unless the images the target loads are the ones the source runs, by their fingerprints.
type StackPromoteSettings struct {
	CompareImages *bool `json:"compare_images,omitempty"`
}
