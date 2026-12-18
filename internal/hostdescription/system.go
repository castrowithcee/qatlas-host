package hostdescription

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-host/internal/displayname"
	"github.com/castrowithcee/qatlas-host/internal/host/usage"
	"github.com/castrowithcee/qatlas-host/internal/selinux"
)

var errForm = errors.New("the value does not have the expected form")

// word is one name or version as the system prints it, without a space.
var word = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+/:~-]{0,127}$`)

// plain returns s when it is a short line of printable text.
func plain(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 200 || strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return "", errForm
	}
	return s, nil
}

// OriginID is the mark of the host with that machine ID. systemd asks to keep the machine ID itself on the host, so
// only a hash for this purpose is written.
func OriginID(machineID string) string {
	sum := sha256.Sum256([]byte("qhost host description\x00" + strings.TrimSpace(machineID)))
	return hex.EncodeToString(sum[:16])
}

func (h Host) system(c *collector, s *System) {
	s.Architecture = architecture
	s.Hostname, _ = value(c, "system.hostname", h.word("/proc/sys/kernel/hostname"))
	s.Kernel, _ = value(c, "system.kernel", h.word("/proc/sys/kernel/osrelease"))
	s.DisplayName, _ = value(c, "system.display_name", func(context.Context) (string, error) {
		return displayname.Read(h.path(displayname.FilePath))
	})
	s.OriginID, _ = value(c, "system.origin_id", func(ctx context.Context) (string, error) {
		id, err := h.word("/etc/machine-id")(ctx)
		if err != nil {
			return "", err
		}
		return OriginID(id), nil
	})
	s.Distribution, _ = value(c, "system.distribution", h.distribution)
	s.Virtualization, _ = value(c, "system.virtualization", func(ctx context.Context) (string, error) {
		// It ends with an error on a machine that is not virtual and prints none.
		out, err := h.Run(ctx, "systemd-detect-virt")
		if len(out) == 0 && err != nil {
			return "", err
		}
		return matched(word, string(out))
	})
	s.SELinux, _ = value(c, "system.selinux", func(context.Context) (string, error) {
		mode, err := selinux.Host{Root: h.Root}.Mode()
		return string(mode), err
	})
	s.Timezone, _ = value(c, "system.timezone", h.timezone)
}

func matched(form *regexp.Regexp, s string) (string, error) {
	if s = strings.TrimSpace(s); !form.MatchString(s) {
		return "", errForm
	}
	return s, nil
}

// word reads a file that holds one word.
func (h Host) word(p string) func(context.Context) (string, error) {
	return func(context.Context) (string, error) {
		data, err := os.ReadFile(h.path(p))
		if err != nil {
			return "", err
		}
		return matched(word, string(data))
	}
}

func (h Host) distribution(context.Context) (*Distribution, error) {
	data, err := os.ReadFile(h.path("/etc/os-release"))
	if err != nil {
		return nil, err
	}
	get := func(key string) string {
		for _, l := range strings.Split(string(data), "\n") {
			if v, ok := strings.CutPrefix(l, key+"="); ok {
				v, _ = plain(strings.Trim(strings.TrimSpace(v), `"'`))
				return v
			}
		}
		return ""
	}
	d := &Distribution{ID: get("ID"), Like: get("ID_LIKE"), Name: get("NAME"), Version: get("VERSION_ID"), Codename: get("VERSION_CODENAME")}
	if d.ID == "" {
		return nil, errForm
	}
	return d, nil
}

// timezone reads the link /etc/localtime, as systemd does, and the file Debian keeps beside it.
func (h Host) timezone(ctx context.Context) (string, error) {
	if to, err := os.Readlink(h.path("/etc/localtime")); err == nil {
		if _, zone, ok := strings.Cut(to, "zoneinfo/"); ok {
			return matched(word, zone)
		}
	}
	return h.word("/etc/timezone")(ctx)
}

func (h Host) hardware(c *collector, hw *Hardware) {
	u, ok := value(c, "hardware", h.Usage.Read)
	if ok {
		if u.Memory != nil {
			hw.MemoryBytes, hw.SwapBytes = &u.Memory.TotalBytes, new(uint64)
			if u.Swap != nil {
				hw.SwapBytes = &u.Swap.TotalBytes
			}
		} else {
			c.lost("hardware.memory_bytes", ReasonFailed)
			c.lost("hardware.swap_bytes", ReasonFailed)
		}
		if hw.Filesystems = filesystemsOf(u.Filesystems); hw.Filesystems == nil {
			c.lost("hardware.filesystems", ReasonFailed)
		}
	}
	hw.CPU, _ = value(c, "hardware.cpu", func(context.Context) (*CPU, error) { return h.cpu(u.Cores) })
	gpus, ok := value(c, "hardware.gpus", h.GPUs)
	if ok {
		hw.GPUs = []GPU{}
	}
	for _, g := range gpus {
		name, err := plain(g.Name)
		if err != nil {
			name = "unknown"
		}
		out := GPU{Name: name}
		if g.Memory != nil {
			out.MemoryBytes = &g.Memory.TotalBytes
		}
		hw.GPUs = append(hw.GPUs, out)
	}
}

// filesystemsOf leaves out the device, which for a network mount names its server and can name its user.
func filesystemsOf(list []usage.Filesystem) []Filesystem {
	var out []Filesystem
	for _, f := range list {
		out = append(out, Filesystem{Mount: f.Mount, Type: f.Type, TotalBytes: f.TotalBytes, UsedBytes: f.UsedBytes,
			FreeBytes: f.FreeBytes, InodesTotal: f.InodesTotal, InodesUsed: f.InodesUsed})
	}
	return out
}

// cpu reads the model and the flags of the first core; ARM names no model and calls the flags Features.
func (h Host) cpu(cores int) (*CPU, error) {
	data, err := os.ReadFile(filepath.Join(h.Usage.ProcRoot, "cpuinfo"))
	if err != nil {
		return nil, err
	}
	if cores == 0 {
		return nil, errForm
	}
	cpu := &CPU{Cores: cores, Features: []string{}}
	for _, l := range strings.Split(string(data), "\n") {
		key, v, _ := strings.Cut(l, ":")
		switch strings.TrimSpace(key) {
		case "model name":
			if cpu.Model == "" {
				cpu.Model, _ = plain(v)
			}
		case "flags", "Features":
			if len(cpu.Features) == 0 {
				cpu.Features = slices.DeleteFunc(strings.Fields(v), func(f string) bool { return !word.MatchString(f) })
			}
		}
	}
	return cpu, nil
}
