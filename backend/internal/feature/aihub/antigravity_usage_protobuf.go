package aihub

import (
	"math"
	"net/url"
	"strings"
)

// knownAGModelEnums 映射 Antigravity 会话库 gen_metadata 中已验证的官方模型枚举。
var knownAGModelEnums = map[int64]string{
	342:  "GPT-OSS 120B (Medium)",
	1016: "Gemini 3.1 Pro (High)",
	1026: "Claude Opus 4.6 (Thinking)",
	1035: "Claude Sonnet 4.6 (Thinking)",
	1071: "Gemini 3.6 Flash (High)",
	1132: "Gemini 3.5 Flash (High)",
	1298: "Gemini 3.7 Flash",
	1318: "Gemini 3.8 Flash",
	1319: "Gemini 3.8 Flash (Medium)",
	1320: "Gemini 3.8 Flash",
	1401: "Claude Opus 5.5 (Medium)",
	1402: "Claude Opus 5.5 (High)",
	1417: "Gemini 4 Argon (High)",
	1418: "Gemini 4 Argon (Medium)",
	1419: "Gemini 4 Argon (Low)",
	1427: "Gemini 4 Carbon (High)",
	1437: "Gemini 4 Carbon (Medium)",
	1525: "Gemini 4 Hydrogen (High)",
	1526: "Gemini 4 Hydrogen (Medium)",
	1528: "Gemini 4 Hydrogen (XHigh)",
	1530: "Gemini 4 Hydrogen (High)",
	1532: "Gemini 4 Neon (High)",
	1533: "Gemini 4 Neon (Medium)",
	1535: "Gemini 4 Neon (XHigh)",
	1537: "Orchestrator (Neon)",
	1668: "Orchestrator (Argon)",
	1669: "Gemini 4 Hydrogen (Orchestrator)",
}

type pbFieldVal struct {
	wire   uint8
	varint int64
	bytes  []byte
}

type pbMessage map[uint32][]pbFieldVal

func decodePBMessage(data []byte) pbMessage {
	out := make(pbMessage)
	offset := 0
	for offset < len(data) {
		tag, nextOff, err := pbReadVarint(data, offset)
		if err != nil {
			break
		}
		fieldNum := uint32(tag >> 3)
		wireType := uint8(tag & 7)
		if fieldNum == 0 {
			break
		}
		switch wireType {
		case 0:
			v, after, err := pbReadVarint(data, nextOff)
			if err != nil {
				return out
			}
			out[fieldNum] = append(out[fieldNum], pbFieldVal{wire: 0, varint: int64(v)})
			offset = after
		case 1:
			if nextOff+8 > len(data) {
				return out
			}
			out[fieldNum] = append(out[fieldNum], pbFieldVal{wire: 1, bytes: data[nextOff : nextOff+8]})
			offset = nextOff + 8
		case 2:
			l, start, err := pbReadVarint(data, nextOff)
			if err != nil {
				return out
			}
			end := start + int(l)
			if end < start || end > len(data) {
				return out
			}
			out[fieldNum] = append(out[fieldNum], pbFieldVal{wire: 2, bytes: data[start:end]})
			offset = end
		case 5:
			if nextOff+4 > len(data) {
				return out
			}
			out[fieldNum] = append(out[fieldNum], pbFieldVal{wire: 5, bytes: data[nextOff : nextOff+4]})
			offset = nextOff + 4
		default:
			return out
		}
	}
	return out
}

func (m pbMessage) has(field uint32) bool {
	return len(m[field]) > 0
}

func (m pbMessage) firstInt(field uint32, fallback int64) int64 {
	vals := m[field]
	if len(vals) == 0 || vals[0].wire != 0 {
		return fallback
	}
	return vals[0].varint
}

func (m pbMessage) firstBytes(field uint32) []byte {
	vals := m[field]
	if len(vals) == 0 || vals[0].wire != 2 {
		return nil
	}
	return vals[0].bytes
}

func (m pbMessage) firstString(field uint32) string {
	b := m.firstBytes(field)
	if len(b) == 0 {
		return ""
	}
	return string(b)
}

func (m pbMessage) nested(field uint32) pbMessage {
	b := m.firstBytes(field)
	if len(b) == 0 {
		return nil
	}
	return decodePBMessage(b)
}

func pbTimestampMs(data []byte) (float64, bool) {
	if len(data) == 0 {
		return 0, false
	}
	msg := decodePBMessage(data)
	if !msg.has(1) && !msg.has(2) {
		return 0, false
	}
	secs := msg.firstInt(1, 0)
	nanos := msg.firstInt(2, 0)
	ms := float64(secs)*1000.0 + float64(nanos)/1e6
	if math.IsNaN(ms) || math.IsInf(ms, 0) {
		return 0, false
	}
	return ms, true
}

func pbDurationMs(data []byte) *float64 {
	ms, ok := pbTimestampMs(data)
	if !ok {
		return nil
	}
	return &ms
}

type decodedAGGeneration struct {
	Index              int
	ExecutionID        string
	Error              string
	StepIndices        []int
	ModelName          string
	ModelEnum          int64
	ExecutionModelEnum int64
	Role               string
	InputTokens        int64
	CacheReadTokens    int64
	OutputTokens       int64
	ThinkingTokens     int64
	ResponseTokens     int64
	RequestID          string
	Retries            int
	RetryErrors        []string
	TTFTMs             *float64
	StreamingMs        *float64
}

func decodeAGGeneration(idx int, raw []byte) decodedAGGeneration {
	gen := decodePBMessage(raw)
	chat := gen.nested(1)          // CortexStepGeneratorMetadata.chat_model
	plannerConfig := gen.nested(3) // CascadePlannerConfig
	planExecute := plannerConfig.nested(60)
	usage := chat.nested(4)

	modelEnum := chat.firstInt(3, 0)
	execEnum := planExecute.firstInt(1, 0)

	var stepIndices []int
	for _, v := range gen[2] {
		if v.wire == 0 {
			stepIndices = append(stepIndices, int(v.varint))
			continue
		}
		if v.wire == 2 {
			off := 0
			for off < len(v.bytes) {
				num, next, err := pbReadVarint(v.bytes, off)
				if err != nil {
					break
				}
				stepIndices = append(stepIndices, int(num))
				off = next
			}
		}
	}

	modelName := chat.firstString(21)
	if modelName == "" {
		modelName = chat.firstString(19)
	}
	if modelName == "" && modelEnum > 0 {
		modelName = knownAGModelEnums[modelEnum]
	}

	role := ""
	if execEnum > 0 {
		if modelEnum == execEnum {
			role = "execution"
		} else {
			role = "planner"
		}
	}

	requestID := ""
	for _, entryVal := range chat[20] {
		if entryVal.wire != 2 {
			continue
		}
		entry := decodePBMessage(entryVal.bytes)
		if entry.firstString(1) == "request_id" {
			requestID = entry.firstString(2)
			break
		}
	}

	var retryErrors []string
	for _, errVal := range chat[17] {
		if errVal.wire != 2 {
			continue
		}
		if msg := strings.TrimSpace(decodePBMessage(errVal.bytes).firstString(3)); msg != "" {
			retryErrors = append(retryErrors, msg)
		}
	}

	return decodedAGGeneration{
		Index:              idx,
		ExecutionID:        gen.firstString(4),
		Error:              gen.firstString(5),
		StepIndices:        stepIndices,
		ModelName:          modelName,
		ModelEnum:          modelEnum,
		ExecutionModelEnum: execEnum,
		Role:               role,
		InputTokens:        maxInt64(0, usage.firstInt(2, 0)),
		CacheReadTokens:    maxInt64(0, usage.firstInt(5, 0)),
		OutputTokens:       maxInt64(0, usage.firstInt(3, 0)),
		ThinkingTokens:     maxInt64(0, usage.firstInt(9, 0)),
		ResponseTokens:     maxInt64(0, usage.firstInt(10, 0)),
		RequestID:          requestID,
		Retries:            int(maxInt64(0, chat.firstInt(14, 0))),
		RetryErrors:        retryErrors,
		TTFTMs:             pbDurationMs(chat.firstBytes(11)),
		StreamingMs:        pbDurationMs(chat.firstBytes(12)),
	}
}

func classifyAGCheckpoint(stepPayload []byte, status int, hasStatus, hasPayload bool) bool {
	if !hasPayload {
		return !hasStatus || status == 3 || status == 5
	}
	if len(stepPayload) > 0 {
		payload := decodePBMessage(stepPayload)
		cp := payload.nested(30)
		if len(cp) > 0 {
			return cp.firstString(5) != ""
		}
		if hasStatus && status == 5 {
			return true
		}
		return false
	}
	return hasStatus && status == 5
}

type decodedAGWorkspace struct {
	Name string
	Path string
}

func decodeAGWorkspaceMetadata(raw []byte) *decodedAGWorkspace {
	if len(raw) == 0 {
		return nil
	}
	root := decodePBMessage(raw)
	for _, entry := range root[1] {
		if entry.wire != 2 || len(entry.bytes) == 0 {
			continue
		}
		w := decodePBMessage(entry.bytes)
		uri := w.firstString(1)
		if uri == "" {
			uri = w.firstString(2)
		}
		if parsed := parseAGWorkspaceURI(uri); parsed != nil {
			return parsed
		}
	}
	return nil
}

func parseAGWorkspaceURI(rawURI string) *decodedAGWorkspace {
	raw := strings.TrimSpace(rawURI)
	if raw == "" {
		return nil
	}
	p := raw
	lower := strings.ToLower(p)
	if strings.HasPrefix(lower, "file://") {
		p = p[len("file://"):]
		if strings.HasPrefix(strings.ToLower(p), "localhost/") {
			p = p[len("localhost"):]
		}
	} else if strings.HasPrefix(lower, "vscode-remote://") {
		rest := p[len("vscode-remote://"):]
		if idx := strings.IndexByte(rest, '/'); idx >= 0 {
			p = rest[idx:]
		}
	}
	if decoded, err := url.PathUnescape(p); err == nil {
		p = decoded
	}
	p = strings.ReplaceAll(p, "\\", "/")
	if len(p) >= 3 && p[0] == '/' && ((p[1] >= 'a' && p[1] <= 'z') || (p[1] >= 'A' && p[1] <= 'Z')) && p[2] == ':' {
		p = p[1:]
	}
	if len(p) > 1 {
		p = strings.TrimRight(p, "/")
	}
	if p == "" {
		return nil
	}
	parts := strings.Split(p, "/")
	name := p
	for i := len(parts) - 1; i >= 0; i-- {
		if parts[i] != "" {
			name = parts[i]
			break
		}
	}
	return &decodedAGWorkspace{Name: name, Path: p}
}
