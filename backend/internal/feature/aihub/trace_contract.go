package aihub

import (
	"encoding/json"

	"mote/backend/internal/core/contract"
)

// TraceNamespace 返回 AIHub 工坊自声明的 OperationTrace 默认值与旧版全局筛选器迁移器。
func TraceNamespace() *contract.TraceNamespace {
	return &contract.TraceNamespace{
		Prefix: "aihub",
		Defaults: map[string]string{
			"aihub.active_platform":        "all",
			"aihub.hidden_platforms":       "",
			"aihub.view_mode":              "grid",
			"aihub.tab_filter_all":         "",
			"aihub.tab_filter_codex":       "",
			"aihub.tab_filter_antigravity": "",
			"aihub.tab_filter_workbuddy":   "",
			"aihub.tab_filter_trae":        "",
			"aihub.tab_filter_qoder":       "",
			"aihub.tab_filter_kiro":        "",
			"aihub.tab_filter_cursor":      "",
		},
		Migrate: migrateLegacyAIHubFilters,
	}
}

func migrateLegacyAIHubFilters(raw map[string]string, target map[string]string) {
	legacyKeys := []string{
		"aihub.sort_by",
		"aihub.search_query",
		"aihub.group_filter",
		"aihub.tier_filter",
		"aihub.health_filter",
		"aihub.tag_filter",
	}
	hasLegacy := false
	for _, k := range legacyKeys {
		if _, ok := raw[k]; ok {
			hasLegacy = true
			break
		}
	}
	if !hasLegacy {
		return
	}

	scope := target["aihub.active_platform"]
	switch scope {
	case "all", "codex", "antigravity", "workbuddy", "trae", "qoder", "kiro", "cursor":
	default:
		scope = "all"
	}
	targetKey := "aihub.tab_filter_" + scope
	if target[targetKey] != "" {
		return
	}

	sortBy := raw["aihub.sort_by"]
	if sortBy == "" {
		sortBy = "manual"
	}
	health := raw["aihub.health_filter"]
	if health == "" || (health == "expiring" && scope != "all" && scope != "workbuddy") {
		health = "all"
	}
	payload := struct {
		SortBy       string `json:"sortBy"`
		SearchQuery  string `json:"searchQuery"`
		GroupFilter  string `json:"groupFilter"`
		TierFilter   string `json:"tierFilter"`
		HealthFilter string `json:"healthFilter"`
		TagFilter    string `json:"tagFilter"`
	}{
		SortBy:       sortBy,
		SearchQuery:  raw["aihub.search_query"],
		GroupFilter:  raw["aihub.group_filter"],
		TierFilter:   raw["aihub.tier_filter"],
		HealthFilter: health,
		TagFilter:    raw["aihub.tag_filter"],
	}
	if payload.SortBy == "manual" &&
		payload.SearchQuery == "" &&
		payload.GroupFilter == "" &&
		payload.TierFilter == "" &&
		payload.HealthFilter == "all" &&
		payload.TagFilter == "" {
		return
	}
	if encoded, err := json.Marshal(payload); err == nil {
		target[targetKey] = string(encoded)
	}
}
