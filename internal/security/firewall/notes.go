package firewall

import (
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// A Note says something the reader of the report must know. The Code is fixed and the Args fill its placeholders, so
// an interface can show the note in its own language; Text is the English sentence the command prints.
type Note struct {
	Code string   `json:"code"`
	Args []string `json:"args,omitempty"`
}

// The codes of the notes. Args are named where a code has any.
const (
	NotePlesk        = "plesk"         // no args
	NoteUFWOff       = "ufw-off"       // no args
	NoteNoneNoRoot   = "none-no-root"  // no args
	NoteHandLoaded   = "hand-loaded"   // no args
	NoteNone         = "none"          // no args
	NoteNeedsRoot    = "needs-root"    // no args
	NoteUnsupported  = "unsupported"   // kind
	NoteRulesFailed  = "rules-failed"  // no args
	NoteNoServices   = "no-services"   // reason
	NoteNoDeploy     = "no-deploy"     // no args
	NoteEngineFailed = "engine-failed" // engine, reason
	NotePortsFailed  = "ports-failed"  // container, reason
	NoteBareEngines  = "bare-engines"  // no args
	// NoteContainersInactive is the firewall for containers under firewalld, set up but not loaded since the start.
	NoteContainersInactive = "containers-inactive" // no args
)

var noteText = map[string]string{
	NotePlesk:        "Plesk leads this firewall: qhost only assesses it and changes it only after you take it over",
	NoteUFWOff:       "ufw is installed but turned off",
	NoteNoneNoRoot:   "no firewall service is active; rules loaded by hand are visible only to root",
	NoteHandLoaded:   "the rules were loaded by hand or by another tool, no firewall service leads them",
	NoteNone:         "no firewall is active",
	NoteNeedsRoot:    NeedsRootNote,
	NoteUnsupported:  "the rules of %s cannot be assessed by qhost yet",
	NoteRulesFailed:  "the rules of the firewall could not be read; whether it lets a port through is unknown",
	NoteNoServices:   "the deploy services could not be listed, so the ports of containers are not shown: %s",
	NoteNoDeploy:     "no deploy service is set up, so the ports of containers are not shown",
	NoteEngineFailed: "the deploy service of the %s engine could not be asked (%s), so its container ports are not shown",
	NotePortsFailed:  "the ports of the container %s could not be read (%s)",
	NoteBareEngines:  "containers of Docker engines without a deploy service are not read",
	NoteContainersInactive: "the firewall for containers of qhost is set up, but its table was not loaded at the start (the unit " + hostfirewall.ContainerUnit +
		" is not active), so Docker publishes ports past firewalld; check 'systemctl status " + hostfirewall.ContainerUnit + "' and, with SELinux, the journal",
}

// Text is the English sentence of the note.
func (n Note) Text() string {
	args := make([]any, len(n.Args))
	for i, a := range n.Args {
		args[i] = a
	}
	return fmt.Sprintf(noteText[n.Code], args...)
}

// AddNotes adds notes to the report, as items and as their English sentences.
func (r *Report) AddNotes(notes ...Note) {
	for _, n := range notes {
		r.Items = append(r.Items, n)
		r.Notes = append(r.Notes, n.Text())
	}
}
