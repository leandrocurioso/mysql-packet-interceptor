package mysql

import (
	"dbproxy/internal/policy"
	"dbproxy/internal/proxy/constants"
	"encoding/binary"
	"fmt"
	"io"
	"time"
)

// ParseStream reads client→backend traffic and extracts queries
func ParseStream(r io.Reader, state *State) {
	defer io.Copy(io.Discard, r)

	for {
		var header [PacketHeaderSize]byte
		if _, err := io.ReadFull(r, header[:]); err != nil {
			return
		}
		length := int(header[0]) | int(header[1])<<8 | int(header[2])<<16

		payload := make([]byte, length)
		if _, err := io.ReadFull(r, payload); err != nil {
			return
		}

		if SessionPhase(state.Phase) == PhaseHandshake {
			state.Phase = int(PhaseCommand)
			continue
		}

		if len(payload) == 0 {
			continue
		}

		cmd := CommandType(payload[0])

		switch cmd {
		case ComQuery:
			query := string(payload[1:])
			policy.Enqueue(policy.QueryEvent{
				Protocol:      constants.ProtocolNameMySQL,
				Timestamp:     time.Now(),
				QueryText:     query,
				ClientAddress: state.ClientAddr,
			})

		case ComStmtPrepare:
			query := string(payload[1:])
			state.SetPendingPrepare(query)
			policy.Enqueue(policy.QueryEvent{
				Protocol:      constants.ProtocolNameMySQL,
				Timestamp:     time.Now(),
				QueryText:     query,
				Prepared:      true,
				ClientAddress: state.ClientAddr,
				QueryKind:     "prepare",
			})

		case ComStmtExecute:
			if len(payload) < StmtExecuteMinSize {
				continue
			}
			stmtID := binary.LittleEndian.Uint32(payload[1:5])
			queryText := fmt.Sprintf("[stmt_id=%d]", stmtID)
			numParams := 0

			if stmt, ok := state.LookupStatement(stmtID); ok {
				queryText = stmt.Query
				numParams = stmt.NumParams
			}

			// Decode binary parameters
			var params []string
			if numParams > 0 {
				params = ParseStmtExecuteParams(payload[1:], numParams)
			}

			policy.Enqueue(policy.QueryEvent{
				Protocol:      constants.ProtocolNameMySQL,
				Timestamp:     time.Now(),
				QueryText:     queryText,
				Prepared:      true,
				StatementID:   fmt.Sprintf("%d", stmtID),
				ClientAddress: state.ClientAddr,
				QueryKind:     "execute",
				Parameters:    params,
			})

		case ComStmtClose:
			if len(payload) >= 5 {
				stmtID := binary.LittleEndian.Uint32(payload[1:5])
				state.RemoveStatement(stmtID)
			}
		}
	}
}

// ParseBackendStream reads backend→client traffic to capture COM_STMT_PREPARE_OK responses
func ParseBackendStream(r io.Reader, state *State) {
	defer io.Copy(io.Discard, r)

	for {
		var header [PacketHeaderSize]byte
		if _, err := io.ReadFull(r, header[:]); err != nil {
			return
		}
		length := int(header[0]) | int(header[1])<<8 | int(header[2])<<16

		payload := make([]byte, length)
		if _, err := io.ReadFull(r, payload); err != nil {
			return
		}

		// Format: 0x00 (status) + 4 stmt_id + 2 num_columns + 2 num_params + 1 filler + 2 warnings
		if len(payload) >= StmtPrepareOKMinSize && payload[0] == RespOK {
			stmtID := binary.LittleEndian.Uint32(payload[1:5])
			numParams := int(binary.LittleEndian.Uint16(payload[7:9]))

			state.mu.Lock()
			hasPending := state.PendingPrepare != ""
			state.mu.Unlock()

			if hasPending {
				state.CompletePrepare(stmtID, numParams)
			}
		}
	}
}
