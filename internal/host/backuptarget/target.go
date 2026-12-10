// Package backuptarget describes the targets that the backups of the host go to: a folder on the host or an extra
// disk, an SFTP server, an S3 bucket or a restic REST server. The list of targets holds no secret and lives in
// FilePath. The key of the backups and the access to a target are encrypted with systemd-creds below
// CredentialDir, and the commands that use them let systemd decrypt them into the private credential folder of a
// transient unit, so a secret never reaches a command line, the environment or the disk in plain text. The package
// builds texts and argument lists only and runs nothing.
package backuptarget

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Kind is the kind of a target.
type Kind string

const (
	KindLocal Kind = "local"
	KindSFTP  Kind = "sftp"
	KindS3    Kind = "s3"
	KindREST  Kind = "rest"
)

// Kinds lists the kinds in the order they are offered.
var Kinds = []Kind{KindLocal, KindSFTP, KindS3, KindREST}

// The ways an SFTP target logs in.
const (
	AuthKey      = "key"
	AuthPassword = "password"
)

// Target is one target as the list keeps it. It holds no secret.
type Target struct {
	Kind Kind `json:"kind"`
	// Path is the folder of the repository: absolute on the host for local, on the server for sftp, the prefix
	// in the bucket for s3.
	Path string `json:"path,omitempty"`
	// Host, Port, User and Auth reach an SFTP server; User is also the user of a REST server.
	Host string `json:"host,omitempty"`
	Port int    `json:"port,omitempty"`
	User string `json:"user,omitempty"`
	Auth string `json:"auth,omitempty"`
	// Endpoint (scheme, host and port) and Bucket name the S3 storage.
	Endpoint string `json:"endpoint,omitempty"`
	Bucket   string `json:"bucket,omitempty"`
	// URL is the address of a REST server without credentials.
	URL string `json:"url,omitempty"`
	// Tool keeps the backups; empty is restic (Program), so a target listed before the choice stays with restic.
	Tool Tool `json:"tool,omitempty"`
}

var (
	namePattern   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	hostPattern   = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
	userPattern   = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,63}$`)
	pathPattern   = regexp.MustCompile(`^[A-Za-z0-9._/@+-]{1,512}$`)
	bucketPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
)

// ValidName reports whether name can name a target: 1 to 32 lowercase letters, digits and dashes, starting with a
// letter. It is part of the names of the credentials and units.
func ValidName(name string) bool { return namePattern.MatchString(name) }

// settingKeys are the settings each kind takes.
var settingKeys = map[Kind][]string{
	KindLocal: {"path", "tool"},
	KindSFTP:  {"auth", "host", "path", "port", "tool", "user"},
	KindS3:    {"bucket", "endpoint", "path", "tool"},
	KindREST:  {"tool", "url", "user"},
}

// ParseArgs reads a target from its kind and its settings as key=value, as Args writes them.
func ParseArgs(kind string, settings []string) (Target, error) {
	t := Target{Kind: Kind(kind)}
	keys, ok := settingKeys[t.Kind]
	if !ok {
		return Target{}, fmt.Errorf("unknown kind of target %q; use local, sftp, s3 or rest", kind)
	}
	seen := map[string]bool{}
	for _, kv := range settings {
		k, v, ok := strings.Cut(kv, "=")
		switch {
		case !ok:
			return Target{}, fmt.Errorf("a setting is given as key=value, not %q", kv)
		case !slices.Contains(keys, k):
			return Target{}, fmt.Errorf("a target of kind %s takes the settings %s, not %q", kind, strings.Join(keys, ", "), k)
		case seen[k]:
			return Target{}, fmt.Errorf("the setting %s is given twice", k)
		}
		seen[k] = true
		if err := t.set(k, v); err != nil {
			return Target{}, err
		}
	}
	if t.Kind == KindSFTP && t.Port == 0 {
		t.Port = 22
	}
	return t, t.Validate()
}

func (t *Target) set(k, v string) error {
	switch k {
	case "path":
		t.Path = v
	case "host":
		t.Host = v
	case "port":
		p, err := strconv.Atoi(v)
		if err != nil || p < 1 || p > 65535 {
			return fmt.Errorf("the port %q is not a number from 1 to 65535", v)
		}
		t.Port = p
	case "user":
		t.User = v
	case "auth":
		t.Auth = v
	case "endpoint":
		t.Endpoint = v
	case "bucket":
		t.Bucket = v
	case "url":
		t.URL = v
	case "tool":
		t.Tool = Tool(v)
		if t.Tool == ToolRestic {
			t.Tool = ""
		}
	}
	return nil
}

// Args is the kind followed by the settings as key=value, in a fixed order; ParseArgs reads them back.
func (t Target) Args() []string {
	out := []string{string(t.Kind)}
	for _, kv := range []struct{ k, v string }{
		{"auth", t.Auth}, {"bucket", t.Bucket}, {"endpoint", t.Endpoint}, {"host", t.Host}, {"path", t.Path},
		{"port", portText(t.Port)}, {"tool", string(t.Tool)}, {"url", t.URL}, {"user", t.User},
	} {
		if kv.v != "" {
			out = append(out, kv.k+"="+kv.v)
		}
	}
	return out
}

func portText(p int) string {
	if p == 0 {
		return ""
	}
	return strconv.Itoa(p)
}

// Validate checks the settings of the kind; the values reach command lines as single arguments and, for SFTP,
// the ssh command that restic and borg split at spaces, so they hold no space, quote or control character.
func (t Target) Validate() error {
	var err error
	switch t.Kind {
	case KindLocal:
		err = t.validateLocal()
	case KindSFTP:
		err = t.validateSFTP()
	case KindS3:
		err = t.validateS3()
	case KindREST:
		err = t.validateREST()
	default:
		err = fmt.Errorf("unknown kind of target %q", t.Kind)
	}
	if err != nil {
		return err
	}
	return t.validateTool()
}

// validateTool allows borg only where it reaches the repository: a folder on the host or an SSH server, on which
// borg runs as well (borg serve), where SFTP alone is not enough.
func (t Target) validateTool() error {
	switch {
	case t.Tool == "" || t.Tool == ToolRestic:
		return nil
	case t.Tool != ToolBorg:
		return fmt.Errorf("tool must be restic or borg, not %q", t.Tool)
	case t.Kind != KindLocal && t.Kind != KindSFTP:
		return fmt.Errorf("borg reaches only a folder on the host or an SSH server that runs borg; a target of kind %s needs restic", t.Kind)
	}
	return nil
}

func (t Target) validateLocal() error {
	if !pathPattern.MatchString(t.Path) || !path.IsAbs(t.Path) || path.Clean(t.Path) != t.Path || t.Path == "/" {
		return fmt.Errorf("path must be a clean absolute folder other than /, of letters, digits and . _ / @ + -, not %q", t.Path)
	}
	return nil
}

func (t Target) validateSFTP() error {
	switch {
	case !hostPattern.MatchString(t.Host):
		return fmt.Errorf("host must be a host name or IPv4 address, not %q", t.Host)
	case !userPattern.MatchString(t.User):
		return fmt.Errorf("user must be a user name of letters, digits and _ . -, not %q", t.User)
	case t.Port < 1 || t.Port > 65535:
		return fmt.Errorf("port must be from 1 to 65535")
	case t.Auth != AuthKey && t.Auth != AuthPassword:
		return fmt.Errorf("auth must be key or password, not %q", t.Auth)
	}
	return checkRelativeOrAbsolute(t.Path, true)
}

func (t Target) validateS3() error {
	if err := checkServerURL("endpoint", t.Endpoint, false); err != nil {
		return err
	}
	if !bucketPattern.MatchString(t.Bucket) {
		return fmt.Errorf("bucket must have 3 to 63 lowercase letters, digits, dots and dashes, not %q", t.Bucket)
	}
	if t.Path == "" {
		return nil
	}
	if strings.HasPrefix(t.Path, "/") {
		return fmt.Errorf("path in a bucket starts without /, not %q", t.Path)
	}
	return checkRelativeOrAbsolute(t.Path, false)
}

func (t Target) validateREST() error {
	if err := checkServerURL("url", t.URL, true); err != nil {
		return err
	}
	if t.User != "" && !userPattern.MatchString(t.User) {
		return fmt.Errorf("user must be a user name of letters, digits and _ . -, not %q", t.User)
	}
	return nil
}

func checkRelativeOrAbsolute(p string, required bool) error {
	if p == "" && !required {
		return nil
	}
	if !pathPattern.MatchString(p) || path.Clean(p) != p || p == "/" || p == "." || slices.Contains(strings.Split(p, "/"), "..") {
		return fmt.Errorf("path must be a clean folder of letters, digits and . _ / @ + -, not %q", p)
	}
	return nil
}

// checkServerURL accepts http or https with a host and an optional port; withPath also allows a clean path.
func checkServerURL(field, raw string, withPath bool) error {
	parts := "an optional port"
	if withPath {
		parts += " and path"
	}
	if u, err := url.Parse(raw); err != nil || !plainServerURL(u, raw) || !serverPathAllowed(u.Path, withPath) {
		return fmt.Errorf("%s must be http:// or https:// with a host name and %s, not %q", field, parts, raw)
	}
	return nil
}

// plainServerURL reports whether u is http or https with a valid host and port and nothing else but a path.
func plainServerURL(u *url.URL, raw string) bool {
	if (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		u.Opaque != "" || u.String() != raw || !hostPattern.MatchString(u.Hostname()) {
		return false
	}
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		return err == nil && n >= 1 && n <= 65535
	}
	return true
}

func serverPathAllowed(p string, withPath bool) bool {
	if p == "" || p == "/" {
		return true
	}
	return withPath && checkRelativeOrAbsolute(strings.TrimSuffix(p, "/"), true) == nil
}

// NeedsAccess reports whether the target needs a secret to be reached: SFTP and S3 always, a REST server with a user.
func (t Target) NeedsAccess() bool {
	return t.Kind == KindSFTP || t.Kind == KindS3 || (t.Kind == KindREST && t.User != "")
}

// Repository is the repository of the tool without credentials, as the list shows it. borg reaches an SSH server
// with a path relative to the home of the user through /./.
func (t Target) Repository() string {
	if t.Program() == ToolBorg && t.Kind == KindSFTP {
		p := t.Path
		if !strings.HasPrefix(p, "/") {
			p = "/./" + p
		}
		return "ssh://" + t.User + "@" + t.Host + ":" + strconv.Itoa(t.Port) + p
	}
	switch t.Kind {
	case KindSFTP:
		return "sftp:" + t.User + "@" + t.Host + ":" + t.Path
	case KindS3:
		r := "s3:" + strings.TrimSuffix(t.Endpoint, "/") + "/" + t.Bucket
		if t.Path != "" {
			r += "/" + t.Path
		}
		return r
	case KindREST:
		return "rest:" + t.URL
	}
	return t.Path
}
