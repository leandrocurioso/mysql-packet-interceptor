package postgres

// PostgreSQL frontend (client) message types
// See: https://www.postgresql.org/docs/current/protocol-message-formats.html
type MessageType byte

const (
	// MsgQuery is the Simple Query message ('Q')
	MsgQuery MessageType = 'Q'
	// MsgParse is the Parse message for extended query protocol ('P')
	MsgParse MessageType = 'P'
	// MsgBind is the Bind message that attaches parameters to a prepared statement ('B')
	MsgBind MessageType = 'B'
	// MsgExecute is the Execute message that runs a bound portal ('E')
	MsgExecute MessageType = 'E'
)

// Wire protocol constants
const (
	// HeaderSize is the length prefix size in bytes (int32)
	HeaderSize uint32 = 4
	// MaxStartupLength is the maximum allowed startup message length
	MaxStartupLength uint32 = 100_000
	// MinParseParts is the minimum number of null-separated parts in a Parse message
	// (statement name + query text)
	MinParseParts = 2
	// MinBindParts is the minimum number of null-separated leading parts in a Bind message
	// (portal name + statement name)
	MinBindParts = 2
)
