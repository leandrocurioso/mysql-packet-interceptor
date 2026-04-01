package postgres

import (
	"bytes"
	"dbproxy/internal/policy"
	"dbproxy/internal/proxy/constants"
	"encoding/binary"
	"fmt"
	"io"
	"time"
)

// ParseStream continuously reads from the client stream to extract queries
func ParseStream(r io.Reader, state *State) {
	// Drain the stream if an error occurs so the proxy doesn't block unconditionally
	defer io.Copy(io.Discard, r)

	// 1. Startup message
	var lenBuf [HeaderSize]byte
	if _, err := io.ReadFull(r, lenBuf[:]); err != nil {
		return
	}
	length := binary.BigEndian.Uint32(lenBuf[:])
	if length < HeaderSize || length > MaxStartupLength {
		return
	}
	payload := make([]byte, length-HeaderSize)
	if _, err := io.ReadFull(r, payload); err != nil {
		return
	}

	// Read regular messages
	for {
		var typeBuf [1]byte
		if _, err := io.ReadFull(r, typeBuf[:]); err != nil {
			return
		}

		if _, err := io.ReadFull(r, lenBuf[:]); err != nil {
			return
		}
		msgLen := binary.BigEndian.Uint32(lenBuf[:])
		if msgLen < HeaderSize {
			return // invalid length
		}

		msgPayload := make([]byte, msgLen-HeaderSize)
		if _, err := io.ReadFull(r, msgPayload); err != nil {
			return
		}

		msgType := MessageType(typeBuf[0])

		switch msgType {
		case MsgQuery:
			if len(msgPayload) > 0 {
				query := string(msgPayload[:len(msgPayload)-1])
				policy.Enqueue(policy.QueryEvent{
					Protocol:      constants.ProtocolNamePostgres,
					Timestamp:     time.Now(),
					QueryText:     query,
					ClientAddress: state.ClientAddr,
				})
			}

		case MsgParse:
			parts := bytes.SplitN(msgPayload, []byte{0}, 3)
			if len(parts) >= MinParseParts {
				stmtName := string(parts[0])
				query := string(parts[1])

				// Store in state for later Bind/Execute correlation
				state.StoreStatement(stmtName, query)

				policy.Enqueue(policy.QueryEvent{
					Protocol:      constants.ProtocolNamePostgres,
					Timestamp:     time.Now(),
					QueryText:     query,
					Prepared:      true,
					StatementID:   stmtName,
					ClientAddress: state.ClientAddr,
					QueryKind:     "prepare",
				})
			}

		case MsgBind:
			// Bind message format: portal_name\0 statement_name\0 <param format codes> <params> ...
			params := parseBindParams(msgPayload)
			// Extract portal and statement name
			parts := bytes.SplitN(msgPayload, []byte{0}, 3)
			if len(parts) >= MinBindParts {
				stmtName := string(parts[1])
				queryText := ""
				if q, ok := state.LookupStatement(stmtName); ok {
					queryText = q
				}

				policy.Enqueue(policy.QueryEvent{
					Protocol:      constants.ProtocolNamePostgres,
					Timestamp:     time.Now(),
					QueryText:     queryText,
					Prepared:      true,
					StatementID:   stmtName,
					ClientAddress: state.ClientAddr,
					QueryKind:     "execute",
					Parameters:    params,
				})
			}
		}
	}
}

// parseBindParams extracts parameter values from a Postgres Bind message payload.
// Format: portal\0 stmt\0 int16(numFormatCodes) int16[]formatCodes int16(numParams) [int32(len) bytes]
func parseBindParams(payload []byte) []string {
	idx := 0
	nulls := 0
	for idx < len(payload) && nulls < 2 {
		if payload[idx] == 0 {
			nulls++
		}
		idx++
	}
	if idx >= len(payload) {
		return nil
	}

	remaining := payload[idx:]
	if len(remaining) < 2 {
		return nil
	}

	// Number of parameter format codes
	numFormatCodes := int(binary.BigEndian.Uint16(remaining[:2]))
	remaining = remaining[2:]

	// Skip format codes (2 bytes each)
	skip := numFormatCodes * 2
	if len(remaining) < skip {
		return nil
	}
	remaining = remaining[skip:]

	if len(remaining) < 2 {
		return nil
	}

	// Number of parameters
	numParams := int(binary.BigEndian.Uint16(remaining[:2]))
	remaining = remaining[2:]

	params := make([]string, 0, numParams)
	for i := 0; i < numParams; i++ {
		if len(remaining) < 4 {
			break
		}
		paramLen := int(int32(binary.BigEndian.Uint32(remaining[:4])))
		remaining = remaining[4:]

		if paramLen == -1 {
			params = append(params, "NULL")
			continue
		}

		if len(remaining) < paramLen {
			break
		}
		params = append(params, fmt.Sprintf("%s", remaining[:paramLen]))
		remaining = remaining[paramLen:]
	}

	return params
}
