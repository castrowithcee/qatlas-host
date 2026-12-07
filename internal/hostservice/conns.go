package hostservice

import "net"

// track counts conn in, unless its channel serves as many connections as it may.
func (s *server) track(conn net.Conn, station bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if station && s.stationConns >= maxStationConns || !station && len(s.conns)-s.stationConns >= maxConns {
		return false
	}
	if station {
		s.stationConns++
	}
	s.conns[conn] = false
	return true
}

func (s *server) untrack(conn net.Conn, station bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.conns, conn)
	if station {
		s.stationConns--
	}
}
