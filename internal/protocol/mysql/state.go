package mysql

import "sync"

// PreparedStmt tracks a prepared statement's query and parameter count
type PreparedStmt struct {
	Query     string
	NumParams int
}

// Tracks per-session state for the MySQL protocol
type State struct {
	ClientAddr         string
	Phase              int
	mu                 sync.Mutex
	PreparedStatements map[uint32]*PreparedStmt
	PendingPrepare     string
}

// SetPendingPrepare stores the query text while waiting for the server's response
func (s *State) SetPendingPrepare(query string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.PendingPrepare = query
}

// CompletePrepare associates a server-returned statement_id with the pending query and param count
func (s *State) CompletePrepare(stmtID uint32, numParams int) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	query := s.PendingPrepare
	s.PendingPrepare = ""
	if s.PreparedStatements == nil {
		s.PreparedStatements = make(map[uint32]*PreparedStmt)
	}
	s.PreparedStatements[stmtID] = &PreparedStmt{
		Query:     query,
		NumParams: numParams,
	}
	return query
}

// LookupStatement retrieves the prepared statement info for a given statement_id
func (s *State) LookupStatement(stmtID uint32) (*PreparedStmt, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	stmt, ok := s.PreparedStatements[stmtID]
	return stmt, ok
}

// RemoveStatement removes a prepared statement from the map
func (s *State) RemoveStatement(stmtID uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.PreparedStatements, stmtID)
}
