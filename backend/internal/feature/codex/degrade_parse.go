package codex

import (
	"encoding/json"
	"fmt"
	"strings"

	"mote/backend/internal/core/logging"
)

func truncateDegradeRunes(s string, maxRunes int) string {
	clean := strings.TrimSpace(s)
	runes := []rune(clean)
	if len(runes) <= maxRunes {
		return clean
	}
	return string(runes[:maxRunes]) + "..."
}

func redactDegradeError(creds Credentials, raw string) string {
	safe := logging.RedactSecrets(raw)
	for _, secret := range []string{creds.AccessToken, creds.IDToken, creds.RefreshToken, creds.APIKey} {
		if s := strings.TrimSpace(secret); len(s) >= 8 {
			safe = strings.ReplaceAll(safe, s, "[REDACTED]")
		}
	}
	return truncateDegradeRunes(safe, 800)
}

// extractDegradeHTML 严格提取完整闭合的 HTML 或 SVG 文档；永不修补截断或未闭合标签。
func extractDegradeHTML(reply string) string {
	var fence bool
	var eligible bool
	var block strings.Builder
	for _, rawLine := range strings.Split(strings.ReplaceAll(reply, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(rawLine)
		if strings.HasPrefix(trimmed, "```") {
			if fence {
				if eligible {
					if doc := extractHTMLOrSVGDocument(strings.TrimSpace(block.String())); doc != "" {
						return doc
					}
				}
				fence = false
				eligible = false
				block.Reset()
			} else {
				lang := strings.ToLower(strings.TrimSpace(strings.TrimLeft(trimmed, "`")))
				eligible = lang == "html" || lang == "svg" || lang == "xml" || lang == ""
				fence = true
			}
		} else if fence {
			block.WriteString(rawLine)
			block.WriteByte('\n')
		}
	}
	// 未闭合代码块视为截断，拒绝当成完整作品渲染。
	if fence {
		return ""
	}
	return extractHTMLOrSVGDocument(strings.TrimSpace(reply))
}

func hasHTMLTagBoundary(suffix string) bool {
	if suffix == "" {
		return false
	}
	ch := suffix[0]
	return ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' || ch == '>'
}

func extractHTMLOrSVGDocument(text string) string {
	if text == "" {
		return ""
	}
	lower := strings.ToLower(text)
	if idx := strings.Index(lower, "<html"); idx >= 0 && hasHTMLTagBoundary(lower[idx+5:]) {
		if end := strings.LastIndex(lower, "</html>"); end > idx {
			start := idx
			if docIdx := strings.LastIndex(lower[:idx], "<!doctype html"); docIdx >= 0 {
				start = docIdx
			}
			return text[start : end+7]
		}
		return ""
	}
	if idx := strings.Index(lower, "<svg"); idx >= 0 && hasHTMLTagBoundary(lower[idx+4:]) {
		if end := strings.LastIndex(lower, "</svg>"); end > idx {
			return text[idx : end+6]
		}
	}
	return ""
}

// parseDegradeCLIJSONL 从 codex exec --json 的 JSONL 标准输出中提取回复文本、响应模型与 Token 用量。
func parseDegradeCLIJSONL(stdout []byte) (reply string, responseModel string, usage *DegradeTokenUsage) {
	lines := strings.Split(strings.ReplaceAll(string(stdout), "\r\n", "\n"), "\n")
	var msgParts []string
	var total DegradeTokenUsage
	hasUsage := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || !strings.HasPrefix(trimmed, "{") {
			continue
		}
		var ev map[string]any
		if json.Unmarshal([]byte(trimmed), &ev) != nil {
			continue
		}
		if m := firstJSONString(ev, "model", "response_model", "responseModel"); m != "" {
			responseModel = m
		}
		if uMap, ok := ev["usage"].(map[string]any); ok {
			if addUsageTuple(&total, uMap) {
				hasUsage = true
			}
		}
		if item, ok := ev["item"].(map[string]any); ok {
			itemType, _ := item["type"].(string)
			if itemType == "agent_message" || itemType == "message" {
				if txt := extractCLIItemText(item); txt != "" {
					msgParts = append(msgParts, txt)
				}
			}
		}
		if respObj, ok := ev["response"].(map[string]any); ok {
			if m := firstJSONString(respObj, "model"); m != "" {
				responseModel = m
			}
			if uMap, ok := respObj["usage"].(map[string]any); ok {
				if addUsageTuple(&total, uMap) {
					hasUsage = true
				}
			}
		}
	}

	if hasUsage {
		if total.TotalTokens == 0 {
			total.TotalTokens = total.InputTokens + total.OutputTokens
		}
		usage = &total
	}
	reply = strings.TrimSpace(strings.Join(msgParts, "\n"))
	return reply, responseModel, usage
}

func extractCLIItemText(item map[string]any) string {
	if t := firstJSONString(item, "text", "output_text"); t != "" {
		return t
	}
	if rawList, ok := item["content"].([]any); ok {
		var parts []string
		for _, raw := range rawList {
			part, _ := raw.(map[string]any)
			if part == nil {
				continue
			}
			if txt := firstJSONString(part, "text"); txt != "" {
				parts = append(parts, txt)
			}
		}
		return strings.TrimSpace(strings.Join(parts, "\n"))
	}
	return ""
}

func firstJSONString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func jsonInt64Val(m map[string]any, keys ...string) int64 {
	for _, k := range keys {
		switch v := m[k].(type) {
		case float64:
			if v > 0 {
				return int64(v)
			}
		case int64:
			if v > 0 {
				return v
			}
		}
	}
	return 0
}

func addUsageTuple(dst *DegradeTokenUsage, u map[string]any) bool {
	in := jsonInt64Val(u, "input_tokens", "inputTokens")
	cached := jsonInt64Val(u, "cached_input_tokens", "cachedInputTokens")
	out := jsonInt64Val(u, "output_tokens", "outputTokens")
	tot := jsonInt64Val(u, "total_tokens", "totalTokens")
	if in == 0 && cached == 0 && out == 0 && tot == 0 {
		return false
	}
	dst.InputTokens += in
	dst.CachedInputTokens += cached
	dst.OutputTokens += out
	dst.TotalTokens += tot
	return true
}

func mergeTokenUsage(dst, src *DegradeTokenUsage) *DegradeTokenUsage {
	if src == nil {
		return dst
	}
	if dst == nil {
		cp := *src
		return &cp
	}
	dst.InputTokens += src.InputTokens
	dst.CachedInputTokens += src.CachedInputTokens
	dst.OutputTokens += src.OutputTokens
	dst.TotalTokens += src.TotalTokens
	return dst
}

func sameDegradeQuotaWindow(before, after *Quota) bool {
	if before == nil || after == nil {
		return false
	}
	if before.HourlyWindowMinutes > 0 && after.HourlyWindowMinutes > 0 &&
		before.HourlyWindowMinutes != after.HourlyWindowMinutes {
		return false
	}
	if before.HourlyResetAt > 0 && after.HourlyResetAt > 0 {
		return after.HourlyResetAt+60_000 >= before.HourlyResetAt
	}
	return true
}

func buildDegradeQuotaSnapshot(before, after *Quota) *DegradeQuotaSnapshot {
	if before == nil && after == nil {
		return nil
	}
	snap := &DegradeQuotaSnapshot{}
	if before != nil && before.HourlyPresent {
		v := before.HourlyPercentage
		snap.BeforeRemainingPercent = &v
		snap.WindowMinutes = before.HourlyWindowMinutes
		snap.ResetAt = before.HourlyResetAt
	}
	if after != nil && after.HourlyPresent {
		v := after.HourlyPercentage
		snap.RemainingPercent = &v
		if after.HourlyWindowMinutes > 0 {
			snap.WindowMinutes = after.HourlyWindowMinutes
		}
		if after.HourlyResetAt > 0 {
			snap.ResetAt = after.HourlyResetAt
		}
	}
	if snap.BeforeRemainingPercent != nil && snap.RemainingPercent != nil && sameDegradeQuotaWindow(before, after) {
		consumed := float64(*snap.BeforeRemainingPercent - *snap.RemainingPercent)
		if consumed >= 0 {
			snap.ConsumedPercent = &consumed
		}
	}
	return snap
}

func extractCLIEventErrorText(ev map[string]any) string {
	if msg := firstJSONString(ev, "message"); msg != "" {
		return msg
	}
	if errObj, ok := ev["error"].(map[string]any); ok {
		if msg := firstJSONString(errObj, "message", "detail"); msg != "" {
			return msg
		}
	}
	if errStr, ok := ev["error"].(string); ok && strings.TrimSpace(errStr) != "" {
		return strings.TrimSpace(errStr)
	}
	if item, ok := ev["item"].(map[string]any); ok {
		if itemType, _ := item["type"].(string); itemType == "error" {
			return extractCLIItemText(item)
		}
	}
	return ""
}

func lastMeaningfulStderrLine(stderr []byte) string {
	lines := strings.Split(strings.ReplaceAll(string(stderr), "\r\n", "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		// 跳过临时 CODEX_HOME 下 helper alias 提示，保留真实连接/执行诊断。
		if strings.Contains(line, "Refusing to create helper binaries") ||
			strings.HasPrefix(line, "At line:") ||
			strings.HasPrefix(line, "+ ") ||
			strings.HasPrefix(line, "+CategoryInfo") ||
			strings.HasPrefix(line, "+FullyQualifiedErrorId") {
			continue
		}
		return truncateDegradeRunes(line, 240)
	}
	return ""
}

// summarizeDegradeCLITimeout 对齐 Cockpit 阶段化诊断格式：从超时前已捕获的 JSONL/stderr 提取最后阶段与错误摘要。
func summarizeDegradeCLITimeout(stdout, stderr []byte, isIdle bool) string {
	header := "官方 Codex CLI 沙盒执行超时"
	if isIdle {
		header = "官方 Codex CLI 沙盒空闲无输出超时"
	}

	var lastEvent string
	var lastErr string
	for _, line := range strings.Split(strings.ReplaceAll(string(stdout), "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || !strings.HasPrefix(trimmed, "{") {
			continue
		}
		var ev map[string]any
		if json.Unmarshal([]byte(trimmed), &ev) != nil {
			continue
		}
		evType := firstJSONString(ev, "type")
		if evType != "" {
			if evType == "item.completed" {
				if item, ok := ev["item"].(map[string]any); ok {
					if itemType := firstJSONString(item, "type"); itemType != "" {
						evType = evType + ":" + itemType
					}
				}
			}
			lastEvent = evType
		}
		if errTxt := extractCLIEventErrorText(ev); errTxt != "" {
			lastErr = truncateDegradeRunes(errTxt, 240)
		}
	}

	receivedBytes := len(stdout) + len(stderr)
	stderrLine := lastMeaningfulStderrLine(stderr)
	switch {
	case lastErr != "":
		stage := lastEvent
		if stage == "" {
			stage = "error"
		}
		return fmt.Sprintf("%s（阶段=%s; 最后状态=%s; 已接收=%dB）", header, stage, lastErr, receivedBytes)
	case lastEvent == "turn.started":
		return fmt.Sprintf("%s（阶段=模型思考或生成中(turn.started); 已接收=%dB）", header, receivedBytes)
	case lastEvent != "":
		return fmt.Sprintf("%s（阶段=%s; 已接收=%dB）", header, lastEvent, receivedBytes)
	case stderrLine != "":
		return fmt.Sprintf("%s（阶段=启动/连接; stderr=%s; 已接收=%dB）", header, stderrLine, receivedBytes)
	default:
		return fmt.Sprintf("%s（阶段=等待响应; 已接收=%dB，请检查网络代理或账号授权）", header, receivedBytes)
	}
}
