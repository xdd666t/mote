package platform

import (
	"encoding/hex"
	"strings"
	"unicode/utf8"
)

// decodeMacOSSecurityPassword 解析 macOS `/usr/bin/security find-*-password -w` 的输出：
// 1. 若带 0x/0X 前缀，直接按十六进制解码；
// 2. macOS security 工具在密文含换行、制表或非 ASCII UTF-8 字节时会输出不带 0x 前缀的小写十六进制串，
//    此处严格验证「纯偶数小写十六进制 + 解码后为合法 UTF-8 + 含换行/制表/多字节字符且无非法控制字节」，
//    既完整还原多行 JSON/UTF-8 凭据，又绝不误伤普通 ASCII 十六进制 API Token。
func decodeMacOSSecurityPassword(raw string) []byte {
	trimmed := strings.TrimRight(raw, "\r\n")
	if len(trimmed) > 2 && (strings.HasPrefix(trimmed, "0x") || strings.HasPrefix(trimmed, "0X")) {
		if b, err := hex.DecodeString(trimmed[2:]); err == nil {
			return b
		}
	}
	if len(trimmed) >= 4 && len(trimmed)%2 == 0 && isPureLowerHex(trimmed) {
		if b, err := hex.DecodeString(trimmed); err == nil && looksLikeSecurityEncodedUTF8(b) {
			return b
		}
	}
	return []byte(trimmed)
}

func isPureLowerHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func looksLikeSecurityEncodedUTF8(b []byte) bool {
	if len(b) == 0 || !utf8.Valid(b) {
		return false
	}
	hasReasonToHexEncode := false
	for _, c := range b {
		switch {
		case c == '\n' || c == '\r' || c == '\t':
			hasReasonToHexEncode = true
		case c < 0x20 || c == 0x7f:
			return false
		case c >= 0x80:
			hasReasonToHexEncode = true
		}
	}
	return hasReasonToHexEncode
}

// shouldUseMacOSKeychainHexWrite 判断写入 macOS Keychain 时是否应改用 `-X <hex>`，
// 避免二进制、NUL、换行或非 ASCII 字节经 `-w` 参数截断或触发格式异常。
func shouldUseMacOSKeychainHexWrite(secret []byte) bool {
	for _, c := range secret {
		if c < 0x20 || c >= 0x7f {
			return true
		}
	}
	return false
}
