package stacks

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Schemes of an HTTP check that names a service.
const (
	SchemeHTTP  = "http"
	SchemeHTTPS = "https"
)

const maxCheckPath = 2048

var serviceName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

// Target describes where the check looks, for logs and screens: the URL, or the service and its port.
func (h HTTPCheck) Target() string {
	if h.Service == "" {
		return h.URL
	}
	return fmt.Sprintf("service %s, port %d", h.Service, h.Port)
}

// validateTarget reads the address of the check into hc: exactly one of url and service with port.
func validateTarget(h HTTPSettings, hc *HTTPCheck) error {
	byService := h.Service != "" || h.Port != nil || h.Path != "" || h.Scheme != ""
	switch {
	case h.URL != "" && byService:
		return errors.New("check.http: give either url or service with port, not both")
	case h.URL != "":
		u, err := url.Parse(h.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("check.http.url: must be an absolute http or https URL (got %q)", h.URL)
		}
		hc.URL = h.URL
		return nil
	case h.Service == "" && byService:
		return errors.New("check.http.service: needed with port, path and scheme")
	case h.Service == "":
		return errors.New("check.http: give url, or service with port")
	}
	return validateServiceTarget(h, hc)
}

// validateServiceTarget reads the service form of the address into hc.
func validateServiceTarget(h HTTPSettings, hc *HTTPCheck) error {
	if !serviceName.MatchString(h.Service) {
		return fmt.Errorf("check.http.service: %q is not a service name", h.Service)
	}
	if h.Port == nil || *h.Port < 1 || *h.Port > 65535 {
		return errors.New("check.http.port: needed with service, from 1 to 65535")
	}
	hc.Service, hc.Port, hc.Path, hc.Scheme = h.Service, *h.Port, "/", SchemeHTTP
	if h.Path != "" {
		u, err := url.Parse("http://x" + h.Path)
		if err != nil || h.Path[0] != '/' || u.Host != "x" || len(h.Path) > maxCheckPath || strings.ContainsAny(h.Path, "#\x00 ") {
			return fmt.Errorf("check.http.path: must start with / and be a path with an optional query (got %q)", h.Path)
		}
		hc.Path = h.Path
	}
	if h.Scheme != "" {
		if err := oneOf("check.http.scheme", h.Scheme, SchemeHTTP, SchemeHTTPS); err != nil {
			return err
		}
		hc.Scheme = h.Scheme
	}
	return nil
}

// HTTPTargetError is the reason the stack cannot meet the target of an HTTP check as the compose files are.
type HTTPTargetError struct{ Reason string }

func (e *HTTPTargetError) Error() string { return e.Reason }

// HTTPTargetConsequence is what a target the stack does not meet comes to, for the warning and the finding.
const HTTPTargetConsequence = "until the stack meets the target, every run ends as not ready, and an update is rolled back after the observation time"

// CheckHTTPTarget tells whether the service of an HTTP check fits the compose files of the stack: the service
// exists and, for a rootless engine, publishes the port, since only the host port is reachable there. A check
// with a URL always fits. A published port whose container side holds a variable is taken as published.
func CheckHTTPTarget(st Stack, h HTTPCheck, rootless bool) error {
	if h.Service == "" {
		return nil
	}
	known, published := false, false
	for _, f := range st.ComposeFiles {
		data, err := readBounded(st.Dir, f)
		if err != nil {
			return err
		}
		var doc struct {
			Services map[string]struct {
				Ports []any `yaml:"ports"`
			} `yaml:"services"`
		}
		if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
			return fmt.Errorf("%s: %w", f, err)
		}
		svc, ok := doc.Services[h.Service]
		known = known || ok
		for _, p := range svc.Ports {
			published = published || publishesPort(p, h.Port)
		}
	}
	switch {
	case !known:
		return &HTTPTargetError{fmt.Sprintf("check.http.service: the compose files of the stack have no service %q", h.Service)}
	case rootless && !published:
		return &HTTPTargetError{fmt.Sprintf("check.http.port: this container engine is rootless, so service %q must publish port %d "+
			"(ports in the compose file); only the published host port is reachable", h.Service, h.Port)}
	}
	return nil
}

// publishesPort tells whether one entry of a service's ports, in short or long syntax, publishes the container port.
func publishesPort(entry any, port int) bool {
	var target string
	switch v := entry.(type) {
	case int:
		target = strconv.Itoa(v)
	case string:
		target, _, _ = strings.Cut(v[strings.LastIndex(v, ":")+1:], "/")
	case map[string]any:
		target = fmt.Sprint(v["target"])
	default:
		return false
	}
	if strings.Contains(target, "$") {
		return true
	}
	lo, hi, isRange := strings.Cut(target, "-")
	a, errA := strconv.Atoi(lo)
	b := a
	var errB error
	if isRange {
		b, errB = strconv.Atoi(hi)
	}
	return errA == nil && errB == nil && a <= port && port <= b
}

// settings is the file form of the check, with every default written out.
func (h HTTPCheck) settings() *HTTPSettings {
	s := &HTTPSettings{URL: h.URL, Status: ptr(h.Status), ReadyWithin: ptr(durText(h.ReadyWithin)), RequestTimeout: ptr(durText(h.RequestTimeout))}
	if h.Service != "" {
		s.Service, s.Port, s.Path, s.Scheme = h.Service, ptr(h.Port), h.Path, h.Scheme
	}
	if h.Contains != "" {
		s.Contains = ptr(h.Contains)
	}
	if h.Excludes != "" {
		s.Excludes = ptr(h.Excludes)
	}
	return s
}

// UnmetHTTPTarget returns why the stack does not meet the HTTP check of its settings, nil when it does, has no
// such check or cannot be read.
func UnmetHTTPTarget(st Stack, rootless bool) *HTTPTargetError {
	if st.Err != nil || st.Rules == nil || st.Rules.Check.HTTP == nil {
		return nil
	}
	var te *HTTPTargetError
	if err := CheckHTTPTarget(st, *st.Rules.Check.HTTP, rootless); errors.As(err, &te) {
		return te
	}
	return nil
}
