package control

// NotifyAddArgs are the arguments of NotifyAddCommand. Name is 1 to 32 characters: lowercase letters, digits
// and '-', starting with a letter. Events lists the events the channel receives; none means all. Secret is the
// part that grants the right to send: the URL of a webhook or of a Slack incoming webhook, the token of a
// Telegram bot, or the password of an SMTP account (required with User, otherwise absent). Key is the signing
// key of a webhook and required there. The other fields belong to one type each: Host, Port (0 for the default
// of the security), Security ("starttls", the default, or "tls"), User, From and To to smtp; ChatID and
// BaseURL (optional) to telegram. A field of another type is refused.
type NotifyAddArgs struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Events   []string `json:"events,omitempty"`
	Secret   string   `json:"secret,omitempty"`
	Key      string   `json:"key,omitempty"`
	Host     string   `json:"host,omitempty"`
	Port     int      `json:"port,omitempty"`
	Security string   `json:"security,omitempty"`
	User     string   `json:"user,omitempty"`
	From     string   `json:"from,omitempty"`
	To       []string `json:"to,omitempty"`
	ChatID   string   `json:"chat_id,omitempty"`
	BaseURL  string   `json:"base_url,omitempty"`
	// SendLogs turns on the last log lines of the containers that were not ready in rolled-back and
	// rollback-failed. Only notify.add sets it; a proposal cannot.
	SendLogs bool `json:"send_logs,omitempty"`
	// DigestWait is accepted and ignored: an earlier release sent the quiet time of a channel, which is now the
	// same for every channel. ImmediateEvents are the events, among those the channel receives, that never wait
	// in addition to the urgent ones.
	DigestWait      *int     `json:"digest_wait,omitempty"`
	ImmediateEvents []string `json:"immediate_events,omitempty"`
	// Report is how often a channel of the host gets the security report: "off", "daily" or "weekly" (the
	// default). A channel of a deploy instance has none and refuses it.
	Report string `json:"report,omitempty"`
	// SenderName, AccentColor ("#rrggbb"), Footer and Logo are the own look of an smtp channel, all optional and
	// refused for another type. Logo is the content of a PNG or JPEG file of at most 32 KiB; the service checks and
	// keeps it, the caller reads the file.
	SenderName  string `json:"sender_name,omitempty"`
	AccentColor string `json:"accent_color,omitempty"`
	Footer      string `json:"footer,omitempty"`
	Logo        []byte `json:"logo,omitempty"`
}

// NotifySetArgs are the arguments of NotifySetCommand: the name of an existing channel and the non-secret settings
// to change. A field that is absent (nil, empty or 0) leaves the stored value as it is, so a setting cannot be
// cleared, only replaced. The name and the type of a channel and its secret parts cannot be changed. Events
// replaces the whole list; when it does and ImmediateEvents is absent, the immediate events the channel no longer
// receives are dropped. The channel is checked like one added by NotifyAddCommand.
type NotifySetArgs struct {
	Name            string   `json:"name"`
	Events          []string `json:"events,omitempty"`
	Host            string   `json:"host,omitempty"`
	Port            int      `json:"port,omitempty"`
	Security        string   `json:"security,omitempty"`
	User            string   `json:"user,omitempty"`
	From            string   `json:"from,omitempty"`
	To              []string `json:"to,omitempty"`
	ChatID          string   `json:"chat_id,omitempty"`
	BaseURL         string   `json:"base_url,omitempty"`
	SendLogs        *bool    `json:"send_logs,omitempty"`
	DigestWait      *int     `json:"digest_wait,omitempty"` // accepted and ignored, see NotifyAddArgs
	ImmediateEvents []string `json:"immediate_events,omitempty"`
	Report          string   `json:"report,omitempty"` // see NotifyAddArgs
	// SenderName, AccentColor and Footer change the own look of an smtp channel like the other settings, except
	// that an empty one clears the setting and nil leaves it. Logo replaces the stored logo, ClearLogo removes it.
	SenderName  *string `json:"sender_name,omitempty"`
	AccentColor *string `json:"accent_color,omitempty"`
	Footer      *string `json:"footer,omitempty"`
	Logo        []byte  `json:"logo,omitempty"`
	ClearLogo   bool    `json:"clear_logo,omitempty"`
}

// NotifyNameArgs are the arguments of NotifyRemoveCommand and NotifyTestCommand.
type NotifyNameArgs struct {
	Name string `json:"name"`
}

// NotifyChannelInfo describes one channel without any secret part.
type NotifyChannelInfo struct {
	Name            string   `json:"name"`
	Type            string   `json:"type"`
	Events          []string `json:"events"`
	Host            string   `json:"host,omitempty"`
	Port            int      `json:"port,omitempty"`
	Security        string   `json:"security,omitempty"`
	User            string   `json:"user,omitempty"`
	From            string   `json:"from,omitempty"`
	To              []string `json:"to,omitempty"`
	ChatID          string   `json:"chat_id,omitempty"`
	BaseURL         string   `json:"base_url,omitempty"`
	SendLogs        bool     `json:"send_logs,omitempty"`
	ImmediateEvents []string `json:"immediate_events,omitempty"`
	Report          string   `json:"report,omitempty"`
	SenderName      string   `json:"sender_name,omitempty"`
	AccentColor     string   `json:"accent_color,omitempty"`
	Footer          string   `json:"footer,omitempty"`
	// HasLogo tells that a logo is stored; the file itself is never listed.
	HasLogo bool `json:"has_logo,omitempty"`
}
