package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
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
	part("Routes and ports of the old host, not set up by the import:", importRoutes(p))
	return b.String()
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
	for _, r := range p.Rights {
		if r.Key == "privileged" || r.Key == "use_api_socket" {
			out = append(out, "!! "+r.Service+": "+r.Key+" "+r.Value+" (full control over this host)")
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
			line = "!! " + line + " (reaches the socket of the container engine: full control over this host)"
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
		out = append(out, "route "+r.Domain+" to "+r.Service)
	}
	for _, x := range p.Ports {
		line := fmt.Sprintf("port %d of %s", x.Port, x.Service)
		if x.Open {
			line += ", was open in the firewall"
			if x.Reason != "" {
				line += ": " + x.Reason
			}
		}
		out = append(out, line)
	}
	return out
}
