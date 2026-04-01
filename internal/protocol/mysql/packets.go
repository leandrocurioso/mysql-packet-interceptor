package mysql

// MySQL command byte constants
// See: https://dev.mysql.com/doc/dev/mysql-server/latest/page_protocol_com_query.html
type CommandType byte

const (
	ComQuery       CommandType = 0x03
	ComStmtPrepare CommandType = 0x16
	ComStmtExecute CommandType = 0x17
	ComStmtClose   CommandType = 0x19
)

// Server response status bytes
const (
	RespOK byte = 0x00
)

// Session phase constants
type SessionPhase int

const (
	PhaseHandshake SessionPhase = iota
	PhaseCommand
)

// Wire protocol constants
const (
	PacketHeaderSize     = 4
	StmtIDSize           = 4
	StmtExecuteMinSize   = 10  // 1 cmd + 4 stmt_id + 1 flags + 4 iteration_count
	StmtPrepareOKMinSize = 12  // 1 status + 4 stmt_id + 2 num_columns + 2 num_params + 1 filler + 2 warnings
)

// MySQL field types used in COM_STMT_EXECUTE binary parameter encoding
// See: https://dev.mysql.com/doc/dev/mysql-server/latest/field__types_8h.html
type FieldType byte

const (
	FieldTypeDecimal    FieldType = 0x00
	FieldTypeTiny       FieldType = 0x01
	FieldTypeShort      FieldType = 0x02
	FieldTypeLong       FieldType = 0x03
	FieldTypeFloat      FieldType = 0x04
	FieldTypeDouble     FieldType = 0x05
	FieldTypeNull       FieldType = 0x06
	FieldTypeTimestamp  FieldType = 0x07
	FieldTypeLongLong   FieldType = 0x08
	FieldTypeInt24      FieldType = 0x09
	FieldTypeDate       FieldType = 0x0A
	FieldTypeTime       FieldType = 0x0B
	FieldTypeDateTime   FieldType = 0x0C
	FieldTypeYear       FieldType = 0x0D
	FieldTypeNewDate    FieldType = 0x0E
	FieldTypeVarChar    FieldType = 0x0F
	FieldTypeBit        FieldType = 0x10
	FieldTypeNewDecimal FieldType = 0xF6
	FieldTypeBlob       FieldType = 0xFC
	FieldTypeVarString  FieldType = 0xFD
	FieldTypeString     FieldType = 0xFE
)
