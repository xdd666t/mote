package antigravity

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

func pbEncodeVarint(v uint64) []byte {
	var out []byte
	for v >= 0x80 {
		out = append(out, byte((v&0x7F)|0x80))
		v >>= 7
	}
	out = append(out, byte(v))
	return out
}

func pbEncodeLenDelim(fieldNum uint32, data []byte) []byte {
	tag := (uint64(fieldNum) << 3) | 2
	out := pbEncodeVarint(tag)
	out = append(out, pbEncodeVarint(uint64(len(data)))...)
	out = append(out, data...)
	return out
}

func pbEncodeString(fieldNum uint32, value string) []byte {
	return pbEncodeLenDelim(fieldNum, []byte(value))
}

func pbEncodeVarintField(fieldNum uint32, value uint64) []byte {
	tag := (uint64(fieldNum) << 3) | 0
	out := pbEncodeVarint(tag)
	out = append(out, pbEncodeVarint(value)...)
	return out
}

func pbReadVarint(data []byte, offset int) (uint64, int, error) {
	var res uint64
	var shift uint
	pos := offset
	for {
		if pos >= len(data) {
			return 0, pos, errors.New("protobuf varint 数据不完整")
		}
		b := data[pos]
		res |= uint64(b&0x7F) << shift
		pos++
		if b&0x80 == 0 {
			return res, pos, nil
		}
		shift += 7
		if shift > 63 {
			return 0, pos, errors.New("protobuf varint 溢出")
		}
	}
}

func pbSkipField(data []byte, offset int, wireType uint8) (int, error) {
	switch wireType {
	case 0:
		_, next, err := pbReadVarint(data, offset)
		return next, err
	case 1:
		if offset+8 > len(data) {
			return 0, errors.New("protobuf 64-bit 字段越界")
		}
		return offset + 8, nil
	case 2:
		l, contentStart, err := pbReadVarint(data, offset)
		if err != nil {
			return 0, err
		}
		end := contentStart + int(l)
		if end > len(data) || end < contentStart {
			return 0, errors.New("protobuf length-delimited 字段越界")
		}
		return end, nil
	case 5:
		if offset+4 > len(data) {
			return 0, errors.New("protobuf 32-bit 字段越界")
		}
		return offset + 4, nil
	default:
		return 0, fmt.Errorf("未知 protobuf wire_type: %d", wireType)
	}
}

func pbExtractStringField(data []byte, targetField uint32) (string, bool) {
	offset := 0
	for offset < len(data) {
		tag, nextOff, err := pbReadVarint(data, offset)
		if err != nil {
			return "", false
		}
		wireType := uint8(tag & 7)
		fieldNum := uint32(tag >> 3)
		if fieldNum == targetField && wireType == 2 {
			l, start, err := pbReadVarint(data, nextOff)
			if err != nil || start+int(l) > len(data) {
				return "", false
			}
			return string(data[start : start+int(l)]), true
		}
		offset, err = pbSkipField(data, nextOff, wireType)
		if err != nil {
			return "", false
		}
	}
	return "", false
}

// agCreateOAuthInfo 构造 Antigravity state.vscdb 中存储的 OAuthTokenInfo Protobuf 载荷。
func agCreateOAuthInfo(accessToken, refreshToken string, expirySec int64, isGCPTos bool, idToken, email string) []byte {
	lower := strings.ToLower(strings.TrimSpace(email))
	if strings.HasSuffix(lower, "@gmail.com") || strings.HasSuffix(lower, "@googlemail.com") {
		isGCPTos = false
	}
	tsMsg := pbEncodeVarintField(1, uint64(expirySec))
	tsMsg = append(tsMsg, pbEncodeVarintField(2, 0)...)

	var out []byte
	out = append(out, pbEncodeString(1, accessToken)...)
	out = append(out, pbEncodeString(2, "Bearer")...)
	out = append(out, pbEncodeString(3, refreshToken)...)
	out = append(out, pbEncodeLenDelim(4, tsMsg)...)
	if trimmedID := strings.TrimSpace(idToken); trimmedID != "" {
		out = append(out, pbEncodeString(5, trimmedID)...)
	}
	if isGCPTos {
		out = append(out, pbEncodeVarintField(6, 1)...)
	}
	return out
}

func agCreateUnifiedTopicEntry(sentinelKey string, payload []byte) []byte {
	row := pbEncodeString(1, base64.StdEncoding.EncodeToString(payload))
	entry := append(pbEncodeString(1, sentinelKey), pbEncodeLenDelim(2, row)...)
	return pbEncodeLenDelim(1, entry)
}

func agCreateMinimalUserStatusPayload(email string) []byte {
	return append(pbEncodeString(3, email), pbEncodeString(7, email)...)
}

func agCreateStringValuePayload(value string) []byte {
	return pbEncodeString(3, value)
}

func agRemoveUnifiedTopicEntry(data []byte, targetKey string) ([]byte, error) {
	var res []byte
	offset := 0
	for offset < len(data) {
		start := offset
		tag, nextOff, err := pbReadVarint(data, offset)
		if err != nil {
			return nil, err
		}
		wireType := uint8(tag & 7)
		fieldNum := uint32(tag >> 3)
		endOff, err := pbSkipField(data, nextOff, wireType)
		if err != nil {
			return nil, err
		}
		drop := false
		if fieldNum == 1 && wireType == 2 {
			l, cStart, err := pbReadVarint(data, nextOff)
			if err == nil && cStart+int(l) <= len(data) {
				if k, ok := pbExtractStringField(data[cStart:cStart+int(l)], 1); ok && k == targetKey {
					drop = true
				}
			}
		}
		if !drop {
			res = append(res, data[start:endOff]...)
		}
		offset = endOff
	}
	return res, nil
}

// agExtractRefreshTokenFromUnifiedOAuth 从 antigravityUnifiedStateSync.oauthToken 提取 refresh_token。
func agExtractRefreshTokenFromUnifiedOAuth(data []byte) string {
	offset := 0
	for offset < len(data) {
		tag, nextOff, err := pbReadVarint(data, offset)
		if err != nil {
			return ""
		}
		wireType := uint8(tag & 7)
		fieldNum := uint32(tag >> 3)
		if fieldNum == 1 && wireType == 2 {
			l, cStart, err := pbReadVarint(data, nextOff)
			if err != nil || cStart+int(l) > len(data) {
				return ""
			}
			entry := data[cStart : cStart+int(l)]
			if tok := agExtractRefreshFromEntry(entry); tok != "" {
				return tok
			}
		}
		offset, err = pbSkipField(data, nextOff, wireType)
		if err != nil {
			return ""
		}
	}
	return ""
}

func agExtractRefreshFromEntry(entry []byte) string {
	key, ok := pbExtractStringField(entry, 1)
	if !ok || key != "oauthTokenInfoSentinelKey" {
		return ""
	}
	rowStr, ok := pbExtractStringField(entry, 2)
	if !ok {
		return ""
	}
	oauthB64, ok := pbExtractStringField([]byte(rowStr), 1)
	if !ok {
		return ""
	}
	oauthRaw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(oauthB64))
	if err != nil {
		return ""
	}
	refresh, _ := pbExtractStringField(oauthRaw, 3)
	return strings.TrimSpace(refresh)
}
