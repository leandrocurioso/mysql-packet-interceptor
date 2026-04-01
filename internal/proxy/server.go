package proxy

import (
	"dbproxy/internal/config"
	"dbproxy/internal/observer"
	"dbproxy/internal/proxy/constants"
	"net"
)

type Server struct {
	cfg      *config.Config
	stopChan chan struct{}
}

func NewServer(cfg *config.Config) *Server {
	return &Server{
		cfg:      cfg,
		stopChan: make(chan struct{}),
	}
}

func (s *Server) Start() {
	if s.cfg.Postgres.Enabled {
		go s.listenAndServe(s.cfg.Postgres, ProtocolPostgres)
	}
	if s.cfg.MySQL.Enabled {
		go s.listenAndServe(s.cfg.MySQL, ProtocolMySQL)
	}
}

func (s *Server) listenAndServe(cfg config.ProxyConfig, proto ProtocolType) {
	listener, err := net.Listen(constants.NetworkTCP, cfg.ListenAddr)
	if err != nil {
		if observer.Log != nil {
			observer.Log.Error("Failed to start listener", "protocol", proto, "error", err)
		}
		return
	}
	defer listener.Close()

	if observer.Log != nil {
		observer.Log.Info("Proxy listening", "protocol", proto, "addr", cfg.ListenAddr, "backend", cfg.BackendAddr)
	}

	for {
		select {
		case <-s.stopChan:
			return
		default:
		}

		conn, err := listener.Accept()
		if err != nil {
			if observer.Log != nil {
				observer.Log.Error("Accept error", "protocol", proto, "error", err)
			}
			continue
		}

		session := &Session{
			ClientConn:  conn,
			BackendAddr: cfg.BackendAddr,
			Protocol:    proto,
		}
		go session.Run()
	}
}
