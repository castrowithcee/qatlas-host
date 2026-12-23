package traefikfilter

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/url"
	"time"
)

type event struct {
	Type     string `json:"Type"`
	Action   string `json:"Action"`
	Actor    actor  `json:"Actor"`
	Time     int64  `json:"time"`
	TimeNano int64  `json:"timeNano"`
}

type actor struct {
	ID         string            `json:"ID"`
	Attributes map[string]string `json:"Attributes,omitempty"`
}

// eventActions are the actions the provider reacts to. Others can quote the command of a container, as the
// actions of an exec do.
var eventActions = map[string]bool{
	"start": true, "die": true,
	"health_status": true, "health_status: healthy": true, "health_status: unhealthy": true,
	"health_status: starting": true,
}

// events streams the container events of the engine until the proxy or the service goes. The attributes, which
// hold the name, the image and every label, are read to decide and never sent.
func (f *filter) events(w http.ResponseWriter, r *http.Request, version string) {
	query := url.Values{"filters": {`{"type":{"container":true},"label":{"` + enableLabel + `=true":true}}`}}
	resp := f.get(r.Context(), w, version+"/events", query)
	if resp == nil {
		return
	}
	defer func() { _ = resp.Body.Close() }()
	out := http.NewResponseController(w)
	// A proxy that stops reading must not hold the stream for ever.
	send := func(e *event) bool {
		if out.SetWriteDeadline(time.Now().Add(engineTimeout)) != nil {
			return false
		}
		if e != nil && json.NewEncoder(w).Encode(e) != nil {
			return false
		}
		return out.Flush() == nil
	}
	w.Header().Set("Content-Type", "application/json")
	// The provider waits for the headers before it goes on.
	if !send(nil) {
		return
	}
	f.watched()
	lines := bufio.NewScanner(resp.Body)
	lines.Buffer(make([]byte, 64<<10), maxEventBytes)
	for lines.Scan() {
		var e event
		if json.Unmarshal(lines.Bytes(), &e) != nil || e.Type != "container" || !eventActions[e.Action] || !enabled(e.Actor.Attributes) {
			continue
		}
		e.Actor.Attributes = nil
		if !send(&e) {
			return
		}
	}
}
