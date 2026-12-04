package aihub

import (
	"fmt"
	"strings"
)

type tomlSection struct {
	header string   // "" 表示根段，否则为 "[...]" 原文
	key    string   // 去掉外层 [] 后的小写段名
	lines  []string // 不含 header 的原始行（完整保留注释与缩进）
}

// PatchCodexTOML 非破坏性局部修补 ~/.codex/config.toml：
// 100% 保留用户原有 [projects.*]、[features]、approval_policy、sandbox_mode、注释与其他自定义段，
// 仅定向更新 model、model_provider、[model_providers.custom] 与 Mote 托管的 [mcp_servers.*]。
func PatchCodexTOML(existing, baseURL, model string, mcpServers []MCPServerSpec) string {
	sections := parseTOMLSections(existing)
	if len(sections) == 0 || sections[0].header != "" {
		sections = append([]tomlSection{{header: "", key: "", lines: nil}}, sections...)
	}

	// 1. 根段定向补丁 model 与 model_provider
	root := &sections[0]
	if strings.TrimSpace(model) != "" {
		setTOMLKey(&root.lines, "model", fmt.Sprintf("%q", strings.TrimSpace(model)))
	}
	trimmedBase := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmedBase != "" {
		setTOMLKey(&root.lines, "model_provider", `"custom"`)
	} else {
		// 切回官方默认时移除指向 custom 的 model_provider 键，但绝不动其他根键
		deleteTOMLKeyIfEquals(&root.lines, "model_provider", `"custom"`)
	}

	// 2. 按需更新 [model_providers.custom] 段，不碰用户其他 provider 段
	if trimmedBase != "" {
		sec := ensureTOMLSection(&sections, "[model_providers.custom]", "model_providers.custom")
		setTOMLKey(&sec.lines, "name", `"Custom Provider"`)
		setTOMLKey(&sec.lines, "base_url", fmt.Sprintf("%q", trimmedBase))
		if !hasTOMLKey(sec.lines, "wire_api") {
			setTOMLKey(&sec.lines, "wire_api", `"responses"`)
		}
		if !hasTOMLKey(sec.lines, "env_key") {
			setTOMLKey(&sec.lines, "env_key", `"OPENAI_API_KEY"`)
		}
	}

	// 3. 仅当调用方显式传入 mcpServers 时同步托管的 [mcp_servers.<name>] 段（不删用户手写的其他 MCP）
	if mcpServers != nil {
		for _, srv := range mcpServers {
			if !srv.Enabled || !targetIncluded(srv.Targets, "codex") {
				continue
			}
			secName := sanitizeTOMLKey(srv.Name)
			secKey := "mcp_servers." + strings.ToLower(secName)
			sec := ensureTOMLSection(&sections, fmt.Sprintf("[mcp_servers.%s]", secName), secKey)
			setTOMLKey(&sec.lines, "command", fmt.Sprintf("%q", srv.Command))
			if len(srv.Args) > 0 {
				quoted := make([]string, len(srv.Args))
				for i, a := range srv.Args {
					quoted[i] = fmt.Sprintf("%q", a)
				}
				setTOMLKey(&sec.lines, "args", "["+strings.Join(quoted, ", ")+"]")
			}
		}
	}

	return renderTOMLSections(sections)
}

func parseTOMLSections(raw string) []tomlSection {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	if strings.TrimSpace(normalized) == "" {
		return []tomlSection{{header: "", key: "", lines: []string{"# Managed by Mote AI Switcher (non-destructive patch)"}}}
	}
	rawLines := strings.Split(normalized, "\n")
	// 去掉末尾空行避免渲染时无限叠加换行
	for len(rawLines) > 0 && rawLines[len(rawLines)-1] == "" {
		rawLines = rawLines[:len(rawLines)-1]
	}

	sections := []tomlSection{{header: "", key: "", lines: []string{}}}
	cur := 0
	for _, line := range rawLines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") && !strings.HasPrefix(trimmed, "[[") {
			if end := strings.IndexByte(trimmed, ']'); end > 1 {
				header := trimmed[:end+1]
				key := strings.ToLower(strings.TrimSpace(trimmed[1:end]))
				sections = append(sections, tomlSection{
					header: header,
					key:    key,
					lines:  []string{},
				})
				cur = len(sections) - 1
				continue
			}
		}
		sections[cur].lines = append(sections[cur].lines, line)
	}
	return sections
}

func ensureTOMLSection(sections *[]tomlSection, header, key string) *tomlSection {
	for i := range *sections {
		if (*sections)[i].key == key {
			return &(*sections)[i]
		}
	}
	*sections = append(*sections, tomlSection{header: header, key: key, lines: []string{}})
	return &(*sections)[len(*sections)-1]
}

func hasTOMLKey(lines []string, key string) bool {
	return findTOMLKeyIndex(lines, key) >= 0
}

func findTOMLKeyIndex(lines []string, key string) int {
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		k, _, ok := strings.Cut(trimmed, "=")
		if ok && strings.TrimSpace(k) == key {
			return i
		}
	}
	return -1
}

func setTOMLKey(lines *[]string, key, valueExpr string) {
	newLine := fmt.Sprintf("%s = %s", key, valueExpr)
	if idx := findTOMLKeyIndex(*lines, key); idx >= 0 {
		(*lines)[idx] = newLine
		return
	}
	// 插入在末尾连续空行之前，保持段间空行整洁
	insertAt := len(*lines)
	for insertAt > 0 && strings.TrimSpace((*lines)[insertAt-1]) == "" {
		insertAt--
	}
	*lines = append((*lines)[:insertAt], append([]string{newLine}, (*lines)[insertAt:]...)...)
}

func deleteTOMLKeyIfEquals(lines *[]string, key, wantVal string) {
	idx := findTOMLKeyIndex(*lines, key)
	if idx < 0 {
		return
	}
	_, v, ok := strings.Cut((*lines)[idx], "=")
	if !ok {
		return
	}
	valPart := strings.TrimSpace(strings.SplitN(v, "#", 2)[0])
	if valPart == wantVal {
		*lines = append((*lines)[:idx], (*lines)[idx+1:]...)
	}
}

func renderTOMLSections(sections []tomlSection) string {
	var parts []string
	for _, sec := range sections {
		body := trimTrailingEmptyLines(sec.lines)
		if sec.header == "" {
			if len(body) > 0 {
				parts = append(parts, strings.Join(body, "\n"))
			}
			continue
		}
		chunk := sec.header
		if len(body) > 0 {
			chunk += "\n" + strings.Join(body, "\n")
		}
		parts = append(parts, chunk)
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "\n\n") + "\n"
}

func trimTrailingEmptyLines(lines []string) []string {
	end := len(lines)
	for end > 0 && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	return lines[:end]
}
