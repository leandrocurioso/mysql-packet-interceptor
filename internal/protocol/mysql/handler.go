package mysql

import (
	"io"
	"net"
)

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

func HandleBackendToClient(backend, client net.Conn, state *State) error {
	pr, pw := io.Pipe()
	tee := io.TeeReader(backend, pw)

	go func() {
		ParseBackendStream(pr, state)
		pr.Close()
	}()

	_, err := io.Copy(client, tee)
	pw.Close()
	return err
}
