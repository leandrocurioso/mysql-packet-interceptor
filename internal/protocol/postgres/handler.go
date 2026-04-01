package postgres

import (
	"io"
	"net"
)

// HandleClientToBackend intercepts the traffic to parse it
func HandleClientToBackend(client, backend net.Conn, state *State) error {
	pr, pw := io.Pipe()
	tee := io.TeeReader(client, pw)

	go func() {
		ParseStream(pr, state)
		pr.Close()
	}()

	_, err := io.Copy(backend, tee)
	pw.Close()
	return err
}

// HandleBackendToClient just forwards for now
func HandleBackendToClient(backend, client net.Conn, state *State) error {
	_, err := io.Copy(client, backend)
	return err
}
