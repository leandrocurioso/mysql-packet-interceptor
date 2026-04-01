package proxy

import (
	"dbproxy/internal/backend"
	"dbproxy/internal/observer"
	"dbproxy/internal/protocol/mysql"
	"dbproxy/internal/protocol/postgres"
	"net"
	"sync"
)

type ProtocolType string

const (
	ProtocolPostgres ProtocolType = "postgres"
	ProtocolMySQL    ProtocolType = "mysql"
)

type Session struct {
	ClientConn  net.Conn
	BackendAddr string
	Protocol    ProtocolType
}

func (s *Session) Run() {
	defer s.ClientConn.Close()

	backendConn, err := backend.Connect(s.BackendAddr)
	if err != nil {
		if observer.Log != nil {
			observer.Log.Error("Backend connection failed", "error", err)
		}
		return
	}
	defer backendConn.Close()

	var wg sync.WaitGroup

	clientAddr := s.ClientConn.RemoteAddr().String()

	var pgState *postgres.State
	var myState *mysql.State
	wg.Add(2)

	if s.Protocol == ProtocolPostgres {
		pgState = &postgres.State{ClientAddr: clientAddr}
	} else {
		myState = &mysql.State{ClientAddr: clientAddr}
	}

	go func() {
		defer wg.Done()
		if s.Protocol == ProtocolPostgres {
			_ = postgres.HandleClientToBackend(s.ClientConn, backendConn, pgState)
		} else {
			_ = mysql.HandleClientToBackend(s.ClientConn, backendConn, myState)
		}
		if cw, ok := backendConn.(interface{ CloseWrite() error }); ok {
			cw.CloseWrite()
		} else {
			backendConn.Close()
		}
	}()

	go func() {
		defer wg.Done()
		if s.Protocol == ProtocolPostgres {
			_ = postgres.HandleBackendToClient(backendConn, s.ClientConn, pgState)
		} else {
			_ = mysql.HandleBackendToClient(backendConn, s.ClientConn, myState)
		}
		if cw, ok := s.ClientConn.(interface{ CloseWrite() error }); ok {
			cw.CloseWrite()
		} else {
			s.ClientConn.Close()
		}
	}()

	wg.Wait()
}
