package geminidesktop

import (
	"errors"
	"unicode/utf8"
)

// --- Minimal Zero-Dependency Protobuf Wire Codec ---

type protoField struct {
	Number uint32
	Wire   uint8
	Raw    []byte
	Value  []byte
}

func readVarint(b []byte) (uint64, int, error) {
	var val uint64
	var shift uint
	for i := 0; i < len(b) && i < 10; i++ {
		c := b[i]
		val |= uint64(c&0x7f) << shift
		if c&0x80 == 0 {
			return val, i + 1, nil
		}
		shift += 7
	}
	return 0, 0, errors.New("GEMINI_INVALID_VARINT")
}

func appendVarint(dst []byte, v uint64) []byte {
	for v >= 0x80 {
		dst = append(dst, byte(v)|0x80)
		v >>= 7
	}
	return append(dst, byte(v))
}

func appendVarintField(dst []byte, number uint32, v uint64) []byte {
	dst = appendVarint(dst, uint64(number)<<3)
	return appendVarint(dst, v)
}

func appendBytesField(dst []byte, number uint32, payload []byte) []byte {
	dst = appendVarint(dst, (uint64(number)<<3)|2)
	dst = appendVarint(dst, uint64(len(payload)))
	return append(dst, payload...)
}

func appendStringField(dst []byte, number uint32, s string) []byte {
	return appendBytesField(dst, number, []byte(s))
}

func nextProtoField(b []byte, depth int) (protoField, error) {
	tag, off, err := readVarint(b)
	if err != nil {
		return protoField{}, err
	}
	number := uint32(tag >> 3)
	if number == 0 || number > 0x1fffffff {
		return protoField{}, errors.New("GEMINI_INVALID_PROTO_TAG")
	}
	wire := uint8(tag & 7)
	var start, end int
	switch wire {
	case 0:
		_, n, vErr := readVarint(b[off:])
		if vErr != nil {
			return protoField{}, vErr
		}
		start, end = off, off+n
	case 1:
		if off+8 > len(b) {
			return protoField{}, errors.New("GEMINI_TRUNCATED_PROTO")
		}
		start, end = off, off+8
	case 2:
		l, n, lErr := readVarint(b[off:])
		if lErr != nil || l > uint64(len(b)-(off+n)) {
			return protoField{}, errors.New("GEMINI_TRUNCATED_PROTO")
		}
		start = off + n
		end = start + int(l)
	case 3:
		if depth >= 32 {
			return protoField{}, errors.New("GEMINI_PROTO_TOO_DEEP")
		}
		pos := off
		for {
			if pos >= len(b) {
				return protoField{}, errors.New("GEMINI_TRUNCATED_PROTO")
			}
			nested, nErr := nextProtoField(b[pos:], depth+1)
			if nErr != nil {
				return protoField{}, nErr
			}
			pos += len(nested.Raw)
			if nested.Wire == 4 {
				if nested.Number != number {
					return protoField{}, errors.New("GEMINI_INVALID_PROTO_GROUP")
				}
				break
			}
		}
		start, end = off, pos
	case 4:
		if depth == 0 {
			return protoField{}, errors.New("GEMINI_INVALID_PROTO_GROUP")
		}
		start, end = off, off
	case 5:
		if off+4 > len(b) {
			return protoField{}, errors.New("GEMINI_TRUNCATED_PROTO")
		}
		start, end = off, off+4
	default:
		return protoField{}, errors.New("GEMINI_INVALID_PROTO_WIRE")
	}
	return protoField{
		Number: number,
		Wire:   wire,
		Raw:    b[:end],
		Value:  b[start:end],
	}, nil
}

func parseProtoFields(b []byte) ([]protoField, error) {
	var out []protoField
	pos := 0
	for pos < len(b) {
		f, err := nextProtoField(b[pos:], 0)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
		pos += len(f.Raw)
	}
	return out, nil
}

func (f protoField) asUint64() (uint64, bool) {
	if f.Wire != 0 {
		return 0, false
	}
	v, _, err := readVarint(f.Value)
	return v, err == nil
}

func (f protoField) asString() (string, error) {
	if f.Wire != 2 {
		return "", nil
	}
	if !utf8.Valid(f.Value) {
		return "", errors.New("GEMINI_INVALID_PROTO_STRING")
	}
	return string(f.Value), nil
}
