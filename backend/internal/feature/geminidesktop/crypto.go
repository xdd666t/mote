package geminidesktop

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
)

const (
	containerMagicU32 uint32 = 0xCAFEBA2E
	keystoreMagicU64  uint64 = 0xDEADBEEE
	keyIDCredentials  uint64 = 1
	containerDataFmt  uint64 = 1
)

// --- AccountConfig (preserves all unknown fields verbatim) ---

type AccountConfigEntry struct {
	Alias      string
	HasAlias   bool
	Context    uint64
	HasContext bool
	Unknown    []byte
}

type AccountConfig struct {
	Active    string
	HasActive bool
	Stored    []AccountConfigEntry
	Unknown   []byte
}

func ParseAccountConfig(data []byte) (AccountConfig, error) {
	var cfg AccountConfig
	flds, err := parseProtoFields(data)
	if err != nil {
		return cfg, err
	}
	for _, f := range flds {
		switch {
		case f.Number == 4 && f.Wire == 2:
			s, sErr := f.asString()
			if sErr != nil {
				return cfg, sErr
			}
			cfg.Active = s
			cfg.HasActive = true
		case f.Number == 6 && f.Wire == 2:
			entry, eErr := parseAccountConfigEntry(f.Value)
			if eErr != nil {
				return cfg, eErr
			}
			cfg.Stored = append(cfg.Stored, entry)
		default:
			cfg.Unknown = append(cfg.Unknown, f.Raw...)
		}
	}
	return cfg, nil
}

func parseAccountConfigEntry(data []byte) (AccountConfigEntry, error) {
	var e AccountConfigEntry
	flds, err := parseProtoFields(data)
	if err != nil {
		return e, err
	}
	for _, f := range flds {
		switch {
		case f.Number == 1 && f.Wire == 2:
			s, sErr := f.asString()
			if sErr != nil {
				return e, sErr
			}
			e.Alias = s
			e.HasAlias = true
		case f.Number == 2 && f.Wire == 0:
			if v, ok := f.asUint64(); ok {
				e.Context = v
				e.HasContext = true
			}
		default:
			e.Unknown = append(e.Unknown, f.Raw...)
		}
	}
	return e, nil
}

func (c *AccountConfig) Select(alias string) {
	found := false
	for _, e := range c.Stored {
		if e.HasAlias && e.Alias == alias {
			found = true
			break
		}
	}
	if !found {
		c.Stored = append(c.Stored, AccountConfigEntry{
			Alias:      alias,
			HasAlias:   true,
			Context:    2,
			HasContext: true,
		})
	}
	c.Active = alias
	c.HasActive = true
}

func (c AccountConfig) Encode() []byte {
	out := append([]byte(nil), c.Unknown...)
	if c.HasActive {
		out = appendStringField(out, 4, c.Active)
	}
	for _, e := range c.Stored {
		nested := append([]byte(nil), e.Unknown...)
		if e.HasAlias {
			nested = appendStringField(nested, 1, e.Alias)
		}
		if e.HasContext {
			nested = appendVarintField(nested, 2, e.Context)
		}
		out = appendBytesField(out, 6, nested)
	}
	return out
}

// --- StoredCredentialData ---

type StoredCredentialData struct {
	GaiaID          string
	Email           string
	Scopes          []string
	RefreshToken    string
	IDToken         string
	ProfileName     string
	ProfilePhotoURL string
	HostedDomain    string
	IsFST           *bool
	DeviceBindMode  *uint32
}

func NormalizeScopes(scopes []string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, entry := range scopes {
		for _, tok := range strings.Fields(entry) {
			if tok != "" && !seen[tok] {
				seen[tok] = true
				out = append(out, tok)
			}
		}
	}
	return out
}

func TokenFingerprint(refreshToken string, scopes []string) string {
	var buf []byte
	if refreshToken != "" {
		buf = appendStringField(buf, 4, refreshToken)
	}
	norm := NormalizeScopes(scopes)
	sort.Strings(norm)
	if joined := strings.Join(norm, " "); joined != "" {
		buf = appendStringField(buf, 3, joined)
	}
	buf = appendVarintField(buf, 14, 1)
	sum := sha256.Sum256(buf)
	return hex.EncodeToString(sum[:])
}

func ParseStoredCredentialData(data []byte) (StoredCredentialData, bool, error) {
	var rec StoredCredentialData
	flds, err := parseProtoFields(data)
	if err != nil {
		return rec, false, err
	}
	scopeFieldCount := 0
	for _, f := range flds {
		switch {
		case f.Number == 1 && f.Wire == 2:
			rec.GaiaID, err = f.asString()
		case f.Number == 2 && f.Wire == 2:
			rec.Email, err = f.asString()
		case f.Number == 3 && f.Wire == 2:
			scopeFieldCount++
			var s string
			s, err = f.asString()
			if err == nil && s != "" {
				rec.Scopes = append(rec.Scopes, strings.Fields(s)...)
			}
		case f.Number == 4 && f.Wire == 2:
			rec.RefreshToken, err = f.asString()
		case f.Number == 8 && f.Wire == 2:
			rec.IDToken, err = f.asString()
		case f.Number == 10 && f.Wire == 2:
			rec.ProfileName, err = f.asString()
		case f.Number == 11 && f.Wire == 2:
			rec.ProfilePhotoURL, err = f.asString()
		case f.Number == 13 && f.Wire == 2:
			rec.HostedDomain, err = f.asString()
		case f.Number == 14 && f.Wire == 0:
			if v, ok := f.asUint64(); ok {
				b := v != 0
				rec.IsFST = &b
			}
		case f.Number == 15 && f.Wire == 0:
			if v, ok := f.asUint64(); ok {
				u := uint32(v)
				rec.DeviceBindMode = &u
			}
		}
		if err != nil {
			return rec, false, err
		}
	}
	rec.Scopes = NormalizeScopes(rec.Scopes)
	return rec, scopeFieldCount <= 1, nil
}

func (r StoredCredentialData) Encode() []byte {
	var out []byte
	addStr := func(num uint32, val string) {
		if val != "" {
			out = appendStringField(out, num, val)
		}
	}
	addStr(1, r.GaiaID)
	addStr(2, r.Email)
	addStr(4, r.RefreshToken)
	addStr(8, r.IDToken)
	addStr(10, r.ProfileName)
	addStr(11, r.ProfilePhotoURL)
	addStr(13, r.HostedDomain)
	if joined := strings.Join(NormalizeScopes(r.Scopes), " "); joined != "" {
		out = appendStringField(out, 3, joined)
	}
	if r.IsFST != nil {
		var v uint64
		if *r.IsFST {
			v = 1
		}
		out = appendVarintField(out, 14, v)
	}
	if r.DeviceBindMode != nil {
		out = appendVarintField(out, 15, uint64(*r.DeviceBindMode))
	}
	return out
}

// --- Keystore & AES-256-GCM Auth Container ---

type KeyData struct {
	ID      uint64
	Version uint64
	Payload [32]byte
}

type Keystore struct {
	Keys []KeyData
}

func ParseKeystore(raw []byte) (Keystore, error) {
	candidates := [][]byte{raw}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed != "" {
		if decoded, err := hex.DecodeString(strings.TrimPrefix(trimmed, "0x")); err == nil && len(decoded) > 0 {
			candidates = append(candidates, decoded)
		}
		if decoded, err := base64.StdEncoding.DecodeString(trimmed); err == nil && len(decoded) > 0 {
			candidates = append(candidates, decoded)
		}
	}
	for _, cand := range candidates {
		if ks, err := parseKeystoreBinary(cand); err == nil {
			return ks, nil
		}
	}
	return Keystore{}, errors.New("GEMINI_INVALID_KEYSTORE")
}

func parseKeystoreBinary(data []byte) (Keystore, error) {
	flds, err := parseProtoFields(data)
	if err != nil {
		return Keystore{}, err
	}
	var magic uint64
	var hasMagic bool
	var keys []KeyData
	seenVer := make(map[uint64]bool)
	for _, f := range flds {
		switch {
		case f.Number == 1 && f.Wire == 0:
			if v, ok := f.asUint64(); ok {
				magic, hasMagic = v, true
			}
		case f.Number == 1 && f.Wire == 5 && len(f.Value) == 4:
			magic = uint64(binary.LittleEndian.Uint32(f.Value))
			hasMagic = true
		case f.Number == 2 && f.Wire == 2:
			sub, sErr := parseProtoFields(f.Value)
			if sErr != nil {
				return Keystore{}, sErr
			}
			var id, ver uint64
			var hasID, hasVer bool
			var payload [32]byte
			var hasPayload bool
			for _, sf := range sub {
				switch sf.Number {
				case 1:
					id, hasID = sf.asUint64()
				case 2:
					ver, hasVer = sf.asUint64()
				case 4:
					if sf.Wire == 2 && len(sf.Value) == 32 {
						copy(payload[:], sf.Value)
						hasPayload = true
					}
				}
			}
			if hasID && id == keyIDCredentials {
				if !hasVer || !hasPayload {
					return Keystore{}, errors.New("GEMINI_INVALID_KEYSTORE")
				}
				if seenVer[ver] {
					return Keystore{}, errors.New("GEMINI_DUPLICATE_KEY_VERSION")
				}
				seenVer[ver] = true
				keys = append(keys, KeyData{ID: id, Version: ver, Payload: payload})
			}
		}
	}
	if !hasMagic || magic != keystoreMagicU64 || len(keys) == 0 {
		return Keystore{}, errors.New("GEMINI_INVALID_KEYSTORE")
	}
	return Keystore{Keys: keys}, nil
}

func EncodeKeystoreForTest(keys []KeyData) []byte {
	out := appendVarintField(nil, 1, keystoreMagicU64)
	for _, k := range keys {
		var nested []byte
		nested = appendVarintField(nested, 1, k.ID)
		nested = appendVarintField(nested, 2, k.Version)
		nested = appendBytesField(nested, 4, k.Payload[:])
		out = appendBytesField(out, 2, nested)
	}
	return out
}

func DecryptAuthContainer(data []byte, ks Keystore) (StoredCredentialData, bool, error) {
	if len(data) < 12 {
		return StoredCredentialData{}, false, errors.New("GEMINI_INVALID_AUTH_CONTAINER")
	}
	if binary.LittleEndian.Uint32(data[0:4]) != containerMagicU32 ||
		binary.LittleEndian.Uint32(data[4:8]) != containerMagicU32 {
		return StoredCredentialData{}, false, errors.New("GEMINI_INVALID_AUTH_CONTAINER")
	}
	preambleLen := int(binary.LittleEndian.Uint32(data[8:12]))
	end := 12 + preambleLen
	if preambleLen <= 0 || end > len(data) {
		return StoredCredentialData{}, false, errors.New("GEMINI_INVALID_AUTH_CONTAINER")
	}
	flds, err := parseProtoFields(data[12:end])
	if err != nil {
		return StoredCredentialData{}, false, err
	}
	var keyID, keyVer, dataFmt, ctLen uint64
	var hasID, hasVer, hasFmt, hasCTLen bool
	var nonce [12]byte
	var hasNonce bool
	for _, f := range flds {
		switch {
		case f.Number == 1 && f.Wire == 0:
			keyID, hasID = f.asUint64()
		case f.Number == 2 && f.Wire == 0:
			keyVer, hasVer = f.asUint64()
		case f.Number == 3 && f.Wire == 0:
			dataFmt, hasFmt = f.asUint64()
		case f.Number == 4 && f.Wire == 2 && len(f.Value) == 12:
			copy(nonce[:], f.Value)
			hasNonce = true
		case f.Number == 5 && f.Wire == 0:
			ctLen, hasCTLen = f.asUint64()
		}
	}
	ciphertext := data[end:]
	if !hasID || keyID != keyIDCredentials || !hasVer || !hasFmt || dataFmt != containerDataFmt ||
		!hasNonce || !hasCTLen || ctLen != uint64(len(ciphertext)) || len(ciphertext) < 16 {
		return StoredCredentialData{}, false, errors.New("GEMINI_INVALID_AUTH_PREAMBLE")
	}
	var key *KeyData
	for i := range ks.Keys {
		if ks.Keys[i].ID == keyID && ks.Keys[i].Version == keyVer {
			key = &ks.Keys[i]
			break
		}
	}
	if key == nil {
		return StoredCredentialData{}, false, errors.New("GEMINI_CREDENTIAL_KEY_VERSION_MISSING")
	}
	blk, err := aes.NewCipher(key.Payload[:])
	if err != nil {
		return StoredCredentialData{}, false, err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return StoredCredentialData{}, false, err
	}
	plain, err := gcm.Open(nil, nonce[:], ciphertext, nil)
	if err != nil {
		return StoredCredentialData{}, false, errors.New("GEMINI_AUTH_DECRYPT_FAILED")
	}
	return ParseStoredCredentialData(plain)
}

func EncryptAuthContainer(rec StoredCredentialData, ks Keystore) ([]byte, error) {
	if len(ks.Keys) == 0 {
		return nil, errors.New("GEMINI_CREDENTIAL_KEY_MISSING")
	}
	best := ks.Keys[0]
	for _, k := range ks.Keys[1:] {
		if k.Version > best.Version {
			best = k
		}
	}
	var nonce [12]byte
	if _, err := io.ReadFull(rand.Reader, nonce[:]); err != nil {
		return nil, fmt.Errorf("GEMINI_NONCE_GENERATION_FAILED: %w", err)
	}
	blk, err := aes.NewCipher(best.Payload[:])
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, err
	}
	ciphertext := gcm.Seal(nil, nonce[:], rec.Encode(), nil)
	var preamble []byte
	preamble = appendVarintField(preamble, 1, best.ID)
	preamble = appendVarintField(preamble, 2, best.Version)
	preamble = appendVarintField(preamble, 3, containerDataFmt)
	preamble = appendBytesField(preamble, 4, nonce[:])
	preamble = appendVarintField(preamble, 5, uint64(len(ciphertext)))

	out := make([]byte, 12+len(preamble)+len(ciphertext))
	binary.LittleEndian.PutUint32(out[0:4], containerMagicU32)
	binary.LittleEndian.PutUint32(out[4:8], containerMagicU32)
	binary.LittleEndian.PutUint32(out[8:12], uint32(len(preamble)))
	copy(out[12:12+len(preamble)], preamble)
	copy(out[12+len(preamble):], ciphertext)
	return out, nil
}
