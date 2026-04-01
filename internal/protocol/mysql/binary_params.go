package mysql

import (
	"encoding/binary"
	"fmt"
	"math"
)

// ParseStmtExecuteParams extracts parameter values from a COM_STMT_EXECUTE payload.
// Layout: 4 stmt_id + 1 flags + 4 iteration_count + [null_bitmap] + 1 new_params_flag + [types] + [values]
func ParseStmtExecuteParams(data []byte, numParams int) []string {
	if numParams == 0 {
		return nil
	}

	params := make([]string, numParams)
	offset := StmtIDSize + 1 + 4 // skip stmt_id(4) + flags(1) + iteration_count(4)

	if offset >= len(data) {
		return params
	}

	// Null bitmap: (numParams + 7) / 8 bytes
	nullBitmapLen := (numParams + 7) / 8
	if offset+nullBitmapLen > len(data) {
		return params
	}
	nullBitmap := data[offset : offset+nullBitmapLen]
	offset += nullBitmapLen

	isNull := func(i int) bool {
		return nullBitmap[i/8]&(1<<uint(i%8)) != 0
	}

	// new-params-bound flag
	if offset >= len(data) {
		return params
	}
	newParamsBound := data[offset]
	offset++

	// Read type info (2 bytes each: type + unsigned flag)
	paramTypes := make([]FieldType, numParams)
	if newParamsBound == 1 {
		for i := range numParams {
			if offset+2 > len(data) {
				return params
			}
			paramTypes[i] = FieldType(data[offset])
			offset += 2
		}
	}

	// Read values based on their types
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

// readParamValue reads a single binary-encoded parameter value
func readParamValue(data []byte, offset int, fieldType FieldType) (string, int) {
	if offset >= len(data) {
		return "<truncated>", offset
	}

	switch fieldType {
	case FieldTypeTiny:
		if offset+1 > len(data) {
			return "<truncated>", offset
		}
		return fmt.Sprintf("%d", int8(data[offset])), offset + 1

	case FieldTypeShort, FieldTypeYear:
		if offset+2 > len(data) {
			return "<truncated>", offset
		}
		return fmt.Sprintf("%d", int16(binary.LittleEndian.Uint16(data[offset:]))), offset + 2

	case FieldTypeLong, FieldTypeInt24:
		if offset+4 > len(data) {
			return "<truncated>", offset
		}
		return fmt.Sprintf("%d", int32(binary.LittleEndian.Uint32(data[offset:]))), offset + 4

	case FieldTypeLongLong:
		if offset+8 > len(data) {
			return "<truncated>", offset
		}
		return fmt.Sprintf("%d", int64(binary.LittleEndian.Uint64(data[offset:]))), offset + 8

	case FieldTypeFloat:
		if offset+4 > len(data) {
			return "<truncated>", offset
		}
		bits := binary.LittleEndian.Uint32(data[offset:])
		return fmt.Sprintf("%g", math.Float32frombits(bits)), offset + 4

	case FieldTypeDouble:
		if offset+8 > len(data) {
			return "<truncated>", offset
		}
		bits := binary.LittleEndian.Uint64(data[offset:])
		return fmt.Sprintf("%g", math.Float64frombits(bits)), offset + 8

	case FieldTypeNull:
		return "NULL", offset

	case FieldTypeDecimal, FieldTypeNewDecimal, FieldTypeVarChar, FieldTypeBit,
		FieldTypeBlob, FieldTypeVarString, FieldTypeString,
		FieldTypeTimestamp, FieldTypeDate, FieldTypeTime,
		FieldTypeDateTime, FieldTypeNewDate:
		str, newOffset := readLenEncString(data, offset)
		return str, newOffset

	default:
		str, newOffset := readLenEncString(data, offset)
		return str, newOffset
	}
}

// readLenEncString reads a MySQL length-encoded string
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
