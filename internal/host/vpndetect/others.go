package vpndetect

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// Other is a VPN of another kind than WireGuard of its own: NetBird, Tailscale or Headscale. qhost only shows it.
type Other struct {
	Kind      string
	State     string
	Addresses []netip.Addr
	// Detail says who leads it, its name and network, or where it runs.
	Detail string
}

// Report is everything this package finds.
type Report struct {
	Root      bool
	WireGuard []WireGuard
	Others    []Other
}

// Detect reads the host.
func Detect(ctx context.Context, src Source) Report {
	return Report{Root: src.Root, WireGuard: WireGuards(ctx, src), Others: Others(ctx, src)}
}

// headscaleUnit is the unit of the Headscale package.
const headscaleUnit = "headscale.service"

// Others reads NetBird and Tailscale as the network area does, and Headscale at its unit, its process and its
// configuration. A client that is not there is left out.
func Others(ctx context.Context, src Source) []Other {
	var out []Other
	if st, err := src.Netbird(); err != nil || st.State != recipe.NetbirdAbsent {
		detail := "set up without qhost; qhost only shows it"
		if st.Led {
			detail = "led by qhost as the recipe netbird, server " + st.Server
		}
		out = append(out, other("netbird", string(st.State), st.Addresses, detail, err))
	}
	if st, err := src.Tailscale(ctx); err != nil || st.State != recipe.TailscaleNotInstalled {
		var detail []string
		if st.Name != "" {
			detail = append(detail, "name "+st.Name)
		}
		if st.Network != "" {
			detail = append(detail, "network "+st.Network)
		}
		out = append(out, other("tailscale", string(st.State), st.Addresses, strings.Join(detail, ", "), err))
	}
	if h, ok := headscale(ctx, src); ok {
		out = append(out, h)
	}
	return out
}

func other(kind, state string, addrs []netip.Addr, detail string, err error) Other {
	if err != nil {
		return Other{Kind: kind, State: "unknown", Detail: "cannot be read: " + err.Error()}
	}
	return Other{Kind: kind, State: state, Addresses: addrs, Detail: detail}
}

func headscale(ctx context.Context, src Source) (Other, bool) {
	unit, _ := src.Unit(ctx, headscaleUnit)
	running, container := headscaleProcess(src.FS)
	if unit == "" && !running {
		return Other{}, false
	}
	h := Other{Kind: "headscale", State: "not-running"}
	if running {
		h.State = "running"
	}
	var where []string
	if unit != "" {
		where = append(where, "the unit "+headscaleUnit+" is "+unit)
	}
	if container {
		where = append(where, "it runs in a container")
	}
	if addr := headscaleListen(src.FS); addr != "" {
		where = append(where, "its configuration listens on "+addr)
	}
	h.Detail = strings.Join(where, "; ")
	return h, true
}

// headscaleProcess finds a process named headscale; every user may read the names of the processes, also of those in
// a container.
func headscaleProcess(fsys fs.FS) (running, container bool) {
	entries, _ := fs.ReadDir(fsys, "proc")
	for _, e := range entries {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		comm, err := fs.ReadFile(fsys, "proc/"+e.Name()+"/comm")
		if err != nil || strings.TrimSpace(string(comm)) != "headscale" {
			continue
		}
		cg, _ := fs.ReadFile(fsys, "proc/"+e.Name()+"/cgroup")
		for _, engine := range []string{"docker", "libpod", "containerd"} {
			container = container || strings.Contains(string(cg), engine)
		}
		return true, container
	}
	return false, false
}

// headscaleListen is listen_addr of the configuration of the package, when it can be read and is an address with a port.
func headscaleListen(fsys fs.FS) string {
	data, err := readLimited(fsys, "etc/headscale/config.yaml")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok && k == "listen_addr" {
			if ap, err := netip.ParseAddrPort(strings.Trim(strings.TrimSpace(v), `"'`)); err == nil {
				return ap.String()
			}
		}
	}
	return ""
}

// tailscaleTimeout bounds one read of the client of Tailscale, so a client that hangs never holds the command.
const tailscaleTimeout = 10 * time.Second

// System reads the real host; root says whether the process runs as root.
func System(root bool) Source {
	return Source{
		FS: os.DirFS("/"), Root: root, Addresses: interfaceAddresses,
		WGDump: func(ctx context.Context) ([]byte, error) {
			return exec.CommandContext(ctx, "wg", "show", "all", "dump").Output()
		},
		Netbird: func() (recipe.NetbirdStatus, error) { return recipe.ReadNetbird(recipe.SystemNetbird()) },
		Tailscale: func(ctx context.Context) (recipe.TailscaleStatus, error) {
			ctx, cancel := context.WithTimeout(ctx, tailscaleTimeout)
			defer cancel()
			return recipe.ReadTailscale(ctx, pkgmgr.SystemEnv().Run)
		},
		Unit: func(ctx context.Context, unit string) (string, error) {
			s, err := hostservices.Reader{}.Show(ctx, unit)
			if errors.Is(err, hostservices.ErrNotFound) {
				return "", nil
			}
			return s.Active, err
		},
	}
}

func interfaceAddresses(name string) ([]netip.Prefix, error) {
	ifc, err := net.InterfaceByName(name)
	if err != nil {
		return nil, nil // an interface that went away has no addresses
	}
	addrs, err := ifc.Addrs()
	if err != nil {
		return nil, err
	}
	var out []netip.Prefix
	for _, a := range addrs {
		if p, err := netip.ParsePrefix(a.String()); err == nil && !p.Addr().IsLinkLocalUnicast() {
			out = append(out, p)
		}
	}
	return out, nil
}
