package stacks

// RetentionSettings is the retention of BackupSettings.
type RetentionSettings struct {
	Keep       *int `yaml:"keep,omitempty" json:"keep,omitempty"`
	MaxAgeDays *int `yaml:"max_age_days,omitempty" json:"max_age_days,omitempty"`
}

// CheckSettings is the check section of Settings.
type CheckSettings struct {
	Containers *bool         `yaml:"containers,omitempty" json:"containers,omitempty"`
	HTTP       *HTTPSettings `yaml:"http,omitempty" json:"http,omitempty"`
}

// HTTPSettings is the HTTP probe of CheckSettings.
type HTTPSettings struct {
	// URL is a fixed address. Service, Port, Path and Scheme name an application of the stack instead; exactly
	// one of the two forms is set.
	URL     string `yaml:"url,omitempty" json:"url,omitempty"`
	Service string `yaml:"service,omitempty" json:"service,omitempty"`
	Port    *int   `yaml:"port,omitempty" json:"port,omitempty"`
	Path    string `yaml:"path,omitempty" json:"path,omitempty"`
	Scheme  string `yaml:"scheme,omitempty" json:"scheme,omitempty"`
	Status  *int   `yaml:"status,omitempty" json:"status,omitempty"`
	// ReadyWithin is how long a run waits for the answer after the start, RequestTimeout the time of one
	// request; Timeout is the field of format 1 and is refused in format 2.
	ReadyWithin    *string `yaml:"ready_within,omitempty" json:"ready_within,omitempty"`
	RequestTimeout *string `yaml:"request_timeout,omitempty" json:"request_timeout,omitempty"`
	Timeout        *string `yaml:"timeout,omitempty" json:"timeout,omitempty"`
	// Contains and Excludes are fixed texts the start of the response must (not) contain; nil is unset.
	Contains *string `yaml:"contains,omitempty" json:"contains,omitempty"`
	Excludes *string `yaml:"excludes,omitempty" json:"excludes,omitempty"`
}

// PromoteSettings is the promote section of Settings.
type PromoteSettings struct {
	CompareImages *bool `yaml:"compare_images,omitempty" json:"compare_images,omitempty"`
}

func (p *PromoteSettings) compare() bool {
	return p != nil && p.CompareImages != nil && *p.CompareImages
}

// promoteSettings is the promote section of the rules, nil when off: the settings of a stack that never
// turned it on stay as they are.
func (r *Rules) promoteSettings() *PromoteSettings {
	if !r.PromoteCompare {
		return nil
	}
	return &PromoteSettings{CompareImages: ptr(true)}
}

// ComparesPromotion says whether a promotion into the stack compares the fingerprints of the images with the
// source's, see Rules.PromoteCompare.
func (s Stack) ComparesPromotion() bool { return s.Rules != nil && s.Rules.PromoteCompare }
