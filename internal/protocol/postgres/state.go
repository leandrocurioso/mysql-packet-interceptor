package postgres

import "sync"

// Tracks per-session state for the Postgres protocol
type State struct {
	ClientAddr         string
	mu                 sync.Mutex
	PreparedStatements map[string]string
}

// StoreStatement saves a prepared statement name → query mapping
func (s *State) StoreStatement(name, query string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.PreparedStatements == nil {
		s.PreparedStatements = make(map[string]string)
	}
	s.PreparedStatements[name] = query
}

// LookupStatement retrieves the query text for a given prepared statement name
func (s *State) LookupStatement(name string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q, ok := s.PreparedStatements[name]
	return q, ok
}
