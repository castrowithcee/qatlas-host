package control

// StackInfo describes one stack of the working copy. Error is set when the stack cannot be read.
type StackInfo struct {
	Name string `json:"name"`
	// Folder is the directory of the stack below Dir, "." for a root stack that is the whole stack folder; it
	// differs from Name when the Compose file names the project.
	Folder string `json:"folder"`
	Update string `json:"update"`
	// Ceiling is the highest release step the stack updates to by itself: patch, minor or major. Empty without settings.
	Ceiling string `json:"ceiling,omitempty"`
	// Major is how a jump across major versions goes: stepwise or direct. Empty without settings.
	Major string `json:"major,omitempty"`
	// Trigger is what makes qhost check the stack's registries: window, interval or webhook. Interval is the
	// seconds between two checks, set for the trigger interval only.
	Trigger  string `json:"trigger"`
	Interval int    `json:"interval,omitempty"`
	// PromoteSource is the stack set as the source of a promotion in the settings; it need not exist.
	PromoteSource string      `json:"promote_source,omitempty"`
	Images        []ImageInfo `json:"images"`
	// Volumes are the names of the named volumes of the stack's compose files, sorted.
	Volumes  []string `json:"volumes,omitempty"`
	Findings int      `json:"findings"`
	// NotUpdated counts the images an update leaves alone; 'stack check' lists them.
	NotUpdated int `json:"not_updated"`
	// Patches counts the images with a fixed tag that have a patch available, a hint only.
	Patches int    `json:"patches,omitempty"`
	Error   string `json:"error,omitempty"`
	// Stopped is set while the stack was stopped through qhost.
	Stopped *HoldInfo `json:"stopped,omitempty"`
	// StoppedOutside is set while containers of the stack are stopped or removed outside qhost.
	StoppedOutside *OutsideStopInfo `json:"stopped_outside,omitempty"`
	// Source and SourceDir are the id and the path of the stack folder the stack comes from; Engine is the engine
	// of its deploy service, empty as in StackStatus.Engine.
	Source    string `json:"source"`
	SourceDir string `json:"source_dir"`
	Engine    string `json:"engine,omitempty"`
	// Collision says why the stack is not deployed when another stack folder holds its name.
	Collision string `json:"collision,omitempty"`
	// BlockedPorts are the sorted host ports the stack publishes to the outside that the firewall, which also
	// decides for containers, does not let through. Empty when the firewall does not cover containers or it is unknown.
	BlockedPorts []int `json:"blocked_ports,omitempty"`
	// PublishedPorts are the host ports the compose files publish to the outside. PortsUnknown tells that not all of
	// them can be read, so the stack may publish any other too.
	PublishedPorts []PublishedPort `json:"published_ports,omitempty"`
	PortsUnknown   bool            `json:"ports_unknown,omitempty"`
}

// ImageInfo is a service image whose tag is a variable; Version is empty when no value is set.
type ImageInfo struct {
	Service string `json:"service"`
	Image   string `json:"image"`
	Var     string `json:"var"`
	Version string `json:"version"`
}
