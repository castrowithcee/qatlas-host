package hostchange

import (
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"io/fs"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// recordWrites records what the change writes to the list of open ports and the reasons; see fileState.writes.
func (c *firewallChange) recordWrites(ctx context.Context) {
	c.st.File.writes(ctx, c.want)
	if c.st.Reasons != nil {
		c.st.Reasons.writes(ctx, c.wantReasons)
	}
	if c.st.Table != nil {
		c.st.Table.writes(ctx, c.wantTable)
	}
}

// settleFiles completes the files of a change that did not finish.
func (st *firewallState) settleFiles() error {
	if err := st.File.settle(nil); err != nil || st.Reasons == nil {
		return err
	}
	return st.Reasons.settle(nil)
}

// cutOffEnable completes the state of a firewall.enable that did not finish.
func (h FirewallHost) cutOffEnable(_ context.Context, st *enableState) error {
	there := hostfirewall.PackageInstalled(h.Env.FS, ufwPackage)
	if st.Firewall == fwFirewalld {
		there = h.hasFirewalld()
	}
	if st.Installed && !there {
		st.Missing, st.Installed, st.Docker = true, false, false
	}
	for i := range st.Files {
		f := &st.Files[i]
		var made func([]byte) bool
		switch f.Path {
		case h.Root + ufwConf:
			continue // see seal
		case h.Root + ufwDefault:
			made = f.onlyPolicyChanged
		case h.Root + ufwUser4, h.Root + ufwUser6:
			made = func(now []byte) bool {
				return slices.EqualFunc(otherTuples(now, st.SSH), otherTuples(f.Content, st.SSH),
					func(a, b hostfirewall.UFWTuple) bool { return reflect.DeepEqual(a, b) })
			}
		case h.zonePath(st.Zone):
			made = func(now []byte) bool { return h.onlySSHAdded(st, f, now) }
		}
		if err := f.settle(made); err != nil {
			return err
		}
	}
	return nil
}

// onlyPolicyChanged says that the defaults of ufw differ from before in the policy for incoming connections only. A file
// that was not there came with the package.
func (f *fileState) onlyPolicyChanged(now []byte) bool {
	rest := func(data []byte) []string {
		return slices.DeleteFunc(strings.Split(strings.TrimSpace(string(data)), "\n"), func(l string) bool {
			return strings.HasPrefix(strings.TrimSpace(l), "DEFAULT_INPUT_POLICY=")
		})
	}
	return !f.Existed || slices.Equal(rest(now), rest(f.Content))
}

// otherTuples are the rules of a rule file of ufw without those that let everyone in on one of the ports of SSH.
func otherTuples(data []byte, ssh []int) []hostfirewall.UFWTuple {
	return slices.DeleteFunc(hostfirewall.ParseUFWTuples(data), func(t hostfirewall.UFWTuple) bool {
		return t.Everyone && t.Opens() && t.Protocol == "tcp" && len(t.Ports) == 1 && t.Ports[0].Low == t.Ports[0].High &&
			slices.Contains(ssh, t.Ports[0].Low)
	})
}

// onlySSHAdded says that the zone differs from before in what opens SSH only. firewalld writes the whole zone anew, so a
// zone without a file here is compared with the one firewalld comes with.
func (h FirewallHost) onlySSHAdded(st *enableState, f *fileState, now []byte) bool {
	before := f.Content
	if !f.Existed {
		before, _ = fs.ReadFile(h.Env.FS, "usr/lib/firewalld/zones/"+st.Zone+".xml")
	}
	was, err := zoneEntries(before, st.SSH)
	is, nowErr := zoneEntries(now, st.SSH)
	return err == nil && nowErr == nil && slices.Equal(was, is)
}

// zoneEntries are the elements and texts of a zone file in a fixed order, without those that open SSH.
func zoneEntries(data []byte, ssh []int) ([]string, error) {
	drop := []string{"zone", "service name=" + firewalldSSH}
	for _, p := range ssh {
		drop = append(drop, "port port="+strconv.Itoa(p)+" protocol=tcp")
	}
	var out []string
	for d := xml.NewDecoder(bytes.NewReader(data)); ; {
		token, err := d.Token()
		if err == io.EOF {
			slices.Sort(out)
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		entry := ""
		switch e := token.(type) {
		case xml.StartElement:
			attrs := make([]string, len(e.Attr))
			for i, a := range e.Attr {
				attrs[i] = " " + a.Name.Local + "=" + a.Value
			}
			slices.Sort(attrs)
			entry = e.Name.Local + strings.Join(attrs, "")
		case xml.CharData:
			entry = strings.Join(strings.Fields(string(e)), " ")
		}
		if entry != "" && !slices.Contains(drop, entry) {
			out = append(out, entry)
		}
	}
}
