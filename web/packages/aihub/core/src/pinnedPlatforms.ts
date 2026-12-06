import type { AIPlatformId } from "./types";
import { AIHubPlatformIds } from "./store/types";

export const AI_OVERVIEW_ROUTE_ID = "ai-overview";
export const PINNED_ROUTES_EMPTY_SENTINEL = "__empty__";

export const DEFAULT_PINNED_AI_PLATFORMS: readonly AIPlatformId[] = [
  "codex",
  "antigravity",
  "workbuddy",
];

export const DEFAULT_SHELL_PINNED_ROUTES: readonly string[] = [
  AI_OVERVIEW_ROUTE_ID,
  ...DEFAULT_PINNED_AI_PLATFORMS,
  "systools",
];

const AI_PLATFORM_SET = new Set<string>(AIHubPlatformIds);

export function isAIPlatformRouteId(id: string | null | undefined): id is AIPlatformId {
  return typeof id === "string" && AI_PLATFORM_SET.has(id.trim());
}

export function parseRawShellPinnedRoutes(
  raw: string | null | undefined,
  fallback: readonly string[] = DEFAULT_SHELL_PINNED_ROUTES,
): string[] {
  const trimmed = (raw ?? "").trim();
  if (!trimmed) return [...fallback];
  if (trimmed === PINNED_ROUTES_EMPTY_SENTINEL) return [];
  if (trimmed.startsWith("[")) {
    try {
      const parsed = JSON.parse(trimmed);
      if (Array.isArray(parsed)) {
        return Array.from(new Set(parsed.map((v) => String(v).trim()).filter(Boolean)));
      }
    } catch {
      return [...fallback];
    }
  }
  return Array.from(new Set(trimmed.split(",").map((s) => s.trim()).filter(Boolean)));
}

export function serializeRawShellPinnedRoutes(ids: readonly string[]): string {
  const dedup = Array.from(new Set(ids.map((s) => s.trim()).filter(Boolean)));
  return dedup.length === 0 ? PINNED_ROUTES_EMPTY_SENTINEL : dedup.join(",");
}

/**
 * 从主壳 `shell.pinned_routes` 中按侧边栏实际排序提取已固定的 AI 平台列表，
 * 作为主窗侧边栏与任务栏快捷切号浮窗的唯一真相源。
 */
export function derivePinnedAIPlatformsFromTrace(
  rawPinnedRoutes: string | null | undefined,
): AIPlatformId[] {
  const routes = parseRawShellPinnedRoutes(rawPinnedRoutes);
  const out: AIPlatformId[] = [];
  for (const id of routes) {
    if (isAIPlatformRouteId(id) && !out.includes(id)) {
      out.push(id);
    }
  }
  return out;
}

/**
 * 在保留非 AI 工坊（如 ai-overview、systools、无界工坊）顺序的前提下，
 * 切换单个 AI 平台在 `shell.pinned_routes` 中的固定状态。
 */
export function togglePinnedAIPlatformInTrace(
  rawPinnedRoutes: string | null | undefined,
  platform: AIPlatformId,
): string {
  const routes = parseRawShellPinnedRoutes(rawPinnedRoutes);
  if (routes.includes(platform)) {
    return serializeRawShellPinnedRoutes(routes.filter((id) => id !== platform));
  }
  // 将新固定的 AI 平台插入到最后一个已固定 AI 平台之后，或 ai-overview 之后，视觉上保持连续
  let insertAt = -1;
  for (let i = routes.length - 1; i >= 0; i--) {
    if (isAIPlatformRouteId(routes[i]) || routes[i] === AI_OVERVIEW_ROUTE_ID) {
      insertAt = i + 1;
      break;
    }
  }
  const next = [...routes];
  if (insertAt >= 0) {
    next.splice(insertAt, 0, platform);
  } else {
    next.unshift(platform);
  }
  return serializeRawShellPinnedRoutes(next);
}

/**
 * 将全部 7 个 AI 平台按默认顺序补齐固定到 `shell.pinned_routes`（保留已有排序与非 AI 路由）。
 */
export function setAllAIPlatformsPinnedInTrace(
  rawPinnedRoutes: string | null | undefined,
): string {
  let current = serializeRawShellPinnedRoutes(parseRawShellPinnedRoutes(rawPinnedRoutes));
  for (const pid of AIHubPlatformIds) {
    const routes = parseRawShellPinnedRoutes(current);
    if (!routes.includes(pid)) {
      current = togglePinnedAIPlatformInTrace(current, pid);
    }
  }
  return current;
}
