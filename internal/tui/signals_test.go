package tui

import (
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// noInit starts the program on a model the test has already loaded.
type noInit struct{ *Model }

func (noInit) Init() tea.Cmd { return nil }

// A Ctrl-C at the password prompt of sudo reaches the interface as well, and the program may read the SIGINT only
// after sudo gave the terminal back. It never ends the interface, which reports the interruption; SIGTERM still quits.
// The signals go through a channel of the test, so no real signal reaches the test process.
func TestSigintOfTheHandoverDoesNotEndTheInterface(t *testing.T) {
	m, f := sudoCtModel(t, containersBackend(), "")
	selectContainer(t, m, "demo-stack-app-1")
	send(m, "ctrl+r")
	sigs := make(chan os.Signal)
	aborted := exitCode(t, "130")
	m.root.exec = func(c tea.ExecCommand, fn tea.ExecCallback) tea.Cmd {
		c.(*handover).start = func(cmd *exec.Cmd) error {
			f.execs = append(f.execs, cmd)
			sigs <- syscall.SIGINT // taken while the program is still busy with the handover
			return aborted
		}
		return tea.Exec(c, fn)
	}
	in, typed, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = in.Close(); _ = typed.Close() })
	ran := make(chan struct{})
	var once sync.Once
	seen := func(_ tea.Model, msg tea.Msg) tea.Msg {
		if _, ok := msg.(hostRanMsg); ok {
			once.Do(func() { close(ran) })
		}
		return msg
	}
	p := newProgram(t.Context(), noInit{m}, sigs, tea.WithInput(in), tea.WithOutput(&strings.Builder{}),
		tea.WithWindowSize(ctWide, ctWideRows), tea.WithFilter(seen))
	type result struct {
		model tea.Model
		err   error
	}
	done := make(chan result, 1)
	go func() { final, err := p.Run(); done <- result{final, err} }()
	if _, err := typed.WriteString("y"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ran:
	case r := <-done:
		t.Fatalf("the interface ended before the result of sudo: %v", r.err)
	}
	// The SIGINT of the handover has been handled once the channel takes the next signal.
	sigs <- syscall.SIGTERM
	r := <-done
	if r.err != nil {
		t.Fatalf("the interface ended with %v", r.err)
	}
	if len(f.execs) != 1 {
		t.Fatalf("handovers %d", len(f.execs))
	}
	if screen := flat(r.model.(*Model).render()); !strings.Contains(screen, "The run was interrupted before Qatlas Host answered.") ||
		!strings.Contains(screen, "0 ok, 1 failed") {
		t.Fatalf("the interruption is not reported:\n%s", r.model.(*Model).render())
	}
}
