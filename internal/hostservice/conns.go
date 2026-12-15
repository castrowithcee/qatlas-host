package hostservice

import "net"

// track counts conn in, unless its channel serves as many connections as it may.
func (s *server) track(conn net.Conn, channel string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	stations := 0
	for _, n := range s.stationConns {
		stations += n
	}
	if channel != "" && s.stationConns[channel] >= maxStationConns || channel == "" && len(s.conns)-stations >= maxConns {
		return false
	}
	if channel != "" {
		s.stationConns[channel]++
	}
	s.conns[conn] = false
	return true
}

func (s *server) untrack(conn net.Conn, channel string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.conns, conn)
	if channel != "" {
		s.stationConns[channel]--
	}
}
