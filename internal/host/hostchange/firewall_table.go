package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// Where firewalld leads, the firewall for containers is the nftables table of hostfirewall.ContainerTableFile, loaded by
// the unit hostfirewall.ContainerUnit (firewall_containers_table.go). While it is set up, firewall.open and
// firewall.close and their undo write the file again for the ports of the running default zone and load it with
// nft -f, which replaces the table in one transaction; firewalld is never reloaded.

func (h FirewallHost) tablePath() string { return h.Root + hostfirewall.ContainerTableFile }
func (h FirewallHost) unitPath() string  { return h.Root + hostfirewall.ContainerUnitPath }

func (h FirewallHost) tableLoad() Command { return Command{Argv: []string{"nft", "-f", h.tablePath()}} }

// tableUnload removes the table; the empty table first, in the same transaction, makes it succeed without one.
var tableUnload = Command{Argv: []string{"nft", "add table " + hostfirewall.ContainerTableName + "; delete table " + hostfirewall.ContainerTableName}}

// tableCommands write the file of the table with content and load it.
func (h FirewallHost) tableCommands(content []byte) []Command {
	in, _ := json.Marshal(writeInput{Content: content})
	return []Command{{Argv: []string{stepFileWrite, h.tablePath()}, Builtin: true, Secret: in, SecretLabel: contentLabel}, h.tableLoad()}
}

// readTable reads the file of the table and the unit as root. Both missing is off, both as qhost writes them is on;
// anything else is refused, since qhost cannot tell whose they are.
func (h FirewallHost) readTable() (table, unit fileState, on bool, err error) {
	if table, err = captureFileOrMissingFolder(h.tablePath()); err != nil {
		return
	}
	if unit, err = captureFileOrMissingFolder(h.unitPath()); err != nil {
		return
	}
	switch {
	case !table.Existed && !unit.Existed:
		return table, unit, false, nil
	case table.Existed && unit.Existed && string(unit.Content) == hostfirewall.ContainerUnitContent:
		if _, perr := hostfirewall.ParseContainerTable(table.Content); perr != nil {
			return table, unit, false, Refusef("%v; qhost leaves it as it is", perr)
		}
		return table, unit, true, nil
	}
	return table, unit, false, Refusef("%s and %s are not both there as qhost writes them, so qhost cannot tell whose they are and leaves them as they are",
		hostfirewall.ContainerTableFile, hostfirewall.ContainerUnitPath)
}

// tableOn tells a plan, before its capture, whether the firewall for containers is set up under firewalld. It reads
// the unit, which every user may read; the capture reads both files as root.
func (h FirewallHost) tableOn() bool {
	if h.Env.FS == nil {
		return false
	}
	_, err := fs.Stat(h.Env.FS, strings.TrimPrefix(hostfirewall.ContainerUnitPath, "/"))
	return err == nil
}

// withTable names in the preview and the sentence what Resolve adds while the table is set up.
func (h FirewallHost) withTable(p Plan) Plan {
	if !h.tableOn() {
		return p
	}
	p.Sentence += fmt.Sprintf(" The firewall for containers is on, so qhost also writes the ports of the zone into %s and loads the "+
		"table %s from it again with nft, which decides for the ports of containers; firewalld is not reloaded.",
		hostfirewall.ContainerTableFile, hostfirewall.ContainerTableName)
	p.Commands = append(p.Commands, h.tableCommands(nil)...)
	return p
}

// tableLoaded reads whether nftables holds the table; an error means it cannot be told.
func (h FirewallHost) tableLoaded(ctx context.Context) (bool, error) {
	out, err := h.Env.Run(ctx, "nft", "list", "tables")
	if err != nil {
		return false, errors.New("the tables of nftables cannot be read (nft list tables)")
	}
	return hostfirewall.ContainerTableLoaded(string(out)), nil
}

// checkTable checks that the file holds content and the table is loaded.
func (h FirewallHost) checkTable(ctx context.Context, content []byte) error {
	if got, err := os.ReadFile(h.tablePath()); err != nil || string(got) != string(content) {
		return fmt.Errorf("%s does not hold the ports of the zone after the change", hostfirewall.ContainerTableFile)
	}
	if on, err := h.tableLoaded(ctx); err != nil || !on {
		return fmt.Errorf("nftables does not hold the table %s after the change", hostfirewall.ContainerTableName)
	}
	return nil
}

// captureTable records the file of the table while it is set up and makes it for the ports of the running zone
// after the change.
func (c *firewallChange) captureTable(running []string) error {
	c.st.Table, c.wantTable = nil, nil
	table, _, on, err := c.h.readTable()
	if err != nil || !on {
		return err
	}
	c.st.Table = &table
	c.wantTable = hostfirewall.ContainerTableContent(hostfirewall.FirewalldOpenPorts(running, nil))
	return nil
}

// restoreTable are the steps that put the recorded file of the table back and load it.
func (h FirewallHost) restoreTable(st *fileState) ([]Command, error) {
	if st == nil {
		return nil, nil
	}
	in, err := restoreCommand(*st)
	if err != nil {
		return nil, err
	}
	return []Command{in, h.tableLoad()}, nil
}
