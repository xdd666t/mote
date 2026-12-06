import { registerTraceMigration } from "@mote/core-persistence";
import { AIHubTraceKeys } from "./generated/traceKeys";

/**
 * 将历史全局 AIHub 筛选轨迹键（aihub.sort_by 等）平滑迁移至当前激活平台 Tab 的独立筛选槽位。
 */
export function migrateLegacyAIHubFilters(
  raw: Readonly<Record<string, string>>,
  values: Record<string, string>,
): void {
  const scopeRaw = values[AIHubTraceKeys.aihubActivePlatform];
  const scope =
    scopeRaw === "all" ||
    scopeRaw === "codex" ||
    scopeRaw === "antigravity" ||
    scopeRaw === "workbuddy" ||
    scopeRaw === "trae" ||
    scopeRaw === "qoder" ||
    scopeRaw === "kiro" ||
    scopeRaw === "cursor"
      ? scopeRaw
      : "all";
  const targetKey = `aihub.tab_filter_${scope}`;
  if (values[targetKey]) return;

  const sortBy = typeof raw["aihub.sort_by"] === "string" && raw["aihub.sort_by"] ? raw["aihub.sort_by"] : "manual";
  const searchQuery = typeof raw["aihub.search_query"] === "string" ? raw["aihub.search_query"] : "";
  const groupFilter = typeof raw["aihub.group_filter"] === "string" ? raw["aihub.group_filter"] : "";
  const tierFilter = typeof raw["aihub.tier_filter"] === "string" ? raw["aihub.tier_filter"] : "";
  const rawHealth =
    typeof raw["aihub.health_filter"] === "string" && raw["aihub.health_filter"] ? raw["aihub.health_filter"] : "all";
  const healthFilter = rawHealth === "expiring" && scope !== "all" && scope !== "workbuddy" ? "all" : rawHealth;
  const tagFilter = typeof raw["aihub.tag_filter"] === "string" ? raw["aihub.tag_filter"] : "";

  if (
    sortBy === "manual" &&
    searchQuery === "" &&
    groupFilter === "" &&
    tierFilter === "" &&
    healthFilter === "all" &&
    tagFilter === ""
  ) {
    return;
  }
  values[targetKey] = JSON.stringify({
    sortBy,
    searchQuery,
    groupFilter,
    tierFilter,
    healthFilter,
    tagFilter,
  });
}

registerTraceMigration("aihub", migrateLegacyAIHubFilters);
