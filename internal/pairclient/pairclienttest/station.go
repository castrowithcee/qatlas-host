package pairclienttest

import (
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"golang.org/x/crypto/ssh"
)

// The answers of a coupled host to the read questions.
const (
	StatusAnswer = `{"v":1,"ok":true,"result":{"version":"1.2.3","started_at":"2026-01-01T00:00:00Z"}}` + "\n"
	UsageAnswer  = `{"v":1,"ok":true,"result":{"cpu_percent":12.5,"cores":4,"memory":{"total_bytes":100,"used_bytes":40,"available_bytes":60}}}` + "\n"
	// AlertsAnswer holds one entry, as a host with a kill in the last 24 hours answers.
	AlertsAnswer = `{"v":1,"ok":true,"result":{"oom":[{"time":"2026-01-01T10:00:00Z","program":"demo","service":"demo-app.service"}]}}` + "\n"
	// BackupAnswer is that of a host whose regular backup is on and ran well; UpdatesAnswer one with open updates.
	BackupAnswer  = `{"v":1,"ok":true,"result":{"enabled":true,"last":{"finished":"2026-01-01T03:00:00Z","result":"ok"}}}` + "\n"
	UpdatesAnswer = `{"v":1,"ok":true,"result":{"supported":true,"open":5,"security":2,"reboot_required":true}}` + "\n"
	// NotAllowedAnswer is that of an older host to a question it does not know.
	NotAllowedAnswer = `{"v":1,"ok":false,"error":{"code":"not-allowed","message":"a control station may not ask this question"}}` + "\n"
)

// Station is a fake coupled host: it accepts one key of the station, answers the read questions and swaps the key
// on station.rekey as the forced command does.
type Station struct {
	*Host
	// Down makes the host close each connection before the handshake.
	Down atomic.Bool

	id  string
	mu  sync.Mutex
	key ssh.PublicKey
	// devices are the keys of further control stations the host admitted.
	devices []ssh.PublicKey
	lines   []string
	// rekey, when set, answers a swap to key instead; with swap the host takes key anyway.
	rekey func(key string) (answer string, swap bool)
}

// StartStation runs a coupled host that holds key for the station id until the test ends. rekey may replace the
// answer to a swap; nil swaps and answers as a host does.
func StartStation(t testing.TB, key ssh.PublicKey, id string, rekey func(key string) (answer string, swap bool)) *Station {
	t.Helper()
	s := &Station{id: id, key: key, rekey: rekey}
	s.run(t, "", s.answer)
	return s
}

// run starts the host for the role. It keeps each line before the answer goes out, so that Read holds it as soon as
// the caller has the answer.
func (s *Station) run(t testing.TB, role string, answer func(line string) []byte) {
	t.Helper()
	s.Host = Start(t, Options{Accepts: s.accepts, Down: s.Down.Load, Role: role, MaxLines: 7, Answer: func(line string) []byte {
		s.mu.Lock()
		s.lines = append(s.lines, line)
		s.mu.Unlock()
		return answer(line)
	}})
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	go func() {
		for {
			select {
			case <-s.Lines:
			case <-done:
				return
			}
		}
	}()
}

// Holds reports whether the host accepts k.
func (s *Station) Holds(k ssh.PublicKey) bool { return s.accepts(k) }

// Read returns the request lines the host read so far.
func (s *Station) Read() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.lines...)
}

func (s *Station) accepts(k ssh.PublicKey) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.ContainsFunc(append([]ssh.PublicKey{s.key}, s.devices...), func(own ssh.PublicKey) bool {
		return string(k.Marshal()) == string(own.Marshal())
	})
}

func (s *Station) answer(line string) []byte {
	switch {
	case strings.Contains(line, `"station.rekey"`):
		return []byte(s.swap(line))
	case strings.Contains(line, `"status"`):
		return []byte(StatusAnswer)
	case strings.Contains(line, `"alerts.read"`):
		return []byte(AlertsAnswer)
	case strings.Contains(line, `"backup.read"`):
		return []byte(BackupAnswer)
	case strings.Contains(line, `"updates.read"`):
		return []byte(UpdatesAnswer)
	case strings.Contains(line, `"station.backup-keys"`):
		return []byte(NotAllowedAnswer)
	case line == "":
		return []byte("\n")
	}
	return []byte(UsageAnswer)
}

func (s *Station) swap(line string) string {
	var req struct{ Key string }
	_ = json.Unmarshal([]byte(line), &req)
	k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(req.Key))
	if err != nil {
		return `{"v":1,"error":{"code":"bad-key","message":"x"}}` + "\n"
	}
	answer, swap := `{"v":1,"ok":true,"result":{"id":"`+s.id+`","fingerprint":"`+ssh.FingerprintSHA256(k)+`"}}`+"\n", true
	if s.rekey != nil {
		answer, swap = s.rekey(req.Key)
	}
	if swap {
		s.mu.Lock()
		s.key = k
		s.mu.Unlock()
	}
	return answer
}
