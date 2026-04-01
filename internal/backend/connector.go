package backend

import (
	"dbproxy/internal/proxy/constants"
	"fmt"
	"net"
)

// Connect establishes a connection to the raw backend address
func Connect(addr string) (net.Conn, error) {
	conn, err := net.Dial(constants.NetworkTCP, addr)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to backend %s: %w", addr, err)
	}
	return conn, nil
}
