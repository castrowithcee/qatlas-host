package hostdescription

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/cgroup"
	"github.com/castrowithcee/qatlas-host/internal/containermetrics"
	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
	"github.com/castrowithcee/qatlas-host/internal/host/usage"
	"github.com/castrowithcee/qatlas-host/internal/host/usagehistory"
	"github.com/castrowithcee/qatlas-host/internal/runtimedb"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

var now = time.Date(2030, 1, 31, 12, 0, 0, 0, time.UTC)

// fixture is an invented host below a temporary folder. Every secret it holds comes from secret, so a test can look for
// all of them in the description.
type fixture struct {
	t       *testing.T
	root    string
	out     map[string]string
	secrets []string
	host    Host
}

// assign returns a setting with the name that holds a new secret.
func (f *fixture) assign(name string) string { return name + "=" + f.secret() }

// secret makes a value that no place of the description may show.
func (f *fixture) secret() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	s := "hidden" + hex.EncodeToString(b)
	f.secrets = append(f.secrets, s)
	return s
}

func (f *fixture) write(p, content string) {
	f.t.Helper()
	full := filepath.Join(f.root, p)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

// run answers a program from out by its command line; another one is not on the host and prints a secret.
func (f *fixture) run(_ context.Context, name string, args ...string) ([]byte, error) {
	line := strings.Join(append([]string{name}, args...), " ")
	if out, ok := f.out[line]; ok {
		return []byte(out), nil
	}
	if name == "dpkg-query" {
		return nil, errors.New("dpkg-query: no packages found matching " + args[len(args)-1])
	}
	return nil, errors.New(line + ": " + f.secrets[0])
}

const noSecretUnit = "demo-backup.service"

// newFixture is a host with that os-release and the sources every distribution shares.
func newFixture(t *testing.T, osRelease string) *fixture {
	t.Helper()
	f := &fixture{t: t, root: t.TempDir(), out: map[string]string{}}
	staging, scratch := t.TempDir(), t.TempDir()
	// A read that ran out of time goes on in its goroutine; it must end before the temporary folders are removed.
	t.Cleanup(func() { testwait.Until(t, 30*time.Second, "the reads left behind", func() bool { return !readsRun() }) })
	first := f.secret()
	f.write("etc/os-release", osRelease)
	f.write("etc/machine-id", f.machineID()+"\n")
	f.write("proc/sys/kernel/hostname", "demo-host\n")
	f.write("proc/sys/kernel/osrelease", "6.1.0-13-demo\n")
	f.write("proc/stat", "cpu 1 1 1 1\ncpu0 1 1 1 1\ncpu1 1 1 1 1\n")
	f.write("proc/meminfo", "MemTotal: 2048 kB\nMemAvailable: 1024 kB\nSwapTotal: 512 kB\nSwapFree: 512 kB\n")
	f.write("proc/cpuinfo", "processor : 0\nmodel name : Demo CPU 3000\nflags : fpu aes avx2\nprocessor : 1\nmodel name : Demo CPU 3000\nflags : fpu aes avx2\n")
	f.write("proc/self/mounts", "//"+f.secret()+"@files.example.org/share /mnt/share cifs rw 0 0\n/dev/sda1 / ext4 rw 0 0\n")
	// 0016 is port 22, listening for everybody as user 0.
	f.write("proc/net/tcp", "sl local rem st tx tr retr uid timeout inode\n0: 00000000:0016 00000000:0000 0A 0:0 0:0 0 0 0 11 1\n")
	if err := os.Symlink("/usr/share/zoneinfo/Europe/Berlin", filepath.Join(f.root, "etc/localtime")); err != nil {
		t.Fatal(err)
	}
	home := "/home/alice"
	f.write("etc/passwd", "root:"+f.secret()+":0:0:root:/root:/bin/bash\nalice:x:1000:1000:"+f.secret()+":"+filepath.Join(f.root, home)+":/bin/bash\n")
	f.write("etc/shadow", "root:"+f.secret()+":1::::::\n")
	f.write("etc/group", "root:x:0:\nsudo:"+f.secret()+":27:alice\nalice:x:1000:\n")
	f.write(home+"/.ssh/authorized_keys", "ssh-ed25519 "+f.secret()+" "+f.secret()+"\n")
	f.write(home+"/.config/systemd/user/docker.service", "[Service]\n")
	f.write(home+"/.config/docker/daemon.json", `{"data-root":"/data/docker","proxies":{"http-proxy":"http://u:`+f.secret()+`@proxy"}}`)
	f.write("etc/docker/daemon.json", `{"proxies":{"http-proxy":"http://u:`+f.secret()+`@proxy"}}`)
	f.write("srv/qhost/stacks/shop/.env", f.assign("PASSWORD")+"\n")
	f.write("srv/qhost/stacks/shop/secrets.env", f.assign("TOKEN")+"\n")
	f.write("var/lib/docker/volumes/shop_db/_data/table", "0123456789")
	f.write("var/lib/docker/volumes/metadata.db", "01234")
	f.write("etc/systemd/system/"+noSecretUnit, "[Service]\nEnvironment="+f.assign("TOKEN")+"\n")
	f.write("etc/systemd/system/demo-backup.timer", "[Timer]\nOnCalendar=daily\n")
	f.write("etc/systemd/system/qhost-backup.service", "[Service]\n")
	f.write("etc/cron.d/demo", "* * * * * root curl -H "+f.secret()+"\n")
	f.write("var/spool/cron/crontabs/alice", "* * * * * echo "+f.secret()+"\n")
	f.write("etc/qhost/recipes.json", `{"format":1,"recipes":{"restic":{"origin":"installed","settings":{"key":"`+f.secret()+`"}}}}`)
	f.write("var/lib/qhost-control/.ssh/authorized_keys", `restrict,command="/usr/local/bin/qhost control serve station-1" ssh-ed25519 `+
		"AAAAC3NzaC1"+f.secret()+" "+f.secret()+"\n")
	f.write("var/lib/qhost/control-pairings.json", `{"schema":4,"pairings":[{"address":"other.example.org","port":22,"host_key_type":"ssh-ed25519",
		"host_key_fingerprint":"`+f.secret()+`","id":"`+f.secret()+`","role":"read","paired_at":"2030-01-01T00:00:00Z","key_fingerprint":"`+f.secret()+`"},
		{"relay":{"service":"ssh","person":"`+f.secret()+`","machine":"tower"},"host_key_type":"ssh-ed25519",
		"host_key_fingerprint":"`+f.secret()+`","id":"`+f.secret()+`","role":"read","paired_at":"2030-01-01T00:00:00Z","key_fingerprint":"`+f.secret()+`"}]}`)
	f.programs()
	f.history(filepath.Join(staging, "metrics.db"))
	f.stackHistory(filepath.Join(staging, "runtime", "qhost-deploy.db"))
	f.host = f.source(staging, scratch)
	if f.secrets[0] != first {
		t.Fatal("the first secret is what a failing program prints")
	}
	return f
}

// readsRun reports whether a goroutine that value started still runs.
func readsRun() bool {
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			return bytes.Contains(buf[:n], []byte("hostdescription.value["))
		}
		buf = make([]byte, 2*len(buf))
	}
}

// programs are the answers of the programs every distribution has.
func (f *fixture) programs() {
	for k, v := range map[string]string{
		"systemd-detect-virt": "kvm\n", "sshd -T": "port 22\nport 2222\nhostkey /etc/ssh/" + f.secret() + "\n",
		"docker --host unix:///run/docker.sock info --format {{.ServerVersion}}\n{{.Driver}}\n{{.DockerRootDir}}": "27.5.1\noverlay2\n/var/lib/docker\n",
		"systemctl list-unit-files --plain --no-legend --no-pager":                                                noSecretUnit + " static -\ndemo-backup.timer enabled enabled\nssh.service enabled enabled\n",
		"systemctl list-units --all --plain --no-legend --no-pager": noSecretUnit + " loaded inactive dead " + f.secret() + "\n" +
			"demo-backup.timer loaded active waiting " + f.secret() + "\n",
	} {
		f.out[k] = v
	}
}

func (f *fixture) source(staging, scratch string) Host {
	s := backuprun.NewSettings()
	s.Exclude = []string{"/srv/scratch"}
	return Host{Root: f.root, Version: "1.2.3", DeployPresent: func() bool { return true }, Settings: s,
		Metrics: filepath.Join(staging, "metrics.db"), Runtime: filepath.Join(staging, "runtime"), Scratch: scratch,
		Run: f.run, Usage: usage.Source{ProcRoot: filepath.Join(f.root, "proc"), Statfs: func(string) (usage.FSStat, error) {
			return usage.FSStat{BlockSize: 1, Blocks: 100, Free: 40, Available: 30}, nil
		}},
		GPUs: func(context.Context) ([]usage.GPU, error) {
			return []usage.GPU{{Name: "Demo GPU", Memory: &usage.Memory{TotalBytes: 7}}}, nil
		},
		Interfaces: func() ([]netshow.Interface, error) {
			return []netshow.Interface{{Name: "lo", Loopback: true, Addrs: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/8")}},
				{Name: "eth0", Addrs: []netip.Prefix{netip.MustParsePrefix("192.0.2.10/24")}}}, nil
		},
		KeyOwner: uint32(os.Getuid()), Limits: DefaultLimits, Now: func() time.Time { return now }}
}

// machineID is made at run time like a secret: the description may hold its mark only.
func (f *fixture) machineID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	id := hex.EncodeToString(b)
	f.secrets = append(f.secrets, id)
	return id
}

// history holds two hours of the host with 50 and 100 percent of its two cores.
func (f *fixture) history(p string) {
	f.t.Helper()
	st, err := usagehistory.Open(p, usagehistory.DefaultConfig())
	if err != nil {
		f.t.Fatal(err)
	}
	var batch []usagehistory.Measurement
	for i, percent := range []float64{50, 100, 0} {
		m := usagehistory.Measurement{Time: now.Add(time.Duration(i-2) * time.Hour)}
		m.CPUPercent, m.Memory = &percent, &usage.Memory{TotalBytes: 2000, UsedBytes: uint64(percent) * 10}
		batch = append(batch, m)
	}
	if err := errors.Join(st.Write(context.Background(), batch), st.Close()); err != nil {
		f.t.Fatal(err)
	}
}

// stackHistory holds two containers of the stack shop that use 100 bytes each at the same time.
func (f *fixture) stackHistory(p string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	rt, err := runtimedb.Open(p)
	if err != nil {
		f.t.Fatal(err)
	}
	var samples []containermetrics.Sample
	for _, name := range []string{"web", "db"} {
		samples = append(samples, containermetrics.Sample{Stack: "shop", Container: name, Service: name, ID: name + "-1", Stats: cgroup.Stats{MemoryNoCache: 100}})
	}
	_, err = containermetrics.New(rt).Write(context.Background(), now.Add(-time.Hour), samples)
	if err := errors.Join(err, rt.Close()); err != nil {
		f.t.Fatal(err)
	}
}

const (
	debian = "ID=debian\nNAME=\"Debian GNU/Linux\"\nVERSION_ID=\"12\"\nVERSION_CODENAME=bookworm\n"
	ubuntu = "ID=ubuntu\nID_LIKE=debian\nNAME=Ubuntu\nVERSION_ID=\"24.04\"\nVERSION_CODENAME=noble\n"
	rocky  = "ID=rocky\nID_LIKE=\"rhel centos fedora\"\nNAME=\"Rocky Linux\"\nVERSION_ID=\"9.6\"\n"
)

// aptHost is a host of the Debian family with ufw.
func aptHost(t *testing.T, osRelease string) *fixture {
	f := newFixture(t, osRelease)
	f.write("etc/apt/sources.list", "deb http://deb.debian.org/debian bookworm main\ndeb [arch=amd64 signed-by=/etc/apt/keyrings/demo.gpg] https://u:"+
		f.secret()+"@apt.example.org/"+f.secret()+"/debian bookworm main\n")
	f.write("etc/apt/sources.list.d/demo.sources", "Types: deb\nURIs: https://packages.example.net/"+f.secret()+f.assign("?token")+"\n https://mirror.example.net/x\nSuites: stable\n\n"+
		"Enabled: no\nURIs: https://off.example.net/\n")
	f.write("etc/apt/sources.list.d/ubuntu.sources", "URIs: http://archive.ubuntu.com/ubuntu\n")
	f.write("etc/apt/auth.conf", "machine apt.example.org password "+f.secret()+"\n")
	f.write("etc/ufw/ufw.conf", "ENABLED=yes\n")
	f.out["systemctl is-active ufw"] = "active\n"
	f.out["apt-mark showmanual"] = "vim\ncurl:amd64\nWARNING not a package\n"
	f.out["dpkg-query -W -f=${Status}\t${Version} -- restic"] = "install ok installed\t0.16.4-2"
	f.out["ufw status verbose"] = "Status: active\nDefault: deny (incoming), allow (outgoing), deny (routed)\n\nTo                         Action      From\n--                         ------      ----\n" +
		"22/tcp                     ALLOW IN    Anywhere                   # " + f.secret() + "\n6000:6010/udp              ALLOW IN    192.0.2.0/24\n"
	return f
}

// dnfHost is a host of the RHEL family with firewalld.
func dnfHost(t *testing.T) *fixture {
	f := newFixture(t, rocky)
	f.write("sys/fs/selinux/enforce", "1")
	f.write("etc/yum.repos.d/rocky.repo", "[baseos]\nmirrorlist=https://mirrors.rockylinux.org/x\nenabled=1\n")
	f.write("etc/yum.repos.d/demo.repo", "[demo]\nname="+f.secret()+"\nbaseurl=https://u:"+f.secret()+"@rpm.example.org/"+f.secret()+"\npassword="+f.secret()+"\n"+
		"[demo-off]\nbaseurl=https://off.example.org/\nenabled=0\n")
	f.out["systemctl is-active firewalld"] = "active\n"
	f.out[`dnf --cacheonly -q repoquery --userinstalled --queryformat %{name}\n`] = "vim-enhanced\n\ncurl\n"
	f.out[`rpm -qa --queryformat %{NAME} %|EPOCH?{%{EPOCH}:}|%{VERSION}-%{RELEASE}\n`] = "restic 0.16.4-1.el9\n"
	f.out["firewall-cmd --get-default-zone"] = "public\n"
	f.out["firewall-cmd --zone=public --list-all"] = "public (active)\n  target: default\n  services: ssh\n  ports: 8443/tcp\n  rich rules: \n\trule family=\"ipv4\" source address=\"192.0.2.7\" port port=\"9100\" protocol=\"tcp\" log prefix=\"" +
		f.secret() + "\" accept\n"
	f.out["firewall-cmd --info-service=ssh"] = "ssh\n  ports: 22/tcp\n"
	f.out["firewall-cmd --zone=public --list-ports"] = "8443/tcp\n"
	return f
}
