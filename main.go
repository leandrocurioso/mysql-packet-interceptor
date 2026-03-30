package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"strings"
	"sync"
)

const (
	listenAddr = ":3307"

	// MySQL command types
	comQuit        = 0x01
	comInitDB      = 0x02
	comQuery       = 0x03
	comFieldList   = 0x04
	comStmtPrepare = 0x16
	comStmtExecute = 0x17
	comStmtClose   = 0x19

	// MySQL field types
	typeDecimal    = 0x00
	typeTiny       = 0x01
	typeShort      = 0x02
	typeLong       = 0x03
	typeFloat      = 0x04
	typeDouble     = 0x05
	typeNull       = 0x06
	typeTimestamp  = 0x07
	typeLongLong   = 0x08
	typeInt24      = 0x09
	typeDate       = 0x0A
	typeTime       = 0x0B
	typeDateTime   = 0x0C
	typeYear       = 0x0D
	typeNewDate    = 0x0E
	typeVarChar    = 0x0F
	typeBit        = 0x10
	typeNewDecimal = 0xF6
	typeBlob       = 0xFC
	typeVarString  = 0xFD
	typeString     = 0xFE
)

// mysqlPacket represents a raw MySQL protocol packet.
type mysqlPacket struct {
	SequenceID byte
	Payload    []byte
}

// preparedStmt tracks a prepared statement's query and parameter count.
type preparedStmt struct {
	query     string
	numParams int
}

// connState holds per-connection state.
type connState struct {
	mu         sync.Mutex
	stmts      map[uint32]*preparedStmt
	nextStmtID uint32
}

func newConnState() *connState {
	return &connState{
		stmts:      make(map[uint32]*preparedStmt),
		nextStmtID: 1,
	}
}

func (cs *connState) addStmt(query string) (uint32, int) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	id := cs.nextStmtID
	cs.nextStmtID++
	numParams := strings.Count(query, "?")
	cs.stmts[id] = &preparedStmt{query: query, numParams: numParams}
	return id, numParams
}

func (cs *connState) getStmt(id uint32) *preparedStmt {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return cs.stmts[id]
}

func (cs *connState) removeStmt(id uint32) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	delete(cs.stmts, id)
}

func main() {
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		log.Fatalf("failed to listen on %s: %v", listenAddr, err)
	}
	log.Printf("MySQL interceptor listening on %s", listenAddr)

	for {
		conn, err := ln.Accept()
		if err != nil {
			log.Printf("accept error: %v", err)
			continue
		}
		go handleConnection(conn)
	}
}

func handleConnection(conn net.Conn) {
	defer conn.Close()
	remoteAddr := conn.RemoteAddr().String()
	state := newConnState()
	log.Printf("[%s] new connection", remoteAddr)

	if err := sendHandshake(conn); err != nil {
		log.Printf("[%s] handshake send error: %v", remoteAddr, err)
		return
	}

	pkt, err := readPacket(conn)
	if err != nil {
		log.Printf("[%s] failed to read auth response: %v", remoteAddr, err)
		return
	}
	username := extractNullTermString(pkt.Payload, 32)
	log.Printf("[%s] client authenticated as %q", remoteAddr, username)

	if err := sendOK(conn, 2, 0, 0); err != nil {
		log.Printf("[%s] failed to send OK: %v", remoteAddr, err)
		return
	}

	for {
		pkt, err := readPacket(conn)
		if err != nil {
			if err != io.EOF {
				log.Printf("[%s] read error: %v", remoteAddr, err)
			}
			log.Printf("[%s] connection closed", remoteAddr)
			return
		}

		if len(pkt.Payload) == 0 {
			continue
		}

		cmdByte := pkt.Payload[0]
		cmdPayload := pkt.Payload[1:]

		switch cmdByte {
		case comQuit:
			log.Printf("[%s] COM_QUIT", remoteAddr)
			return

		case comQuery:
			query := string(cmdPayload)
			log.Printf("[%s] COM_QUERY: %s", remoteAddr, query)
			if err := sendOK(conn, pkt.SequenceID+1, 1, 0); err != nil {
				log.Printf("[%s] failed to send OK: %v", remoteAddr, err)
				return
			}

		case comInitDB:
			schema := string(cmdPayload)
			log.Printf("[%s] COM_INIT_DB: %s", remoteAddr, schema)
			if err := sendOK(conn, pkt.SequenceID+1, 0, 0); err != nil {
				return
			}

		case comStmtPrepare:
			query := string(cmdPayload)
			stmtID, numParams := state.addStmt(query)
			log.Printf("[%s] COM_STMT_PREPARE (stmt_id=%d, params=%d): %s", remoteAddr, stmtID, numParams, query)
			if err := sendStmtPrepareOK(conn, pkt.SequenceID+1, stmtID, numParams); err != nil {
				return
			}

		case comStmtExecute:
			stmtID := binary.LittleEndian.Uint32(cmdPayload[:4])
			stmt := state.getStmt(stmtID)
			if stmt == nil {
				log.Printf("[%s] COM_STMT_EXECUTE unknown stmt_id=%d", remoteAddr, stmtID)
				if err := sendError(conn, pkt.SequenceID+1, 1243, "Unknown prepared statement"); err != nil {
					return
				}
				continue
			}
			params := parseStmtExecuteParams(cmdPayload, stmt.numParams)
			log.Printf("[%s] COM_STMT_EXECUTE (stmt_id=%d): %s", remoteAddr, stmtID, stmt.query)
			for i, v := range params {
				log.Printf("[%s]   param[%d] = %s", remoteAddr, i, v)
			}
			if err := sendOK(conn, pkt.SequenceID+1, 1, 1); err != nil {
				return
			}

		case comStmtClose:
			if len(cmdPayload) >= 4 {
				stmtID := binary.LittleEndian.Uint32(cmdPayload[:4])
				state.removeStmt(stmtID)
				log.Printf("[%s] COM_STMT_CLOSE (stmt_id=%d)", remoteAddr, stmtID)
			}

		case comFieldList:
			log.Printf("[%s] COM_FIELD_LIST: %s", remoteAddr, string(cmdPayload))
			if err := sendEOF(conn, pkt.SequenceID+1); err != nil {
				return
			}

		default:
			log.Printf("[%s] unhandled command: 0x%02x (%d bytes)", remoteAddr, cmdByte, len(cmdPayload))
			if err := sendOK(conn, pkt.SequenceID+1, 0, 0); err != nil {
				return
			}
		}
	}
}

// parseStmtExecuteParams extracts parameter values from a COM_STMT_EXECUTE payload.
// Layout: 4 stmt_id + 1 flags + 4 iteration_count + null_bitmap + 1 new_params_flag + types + values.
func parseStmtExecuteParams(data []byte, numParams int) []string {
	if numParams == 0 {
		return nil
	}

	params := make([]string, numParams)
	offset := 4 + 1 + 4 // skip stmt_id(4) + flags(1) + iteration_count(4)

	if offset >= len(data) {
		return params
	}

	// Null bitmap.
	nullBitmapLen := (numParams + 7) / 8
	if offset+nullBitmapLen > len(data) {
		return params
	}
	nullBitmap := data[offset : offset+nullBitmapLen]
	offset += nullBitmapLen

	// Check which params are NULL.
	isNull := func(i int) bool {
		return nullBitmap[i/8]&(1<<uint(i%8)) != 0
	}

	// new-params-bound flag.
	if offset >= len(data) {
		return params
	}
	newParamsBound := data[offset]
	offset++

	// Read type info if new params are bound.
	paramTypes := make([]byte, numParams)
	if newParamsBound == 1 {
		for i := range numParams {
			if offset+2 > len(data) {
				return params
			}
			paramTypes[i] = data[offset]
			offset += 2 // type(1) + unsigned flag(1)
		}
	}

	// Read values.
	for i := range numParams {
		if isNull(i) {
			params[i] = "NULL"
			continue
		}

		var val string
		val, offset = readParamValue(data, offset, paramTypes[i])
		params[i] = val
	}

	return params
}

// readParamValue reads a single parameter value from the binary data at the given offset.
func readParamValue(data []byte, offset int, fieldType byte) (string, int) {
	if offset >= len(data) {
		return "<truncated>", offset
	}

	switch fieldType {
	case typeTiny:
		if offset+1 > len(data) {
			return "<truncated>", offset
		}
		return fmt.Sprintf("%d", int8(data[offset])), offset + 1

	case typeShort, typeYear:
		if offset+2 > len(data) {
			return "<truncated>", offset
		}
		return fmt.Sprintf("%d", int16(binary.LittleEndian.Uint16(data[offset:]))), offset + 2

	case typeLong, typeInt24:
		if offset+4 > len(data) {
			return "<truncated>", offset
		}
		return fmt.Sprintf("%d", int32(binary.LittleEndian.Uint32(data[offset:]))), offset + 4

	case typeLongLong:
		if offset+8 > len(data) {
			return "<truncated>", offset
		}
		return fmt.Sprintf("%d", int64(binary.LittleEndian.Uint64(data[offset:]))), offset + 8

	case typeFloat:
		if offset+4 > len(data) {
			return "<truncated>", offset
		}
		bits := binary.LittleEndian.Uint32(data[offset:])
		return fmt.Sprintf("%g", math.Float32frombits(bits)), offset + 4

	case typeDouble:
		if offset+8 > len(data) {
			return "<truncated>", offset
		}
		bits := binary.LittleEndian.Uint64(data[offset:])
		return fmt.Sprintf("%g", math.Float64frombits(bits)), offset + 8

	case typeDecimal, typeNewDecimal, typeVarChar, typeBit, typeBlob,
		typeVarString, typeString, typeTimestamp, typeDate, typeTime,
		typeDateTime, typeNewDate:
		// Length-encoded string.
		str, newOffset := readLenEncString(data, offset)
		return fmt.Sprintf("%q", str), newOffset

	case typeNull:
		return "NULL", offset

	default:
		// Best effort: try length-encoded string.
		str, newOffset := readLenEncString(data, offset)
		return fmt.Sprintf("%q", str), newOffset
	}
}

// readLenEncString reads a MySQL length-encoded string.
func readLenEncString(data []byte, offset int) (string, int) {
	if offset >= len(data) {
		return "", offset
	}

	first := data[offset]
	offset++

	var length int
	switch {
	case first < 0xFB:
		length = int(first)
	case first == 0xFC:
		if offset+2 > len(data) {
			return "", offset
		}
		length = int(binary.LittleEndian.Uint16(data[offset:]))
		offset += 2
	case first == 0xFD:
		if offset+3 > len(data) {
			return "", offset
		}
		length = int(uint32(data[offset]) | uint32(data[offset+1])<<8 | uint32(data[offset+2])<<16)
		offset += 3
	case first == 0xFE:
		if offset+8 > len(data) {
			return "", offset
		}
		length = int(binary.LittleEndian.Uint64(data[offset:]))
		offset += 8
	default:
		return "", offset
	}

	if offset+length > len(data) {
		return string(data[offset:]), len(data)
	}
	return string(data[offset : offset+length]), offset + length
}

// readPacket reads a single MySQL protocol packet from the connection.
func readPacket(conn net.Conn) (mysqlPacket, error) {
	header := make([]byte, 4)
	if _, err := io.ReadFull(conn, header); err != nil {
		return mysqlPacket{}, err
	}

	payloadLen := int(uint32(header[0]) | uint32(header[1])<<8 | uint32(header[2])<<16)
	seqID := header[3]

	payload := make([]byte, payloadLen)
	if _, err := io.ReadFull(conn, payload); err != nil {
		return mysqlPacket{}, fmt.Errorf("reading payload (%d bytes): %w", payloadLen, err)
	}

	return mysqlPacket{SequenceID: seqID, Payload: payload}, nil
}

// writePacket writes a MySQL protocol packet to the connection.
func writePacket(conn net.Conn, seqID byte, payload []byte) error {
	length := len(payload)
	header := []byte{
		byte(length),
		byte(length >> 8),
		byte(length >> 16),
		seqID,
	}
	if _, err := conn.Write(header); err != nil {
		return err
	}
	_, err := conn.Write(payload)
	return err
}

// sendHandshake sends a MySQL server handshake (protocol v10) greeting packet.
func sendHandshake(conn net.Conn) error {
	var buf []byte

	buf = append(buf, 10) // protocol version 10
	buf = append(buf, []byte("5.7.99-interceptor\x00")...)
	buf = append(buf, 0x01, 0x00, 0x00, 0x00) // connection ID

	authData1 := []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08}
	buf = append(buf, authData1...)
	buf = append(buf, 0x00) // filler

	capLow := uint16(0xFFFF)
	buf = append(buf, byte(capLow), byte(capLow>>8))
	buf = append(buf, 45)         // charset utf8mb4
	buf = append(buf, 0x02, 0x00) // status flags
	capHigh := uint16(0x807F)
	buf = append(buf, byte(capHigh), byte(capHigh>>8))
	buf = append(buf, 21)                // auth data length
	buf = append(buf, make([]byte, 10)...) // reserved

	authData2 := []byte{0x09, 0x0A, 0x0B, 0x0C, 0x0D, 0x0E, 0x0F, 0x10, 0x11, 0x12, 0x13, 0x14, 0x00}
	buf = append(buf, authData2...)
	buf = append(buf, []byte("mysql_native_password\x00")...)

	return writePacket(conn, 0, buf)
}

// sendOK sends a MySQL OK packet with affected rows and last insert ID.
func sendOK(conn net.Conn, seqID byte, affectedRows, lastInsertID uint64) error {
	var payload []byte
	payload = append(payload, 0x00) // OK marker
	payload = appendLenEncInt(payload, affectedRows)
	payload = appendLenEncInt(payload, lastInsertID)
	payload = append(payload, 0x02, 0x00) // status flags: SERVER_STATUS_AUTOCOMMIT
	payload = append(payload, 0x00, 0x00) // warnings
	return writePacket(conn, seqID, payload)
}

// sendError sends a MySQL ERR packet.
func sendError(conn net.Conn, seqID byte, code uint16, message string) error {
	var payload []byte
	payload = append(payload, 0xFF) // ERR marker
	payload = append(payload, byte(code), byte(code>>8))
	payload = append(payload, '#')
	payload = append(payload, []byte("HY000")...) // SQL state
	payload = append(payload, []byte(message)...)
	return writePacket(conn, seqID, payload)
}

// sendEOF sends a MySQL EOF packet.
func sendEOF(conn net.Conn, seqID byte) error {
	payload := []byte{
		0xFE,       // EOF marker
		0x00, 0x00, // warnings
		0x02, 0x00, // status flags
	}
	return writePacket(conn, seqID, payload)
}

// sendStmtPrepareOK sends a COM_STMT_PREPARE_OK response with the correct param count.
func sendStmtPrepareOK(conn net.Conn, seqID byte, stmtID uint32, numParams int) error {
	payload := []byte{
		0x00, // OK status
		byte(stmtID), byte(stmtID >> 8), byte(stmtID >> 16), byte(stmtID >> 24),
		0x00, 0x00, // num columns
		byte(numParams), byte(numParams >> 8), // num params
		0x00,       // filler
		0x00, 0x00, // warning count
	}
	seq := seqID
	if err := writePacket(conn, seq, payload); err != nil {
		return err
	}
	seq++

	// Send a column definition for each parameter, followed by EOF.
	for i := range numParams {
		if err := sendParamColumnDef(conn, seq, i); err != nil {
			return err
		}
		seq++
	}
	if numParams > 0 {
		if err := sendEOF(conn, seq); err != nil {
			return err
		}
	}
	return nil
}

// sendParamColumnDef sends a minimal column definition packet for a prepared statement parameter.
func sendParamColumnDef(conn net.Conn, seqID byte, index int) error {
	var payload []byte
	// catalog "def"
	payload = appendLenEncString(payload, "def")
	// schema, table, org_table, name, org_name — all empty
	for range 5 {
		payload = appendLenEncString(payload, fmt.Sprintf("param_%d", index))
	}
	// filler
	payload = append(payload, 0x0C)
	// character set utf8 (33)
	payload = append(payload, 0x21, 0x00)
	// column length
	payload = append(payload, 0x00, 0x00, 0x00, 0x00)
	// column type: VAR_STRING
	payload = append(payload, typeVarString)
	// flags
	payload = append(payload, 0x00, 0x00)
	// decimals
	payload = append(payload, 0x00)
	// filler
	payload = append(payload, 0x00, 0x00)
	return writePacket(conn, seqID, payload)
}

// appendLenEncInt appends a length-encoded integer to a byte slice.
func appendLenEncInt(b []byte, v uint64) []byte {
	switch {
	case v < 251:
		return append(b, byte(v))
	case v < 1<<16:
		return append(b, 0xFC, byte(v), byte(v>>8))
	case v < 1<<24:
		return append(b, 0xFD, byte(v), byte(v>>8), byte(v>>16))
	default:
		return append(b, 0xFE, byte(v), byte(v>>8), byte(v>>16), byte(v>>24),
			byte(v>>32), byte(v>>40), byte(v>>48), byte(v>>56))
	}
}

// appendLenEncString appends a length-encoded string to a byte slice.
func appendLenEncString(b []byte, s string) []byte {
	b = appendLenEncInt(b, uint64(len(s)))
	return append(b, s...)
}

// extractNullTermString extracts a null-terminated string starting at offset.
func extractNullTermString(data []byte, offset int) string {
	if offset >= len(data) {
		return ""
	}
	end := offset
	for end < len(data) && data[end] != 0x00 {
		end++
	}
	return string(data[offset:end])
}
