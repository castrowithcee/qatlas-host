package hostchange

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// stepContainerBlock writes (blockWrite) or removes (blockRemove) the block of the firewall for containers in the
// file of ufw Argv[2], one of hostfirewall.AfterRules. The block is built from the rules of ufw as they are when the
// step runs, so that it follows a port that an earlier command of the same plan opened or closed. Everything outside
// the block stays as it is, and the file is written in place.
const (
	stepContainerBlock = "ufw-container-block"
	blockWrite         = "write"
	blockRemove        = "remove"
)

// dockerUserChain is the chain the block fills; ufw does not reset it on a reload, so turning the block off empties it.
const dockerUserChain = "DOCKER-USER"

func runContainerBlockStep(c Command, ops fileOps) error {
	if len(c.Argv) != 3 || (c.Argv[1] != blockWrite && c.Argv[1] != blockRemove) {
		return fmt.Errorf("built-in step %s has the wrong arguments", stepContainerBlock)
	}
	path := c.Argv[2]
	root, ok := afterRulesRoot(path)
	if !ok || checkCleanPath(path) != nil {
		return fmt.Errorf("%s is not a file of ufw that holds the block of qhost", path)
	}
	st, err := captureFile(path)
	if err != nil {
		return err
	}
	if !st.Existed {
		return fmt.Errorf("%s does not exist", path)
	}
	block := ""
	if c.Argv[1] == blockWrite {
		rules, err := hostfirewall.ReadUFWRules(os.DirFS(root))
		if err != nil {
			return err
		}
		block = hostfirewall.ContainerBlock(rules)
	}
	content, err := hostfirewall.SetContainerBlock(st.Content, block)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if bytes.Equal(content, st.Content) {
		return nil
	}
	return writeFile(path, content, ops)
}

// afterRulesRoot returns the root that path is a file of the block below; tests put the host below a folder.
func afterRulesRoot(path string) (string, bool) {
	for _, f := range hostfirewall.AfterRules {
		if root, ok := strings.CutSuffix(path, f); ok {
			if root == "" {
				root = "/"
			}
			return root, true
		}
	}
	return "", false
}

func (h FirewallHost) afterRules() []string {
	out := make([]string, len(hostfirewall.AfterRules))
	for i, p := range hostfirewall.AfterRules {
		out[i] = h.Root + p
	}
	return out
}

// blockCommands write or remove the block in both files and reload ufw, which loads the rules of the files.
func (h FirewallHost) blockCommands(mode string) []Command {
	var cmds []Command
	for _, p := range h.afterRules() {
		cmds = append(cmds, Command{Argv: []string{stepContainerBlock, mode, p}, Builtin: true})
	}
	return append(cmds, Command{Argv: []string{"ufw", "reload"}})
}

// readBlockFiles reads both files of the block and reports whether the firewall for containers is on. A missing file
// counts as one without block; a damaged block is refused, since qhost cannot tell what to write.
func (h FirewallHost) readBlockFiles() ([]fileState, bool, error) {
	var files []fileState
	on := false
	for _, p := range h.afterRules() {
		st, err := captureFile(p)
		if err != nil {
			return nil, false, err
		}
		if _, err := hostfirewall.SetContainerBlock(st.Content, ""); err != nil {
			return nil, false, Refusef("%s: %v; qhost leaves it as it is", p, err)
		}
		on = on || hostfirewall.HasContainerBlock(st.Content)
		files = append(files, st)
	}
	return files, on, nil
}

// blockOn tells a plan, before its capture, whether the firewall for containers is on. It reads through Env like the
// rest of a plan; a file that cannot be read or holds a damaged block counts as off, which the capture refuses later.
func (h FirewallHost) blockOn() bool {
	if h.Env.FS == nil {
		return false
	}
	on := false
	for _, p := range hostfirewall.AfterRules {
		data, err := fs.ReadFile(h.Env.FS, strings.TrimPrefix(p, "/"))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if _, damaged := hostfirewall.SetContainerBlock(data, ""); err != nil || damaged != nil {
			return false
		}
		on = on || hostfirewall.HasContainerBlock(data)
	}
	return on
}

// checkBlockFiles checks that both files hold the block for the rules of ufw as they are now.
func (h FirewallHost) checkBlockFiles() error {
	rules, err := hostfirewall.ReadUFWRules(h.Env.FS)
	if err != nil {
		return err
	}
	block := hostfirewall.ContainerBlock(rules)
	for _, p := range h.afterRules() {
		st, err := captureFile(p)
		if err != nil {
			return err
		}
		if !strings.Contains(string(st.Content), block) {
			return fmt.Errorf("%s does not hold the rules for containers for the ports ufw opens", p)
		}
	}
	return nil
}

// restoreRules are the steps that put the recorded files of the block back and reload ufw.
func restoreRules(files []fileState) ([]Command, error) {
	var cmds []Command
	for _, f := range files {
		in, err := restoreCommand(f)
		if err != nil {
			return nil, err
		}
		cmds = append(cmds, in)
	}
	return append(cmds, Command{Argv: []string{"ufw", "reload"}}), nil
}

func restoreCommand(f fileState) (Command, error) {
	if err := checkFileState(f); err != nil {
		return Command{}, err
	}
	in, err := json.Marshal(f)
	if err != nil {
		return Command{}, err
	}
	return Command{Argv: []string{stepFileRestore, f.Path}, Builtin: true, Secret: in, SecretLabel: previousContentLabel}, nil
}

// checkRecordedRules refuses recorded files of the block that are not the two files of this host.
func (h FirewallHost) checkRecordedRules(files []fileState) error {
	if len(files) == 0 {
		return nil
	}
	want := h.afterRules()
	if len(files) != len(want) {
		return errors.New("the recorded files of the rules for containers are not usable")
	}
	for i, f := range files {
		if f.Path != want[i] || checkFileState(f) != nil {
			return errors.New("the recorded files of the rules for containers are not usable")
		}
	}
	return nil
}

// dockerUser reads the chain DOCKER-USER of one address family; ok is false when it cannot be read, as when the
// family has no such chain.
func (h FirewallHost) dockerUser(ctx context.Context, program string) (hostfirewall.DockerUserChain, bool) {
	out, err := h.Env.Run(ctx, program, "-S", dockerUserChain)
	if err != nil {
		return hostfirewall.DockerUserChain{}, false
	}
	return hostfirewall.ParseDockerUser(string(out)), true
}

// publishedPorts reads the ports Docker sends on to its containers from the output of 'iptables -t nat -S DOCKER',
// without those it publishes on the host itself only. Each port appears once.
func publishedPorts(out string) []hostfirewall.OpenPort {
	var ports []hostfirewall.OpenPort
	for _, line := range strings.Split(out, "\n") {
		if p, ok := publishedPort(strings.Fields(line)); ok && !slices.Contains(ports, p) {
			ports = append(ports, p)
		}
	}
	return ports
}

// publishedPort reads one rule of the chain, such as
//
//	-A DOCKER ! -i docker0 -p tcp -m tcp --dport 8080 -j DNAT --to-destination 172.17.0.2:80
func publishedPort(f []string) (hostfirewall.OpenPort, bool) {
	if len(f) < 2 || f[0] != "-A" || f[1] != "DOCKER" || iptablesOption(f, "-j") != "DNAT" {
		return hostfirewall.OpenPort{}, false
	}
	proto := iptablesOption(f, "-p")
	port, err := strconv.Atoi(iptablesOption(f, "--dport"))
	if (proto != "tcp" && proto != "udp") || err != nil || port < 1 || port > 65535 {
		return hostfirewall.OpenPort{}, false
	}
	if dst, err := netip.ParsePrefix(iptablesOption(f, "-d")); err == nil && dst.Addr().IsLoopback() {
		return hostfirewall.OpenPort{}, false
	}
	return hostfirewall.OpenPort{Port: port, Protocol: proto, Reason: hostfirewall.DockerPortReason}, true
}

// iptablesOption is the value of the option name in the fields of a rule, or "".
func iptablesOption(f []string, name string) string {
	if i := slices.Index(f, name); i >= 0 && i+1 < len(f) {
		return f[i+1]
	}
	return ""
}

// coveredBy reports whether a rule of ufw opens port for everyone.
func coveredBy(rules []hostfirewall.UFWRule, p hostfirewall.OpenPort) bool {
	return slices.ContainsFunc(rules, func(r hostfirewall.UFWRule) bool {
		return r.Everyone && p.Port >= r.Low && p.Port <= r.High && (r.Protocol == "" || r.Protocol == p.Protocol)
	})
}
