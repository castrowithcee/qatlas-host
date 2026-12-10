package hostfirewall

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

func TestContainerTableReadsBackTheReleasedPorts(t *testing.T) {
	ports := []OpenPort{{Port: 9443, Protocol: "tcp", Reason: "demo"}, {Port: 80, Protocol: "tcp"}, {Port: 80, Protocol: "tcp"}, {Port: 51820, Protocol: "udp"}}
	content := ContainerTableContent(ports)
	for _, want := range []string{"# qhost firewall for containers, format 1\n", "elements = { 80, 9443 }", "elements = { 51820 }",
		"table inet qhost\ndelete table inet qhost\n", `oifname "br-*" goto container_dnat`} {
		if !strings.Contains(string(content), want) {
			t.Errorf("content lacks %q:\n%s", want, content)
		}
	}
	got, err := ParseContainerTable(content)
	want := []OpenPort{{Port: 80, Protocol: "tcp"}, {Port: 9443, Protocol: "tcp"}, {Port: 51820, Protocol: "udp"}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %+v, %v", got, err)
	}
	// An empty set has no elements line, which nft would refuse.
	empty := ContainerTableContent(nil)
	if strings.Contains(string(empty), "elements") {
		t.Errorf("empty sets: %s", empty)
	}
	if got, err := ParseContainerTable(empty); err != nil || len(got) != 0 {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestContainerTableRefusesAForeignNewerOrDamagedFile(t *testing.T) {
	if _, err := ParseContainerTable([]byte("table inet qhost {}\n")); !errors.Is(err, ErrForeignTable) {
		t.Errorf("foreign: %v", err)
	}
	for _, head := range []string{"# qhost firewall for containers, format 2\n", "# qhost firewall for containers, format \n"} {
		if _, err := ParseContainerTable([]byte(head)); !formatnum.Is(err) {
			t.Errorf("%q: %v", head, err)
		}
	}
	damaged := strings.Replace(string(ContainerTableContent([]OpenPort{{Port: 80, Protocol: "tcp"}})), "{ 80 }", "{ http }", 1)
	if _, err := ParseContainerTable([]byte(damaged)); err == nil || formatnum.Is(err) {
		t.Errorf("damaged: %v", err)
	}
}

func TestContainerTableLoadedReadsTheListOfTables(t *testing.T) {
	if !ContainerTableLoaded("table inet firewalld\ntable inet qhost\n") || ContainerTableLoaded("table inet firewalld\ntable ip qhost\n") {
		t.Error("only the table inet qhost counts")
	}
}
