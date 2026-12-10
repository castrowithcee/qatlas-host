package hostfirewall

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

// Under firewalld the firewall for containers is the nftables table inet qhost of its own. firewalld accepts every
// connection that Docker redirects to a published port before its zones apply, and a reload of firewalld empties the
// chain DOCKER-USER, so the table filters those connections itself, in a forward chain just before the one of
// firewalld: a new connection that Docker redirected to one of its bridges passes only when its original port is
// released, that is a port the default zone of firewalld lists; everything else, such as answers and what the
// containers send out, is left to firewalld and Docker. A reload or restart of firewalld does not touch the table.
// The unit ContainerUnit loads it from ContainerTableFile at every start, after firewalld and before Docker.
const (
	// ContainerTableName is the table as nft names it.
	ContainerTableName = "inet qhost"
	// ContainerTableFile holds the table as nft -f loads it, with the released ports. It belongs to root and the
	// group qhost, mode 0640, like the other files of /etc/qhost, so the host service and the admins can read it.
	ContainerTableFile = "/etc/qhost/firewall-containers.nft"
	// ContainerTableFormat is the format number in the first line of the file.
	ContainerTableFormat = 1
	// ContainerUnit loads the table; it is no service of qhost, the system runs it.
	ContainerUnit     = "qhost-firewall-containers.service"
	ContainerUnitPath = "/etc/systemd/system/" + ContainerUnit
	// Nft is the program the unit runs.
	Nft = "/usr/sbin/nft"
)

const containerTableHead = "# qhost firewall for containers, format "

// ContainerUnitContent is the unit as qhost writes it.
const ContainerUnitContent = "# Written by qhost for the firewall for containers; qhost removes it when that is turned off.\n" +
	"[Unit]\n" +
	"Description=qhost firewall for containers (nftables table " + ContainerTableName + ")\n" +
	"After=firewalld.service\n" +
	"Before=docker.service\n" +
	"\n" +
	"[Service]\n" +
	"Type=oneshot\n" +
	"RemainAfterExit=yes\n" +
	"ExecStart=" + Nft + " -f " + ContainerTableFile + "\n" +
	"\n" +
	"[Install]\n" +
	"WantedBy=multi-user.target\n"

// ContainerTableContent is the file of the table that releases the single ports of ports. The empty table before
// the delete lets nft -f replace the table in one transaction, whether it is loaded or not.
func ContainerTableContent(ports []OpenPort) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "%s%d\n", containerTableHead, ContainerTableFormat)
	b.WriteString("# Written by qhost from the ports of the default zone of firewalld and written again after every change of a port; do not edit.\n" +
		"table inet qhost\ndelete table inet qhost\ntable inet qhost {\n")
	for _, proto := range []string{"tcp", "udp"} {
		var nums []int
		for _, p := range ports {
			if p.Protocol == proto {
				nums = append(nums, p.Port)
			}
		}
		slices.Sort(nums)
		fmt.Fprintf(&b, "\tset released_%s {\n\t\ttype inet_service\n", proto)
		if nums = slices.Compact(nums); len(nums) > 0 {
			elems := make([]string, len(nums))
			for i, n := range nums {
				elems[i] = strconv.Itoa(n)
			}
			fmt.Fprintf(&b, "\t\telements = { %s }\n", strings.Join(elems, ", "))
		}
		b.WriteString("\t}\n")
	}
	b.WriteString("\tchain forward {\n" +
		"\t\ttype filter hook forward priority filter - 10; policy accept;\n" +
		"\t\tct state new ct status dnat oifname \"docker0\" goto container_dnat\n" +
		"\t\tct state new ct status dnat oifname \"br-*\" goto container_dnat\n" +
		"\t}\n" +
		"\tchain container_dnat {\n" +
		"\t\tmeta l4proto tcp ct original proto-dst @released_tcp accept\n" +
		"\t\tmeta l4proto udp ct original proto-dst @released_udp accept\n" +
		"\t\tdrop\n" +
		"\t}\n}\n")
	return []byte(b.String())
}

// ErrForeignTable marks a file of the table that qhost did not write.
var ErrForeignTable = errors.New(ContainerTableFile + " was not written by qhost")

// ParseContainerTable reads the released ports from a file that ContainerTableContent made, sorted by protocol and
// port, without reasons. A format number this version does not read is an error that matches formatnum.ErrFormat.
func ParseContainerTable(content []byte) ([]OpenPort, error) {
	head, rest, _ := strings.Cut(string(content), "\n")
	num, ok := strings.CutPrefix(head, containerTableHead)
	if !ok {
		return nil, ErrForeignTable
	}
	n, err := strconv.Atoi(num)
	if err != nil {
		n = 0
	}
	if err := formatnum.Check(ContainerTableFile, "format", n, ContainerTableFormat); err != nil {
		return nil, err
	}
	damaged := fmt.Errorf("%s is damaged: a set of released ports cannot be read", ContainerTableFile)
	var out []OpenPort
	set := ""
	for _, l := range strings.Split(rest, "\n") {
		l = strings.TrimSpace(l)
		if name, ok := strings.CutPrefix(l, "set released_"); ok {
			set = strings.TrimSuffix(name, " {")
			continue
		}
		list, ok := strings.CutPrefix(l, "elements = { ")
		if !ok {
			continue
		}
		list, ok = strings.CutSuffix(list, " }")
		if !ok || (set != "tcp" && set != "udp") {
			return nil, damaged
		}
		for _, e := range strings.Split(list, ", ") {
			p, err := strconv.Atoi(e)
			if err != nil || p < 1 || p > 65535 {
				return nil, damaged
			}
			out = append(out, OpenPort{Port: p, Protocol: set})
		}
	}
	return out, nil
}

// ContainerTableLoaded reads the output of 'nft list tables' and reports whether it names the table.
func ContainerTableLoaded(out string) bool {
	return slices.Contains(strings.Split(strings.ReplaceAll(out, "\r", ""), "\n"), "table "+ContainerTableName)
}
