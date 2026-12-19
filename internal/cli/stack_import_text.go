package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
	"github.com/castrowithcee/qatlas-host/internal/stackimport"
)

// importText is the preview for a person: what stands against the import first, then what the stack may do on this
// host, then what comes with it.
func importText(p stackimport.Preview) string {
	var b strings.Builder
	part := func(title string, lines []string) {
		if len(lines) > 0 {
			fmt.Fprintf(&b, "\n%s\n", title)
			for _, l := range lines {
				b.WriteString("  " + plainText(l) + "\n")
			}
		}
	}
	fmt.Fprintf(&b, "Import of the stack %s into %s\n%s\n", plainText(p.Stack), plainText(p.Folder), importSourceText(p))
	b.WriteString(importEngineText(p))
	still := "it stood still meanwhile"
	if !p.Stopped {
		still = "it kept running meanwhile, so its files need not fit together"
	}
	fmt.Fprintf(&b, "Archive %s, %s, written %s by qhost %s on %s; %s.\nSHA-256 %s\n", plainText(p.File), bytesText(uint64(p.Size)), p.Created.UTC().Format(time.RFC3339),
		plainText(p.Version), plainText(p.Architecture), still, p.SHA256)
	var blocks []string
	for _, i := range p.Blocks {
		blocks = append(blocks, importIssueText(i))
	}
	for _, n := range p.NotChecked {
		if n.Blocker {
			blocks = append(blocks, "Not checked: "+n.What+", "+n.Reason)
		}
	}
	part("THE IMPORT IS NOT POSSIBLE:", blocks)
	rights := importRights(p)
	if len(rights) == 0 {
		rights = []string{"nothing beyond a plain container was found"}
	}
	part("!! WHAT THE STACK MAY DO ON THIS HOST. Anyone can make an archive; read every line:", rights)
	var notes []string
	for _, n := range p.Notes {
		notes = append(notes, importIssueText(n))
	}
	part("The source:", notes)
	part("Images:", importImages(p))
	part("Data:", importData(p))
	part("Dumps:", importDumps(p))
	var unchecked []string
	notes = nil
	for _, w := range p.Warnings {
		notes = append(notes, strings.TrimSuffix(w.Reason+": "+strings.Join(w.Items, ", "), ": "))
	}
	for _, n := range p.OldNotChecked {
		notes = append(notes, "not checked on the old host: "+n.Code+", "+n.Reason)
	}
	part("Notes of the export:", notes)
	for _, n := range p.NotChecked {
		if !n.Blocker {
			unchecked = append(unchecked, n.What+": "+n.Reason)
		}
	}
	part("Not checked, so the stack may do more than shown:", unchecked)
	part("Routes and ports of the old host, set up once the stack runs:", importRoutes(p))
	return b.String()
}

// importEngineText names the rootless engine and what becomes of the owners, nothing for the system engine.
func importEngineText(p stackimport.Preview) string {
	if !p.Rootless() {
		return ""
	}
	user, from, to := strings.TrimPrefix(p.Engine, rootlessPrefix), p.Owners.From, p.Owners.To
	return fmt.Sprintf("It goes into the rootless engine of %s. The folder belongs to that user, and every owner in the archive, also in ACLs, gets the number it has in the range of the engine here:\n"+
		"user IDs %s instead of %s, group IDs %s instead of %s (inside:outside:count).\n", user, to.UID.Arg(), from.UID.Arg(), to.GID.Arg(), from.GID.Arg())
}

// fullControl is what a container gets that reaches the engine itself.
func fullControl(p stackimport.Preview) string {
	if p.Rootless() {
		return "full control over the engine and everything its user has"
	}
	return "full control over this host"
}

// importSourceText says what becomes of the folder, and that the import pushes when it does.
func importSourceText(p stackimport.Preview) string {
	switch into := p.Into; {
	case into.Path == "":
		return "The folder becomes a local source of its own without a remote."
	case !p.HostChecked:
		return "The folder joins the source " + plainText(into.Path) + "."
	case into.Remote:
		return "The folder joins the source " + plainText(into.Path) + " in one commit, which is pushed to " + plainText(into.URL) + "."
	default:
		return "The folder joins the source " + plainText(into.Path) + " in one commit. The source has no remote, so nothing is pushed."
	}
}

func importRights(p stackimport.Preview) []string {
	var out []string
	full := fullControl(p)
	for _, r := range p.Rights {
		if r.Key == "privileged" || r.Key == "use_api_socket" {
			out = append(out, "!! "+r.Service+": "+r.Key+" "+r.Value+" ("+full+")")
		}
	}
	for _, m := range p.Mounts {
		line := m.Service + ": mounts " + m.Path
		if m.Target != "" {
			line += ", which leads to " + m.Target
		}
		if m.ReadOnly {
			line += " (read-only)"
		}
		if m.Socket {
			line = "!! " + line + " (reaches the socket of the container engine: " + full + ")"
		}
		out = append(out, line)
	}
	for _, c := range p.Commands {
		words := make([]string, len(c.Words))
		for i, w := range c.Words {
			words[i] = fmt.Sprintf("%q", w)
		}
		out = append(out, "the setting "+c.Setting+" runs: "+strings.Join(words, " "))
	}
	for _, r := range p.Rights {
		if r.Key != "privileged" && r.Key != "use_api_socket" {
			out = append(out, r.Service+": "+r.Key+" "+r.Value)
		}
	}
	for _, f := range p.OutsideFiles {
		out = append(out, "reads a file or folder of this host: "+f)
	}
	for _, s := range p.Builds {
		out = append(out, s+": its image is built on this host from the files of the stack")
	}
	return out
}

func importImages(p stackimport.Preview) []string {
	state := map[string]string{control.ImageLocal: "here already", control.ImageAvailable: "in its registry for this architecture",
		control.ImageOther: "NOT for this architecture", control.ImageUnknown: "not checked"}
	var out []string
	for _, i := range p.Images {
		line := i.Image
		if s := state[i.State]; s != "" {
			line += ": " + s
		}
		if i.Reason != "" {
			line += " (" + i.Reason + ")"
		}
		out = append(out, line)
	}
	return out
}

func importData(p stackimport.Preview) []string {
	out := []string{bytesText(uint64(p.Bytes)) + " in all"}
	for _, f := range p.Folders {
		out = append(out, "folder "+f)
	}
	for _, v := range p.Volumes {
		line := "volume " + v.Name
		if v.Missing {
			line += ", which had no data yet"
		}
		out = append(out, line)
	}
	if len(p.Omitted) > 0 {
		out = append(out, "left out by the export (sockets, pipes, devices): "+limitedList(p.Omitted))
	}
	return out
}

func importDumps(p stackimport.Preview) []string {
	var out []string
	for _, d := range p.Dumps {
		line := strings.TrimSpace(d.Kind + " " + d.Service)
		if d.Load {
			line += ": loaded into the database"
		} else {
			line += ": not loaded, " + d.Reason
		}
		out = append(out, line)
	}
	return out
}

func importRoutes(p stackimport.Preview) []string {
	var out []string
	for _, r := range p.Routes {
		line := "route " + r.Domain + " to " + r.Service
		if r.Port != 0 {
			line += fmt.Sprintf(", port %d", r.Port)
		}
		if r.Cert != "" {
			line += ", certificate " + r.Cert
		}
		out = append(append(out, line+": "+importState[r.State]), outcomeText(r.Outcome)...)
		if text := importDNSText(r); text != "" {
			out = append(out, "  "+text)
		}
	}
	for _, x := range p.Ports {
		line := fmt.Sprintf("port %d of %s", x.Port, x.Service)
		if x.Reason != "" {
			line += ", for the reason " + fmt.Sprintf("%q", x.Reason)
		}
		out = append(append(out, line+": "+importState[x.State]), outcomeText(x.Outcome)...)
	}
	return out
}

var importState = map[string]string{stackimport.StateSetUp: "is set up", stackimport.StateThere: "there already", stackimport.StateConflict: "CONFLICT, not set up",
	stackimport.StateNotPossible: "NOT set up", stackimport.StateUnchecked: "is set up if root finds nothing against it", stackimport.StateClosed: "stays closed"}

// outcomeText is why a route or a port is not simply set up, and what to do.
func outcomeText(o stackimport.Outcome) []string {
	if o.Why == "" {
		return nil
	}
	why := o.Why
	if o.Detail != "" {
		why += " (" + o.Detail + ")"
	}
	out := []string{"  " + strings.TrimSpace(why+". "+o.Fix)}
	if o.Command != "" {
		out = append(out, "  by hand: "+o.Command)
	}
	return out
}

// importDNSText says where the record of a domain points whose certificate needs it to point here.
func importDNSText(r stackimport.Route) string {
	const need = "; the certificate succeeds only once it points to this host, and qhost sets no DNS record"
	switch r.DNS {
	case netshow.DNSHere:
		return "its DNS record points to this host"
	case netshow.DNSElsewhere:
		return "its DNS record points to " + strings.Join(r.Addresses, ", ") + ", no address this host knows as its own" + need
	case netshow.DNSNone:
		return "it has no DNS record" + need
	case netshow.DNSFailed:
		return "its DNS record could not be looked up" + need
	}
	return ""
}
