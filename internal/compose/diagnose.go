package compose

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// Bounds of what a diagnosis writes to the run log.
const (
	diagnoseTimeout    = 30 * time.Second // the whole diagnosis
	diagnoseCall       = 10 * time.Second // one docker call
	diagnoseContainers = 8
	diagnoseLogLines   = 30
	diagnoseLogBytes   = 8 << 10
	diagnoseHealthLine = 20
	diagnoseHealthByte = 2 << 10
)

// diagnose writes the last log lines of every container that is not ready, and for an unhealthy one the last
// output of its healthcheck. It returns the findings of the containers, see finding. It reads only; every
// failure is a log line.
func (x *Executor) diagnose(ctx context.Context, st stacks.Stack, log Logger) (found engine.Findings) {
	ctx, cancel := context.WithTimeout(ctx, diagnoseTimeout)
	defer cancel()
	all, err := x.Ps(ctx, st, log)
	if err != nil {
		log.Printf("diagnosis: the containers cannot be listed: %v", err)
		return found
	}
	markOneShots(all, x.oneShotsOnce(ctx, st, log))
	bad := notReady(all)
	if len(bad) > diagnoseContainers {
		log.Printf("diagnosis: %d containers are not ready, showing the first %d", len(bad), diagnoseContainers)
		found.More = len(bad) - diagnoseContainers
		bad = bad[:diagnoseContainers]
	}
	for _, c := range bad {
		log.Printf("diagnosis: container %s", c.String())
		if !containerID.MatchString(c.ID) {
			log.Printf("diagnosis: the container has no usable id")
			continue
		}
		lines := x.diagnoseOutput(ctx, log, "log", diagnoseLogLines, diagnoseLogBytes, "logs", "--tail", fmt.Sprint(diagnoseLogLines+1), c.ID)
		if c.Health == "unhealthy" {
			x.diagnoseOutput(ctx, log, "last healthcheck output", diagnoseHealthLine, diagnoseHealthByte,
				"container", "inspect", "--format", "{{json .State.Health.Log}}", c.ID)
		}
		if f, ok := x.finding(ctx, log, c); ok {
			f.Lines = lines
			found.Containers = append(found.Containers, f)
		}
	}
	return found
}

// notReady returns the containers that neither run nor are finished or whose healthcheck is not healthy.
func notReady(cs []Container) []Container {
	var bad []Container
	for _, c := range cs {
		if !c.isReady() {
			bad = append(bad, c)
		}
	}
	return bad
}

// diagnoseOutput runs one docker call and writes the end of what it printed. The healthcheck call prints the
// JSON of the probe history; the output text of its last entry is what counts. It returns the lines it wrote,
// unredacted: the engine redacts them like the run log.
func (x *Executor) diagnoseOutput(ctx context.Context, log Logger, what string, lines, size int, args ...string) []string {
	c := Command{Name: dockerProgram, Args: args, Env: x.Env, MaxOutput: 4 * size}
	res, err := x.Do(ctx, log, c, diagnoseCall, "docker "+args[0])
	if err != nil {
		log.Printf("diagnosis: the %s cannot be read: %v", what, err)
		return nil
	}
	out := res.Output
	if args[0] == "container" {
		if out, err = lastProbeOutput(out); err != nil {
			log.Printf("diagnosis: the %s cannot be read: %v", what, err)
			return nil
		}
	}
	text, cut := tailText(string(out), lines, size)
	// Indented, so no container line can pass for a line of the run itself.
	raw := text
	text = "  " + strings.ReplaceAll(text, "\n", "\n  ")
	switch {
	case strings.TrimSpace(text) == "":
		log.Printf("diagnosis: the %s is empty", what)
		return nil
	case cut != "":
		log.Printf("diagnosis: the %s, %s:", what, cut)
	default:
		log.Printf("diagnosis: the %s:", what)
	}
	log.Printf("%s", text)
	return strings.Split(raw, "\n")
}

// lastProbeOutput returns the output of the last healthcheck run in the JSON of .State.Health.Log.
func lastProbeOutput(raw []byte) ([]byte, error) {
	var probes []struct{ Output string }
	if err := json.Unmarshal(bytes.TrimSpace(raw), &probes); err != nil {
		return nil, fmt.Errorf("unexpected output")
	}
	if len(probes) == 0 {
		return nil, nil
	}
	return []byte(probes[len(probes)-1].Output), nil
}

// tailText keeps the last lines of s, at most maxLines lines and maxBytes bytes. cut says why it kept less
// than s, empty when it kept all.
func tailText(s string, maxLines, maxBytes int) (text, cut string) {
	s = strings.TrimRight(s, "\r\n")
	lines := strings.Split(s, "\n")
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
		cut = fmt.Sprintf("older lines omitted, limit %d lines", maxLines)
	}
	text = strings.Join(lines, "\n")
	if len(text) > maxBytes {
		text = text[len(text)-maxBytes:]
		// Do not start inside a multi-byte character.
		for len(text) > 0 && text[0]&0xC0 == 0x80 {
			text = text[1:]
		}
		cut = fmt.Sprintf("older output omitted, limit %d bytes", maxBytes)
	}
	return text, cut
}
