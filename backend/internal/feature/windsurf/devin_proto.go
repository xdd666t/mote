package windsurf

import (
	"encoding/binary"
	"errors"
	"unicode/utf8"
)

func encodeProtoVarint(v uint64) []byte {
	var buf [binary.MaxVarintLen64]byte
	n := binary.PutUvarint(buf[:], v)
	return append([]byte(nil), buf[:n]...)
}

// encodeProtoStringField 按 Protobuf wire-type 2 编码单个字符串字段。
func encodeProtoStringField(fieldNum uint32, value string) []byte {
	tag := (uint64(fieldNum) << 3) | 2
	out := make([]byte, 0, len(value)+12)
	out = append(out, encodeProtoVarint(tag)...)
	out = append(out, encodeProtoVarint(uint64(len(value)))...)
	out = append(out, value...)
	return out
}

func skipProtoField(data []byte, offset int, wireType uint8) (int, error) {
	switch wireType {
	case 0:
		_, n := binary.Uvarint(data[offset:])
		if n <= 0 {
			return 0, errors.New("invalid varint")
		}
		return offset + n, nil
	case 1:
		if offset+8 > len(data) {
			return 0, errors.New("truncated fixed64")
		}
		return offset + 8, nil
	case 2:
		l, n := binary.Uvarint(data[offset:])
		if n <= 0 || offset+n+int(l) > len(data) {
			return 0, errors.New("truncated length-delimited")
		}
		return offset + n + int(l), nil
	case 5:
		if offset+4 > len(data) {
			return 0, errors.New("truncated fixed32")
		}
		return offset + 4, nil
	default:
		return 0, errors.New("unsupported wire type")
	}
}

// protoFirstString 从 Protobuf 响应字节流提取指定 fieldNum 的首个 UTF-8 字符串。
func protoFirstString(data []byte, targetField uint32) (string, bool) {
	offset := 0
	for offset < len(data) {
		tag, n := binary.Uvarint(data[offset:])
		if n <= 0 {
			return "", false
		}
		offset += n
		wireType := uint8(tag & 7)
		fieldNum := uint32(tag >> 3)
		if wireType == 2 {
			l, ln := binary.Uvarint(data[offset:])
			if ln <= 0 || offset+ln+int(l) > len(data) {
				return "", false
			}
			start := offset + ln
			end := start + int(l)
			if fieldNum == targetField && utf8.Valid(data[start:end]) {
				return string(data[start:end]), true
			}
			offset = end
		} else {
			next, err := skipProtoField(data, offset, wireType)
			if err != nil {
				return "", false
			}
			offset = next
		}
	}
	return "", false
}

// extractProtoPrefixedString 递归遍历 Protobuf wire-type 2 字段，精确提取以 prefix 开头的 UTF-8 令牌（避免后续 printable-ASCII tag 污染尾部）。
func extractProtoPrefixedString(data []byte, prefix string, depth int) (string, bool) {
	if depth > 6 || len(data) == 0 {
		return "", false
	}
	offset := 0
	for offset < len(data) {
		tag, n := binary.Uvarint(data[offset:])
		if n <= 0 || tag == 0 {
			return "", false
		}
		offset += n
		wireType := uint8(tag & 7)
		if wireType == 2 {
			l, ln := binary.Uvarint(data[offset:])
			if ln <= 0 || offset+ln+int(l) > len(data) {
				return "", false
			}
			start := offset + ln
			end := start + int(l)
			chunk := data[start:end]
			if len(chunk) > len(prefix) && utf8.Valid(chunk) && string(chunk[:len(prefix)]) == prefix {
				return string(chunk), true
			}
			if nested, ok := extractProtoPrefixedString(chunk, prefix, depth+1); ok {
				return nested, true
			}
			offset = end
		} else {
			next, err := skipProtoField(data, offset, wireType)
			if err != nil {
				return "", false
			}
			offset = next
		}
	}
	return "", false
}

func extractASCIIPrefixedToken(raw []byte, prefix string) (string, bool) {
	if tok, ok := extractProtoPrefixedString(raw, prefix, 0); ok {
		return tok, true
	}
	p := []byte(prefix)
	for i := 0; i+len(p) <= len(raw); i++ {
		match := true
		for j := range p {
			if raw[i+j] != p[j] {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		end := i
		for end < len(raw) && raw[end] >= 0x20 && raw[end] < 0x7f {
			end++
		}
		if end > i+len(p) {
			return string(raw[i:end]), true
		}
	}
	return "", false
}
