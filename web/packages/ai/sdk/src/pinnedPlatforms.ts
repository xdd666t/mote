import type { PlatformDescriptor } from "./types";

export const AI_OVERVIEW_ROUTE_ID = "ai-overview";
export const PINNED_PLATFORMS_EMPTY_SENTINEL = "__empty__";

export function resolveDefaultPinnedPlatforms(catalog: readonly PlatformDescriptor[]): string[] {
  return catalog
    .filter((d) => d.defaultPinned)
    .sort((a, b) => (a.order !== b.order ? a.order - b.order : a.id.localeCompare(b.id)))
    .map((d) => d.id);
}

export function parseRawShellPinnedRoutes(
  raw: string | null | undefined,
  catalog: readonly PlatformDescriptor[],
): string[] {
  const trimmed = (raw ?? "").trim();
  if (!trimmed) {
    return [AI_OVERVIEW_ROUTE_ID, ...resolveDefaultPinnedPlatforms(catalog)];
  }
  if (trimmed === PINNED_PLATFORMS_EMPTY_SENTINEL) return [];
  if (trimmed.startsWith("[")) {
    try {
      const parsed = JSON.parse(trimmed);
      if (Array.isArray(parsed)) {
        return Array.from(new Set(parsed.map((v) => String(v).trim()).filter(Boolean)));
      }
    } catch {
      return [AI_OVERVIEW_ROUTE_ID, ...resolveDefaultPinnedPlatforms(catalog)];
    }
  }
  return Array.from(new Set(trimmed.split(",").map((s) => s.trim()).filter(Boolean)));
}

export function parsePinnedPlatforms(
  raw: string | null | undefined,
  catalog: readonly PlatformDescriptor[],
): string[] {
  const validIds = new Set(catalog.map((d) => d.id));
  const trimmed = (raw ?? "").trim();
  if (!trimmed) {
    return resolveDefaultPinnedPlatforms(catalog);
  }
  if (trimmed === PINNED_PLATFORMS_EMPTY_SENTINEL) {
    return [];
  }
  let items: string[] = [];
  if (trimmed.startsWith("[")) {
    try {
      const parsed = JSON.parse(trimmed);
      if (Array.isArray(parsed)) items = parsed.map(String);
    } catch {
      return resolveDefaultPinnedPlatforms(catalog);
    }
  } else {
    items = trimmed.split(",");
  }
  const out: string[] = [];
  for (const item of items) {
    const id = item.trim().toLowerCase();
    if (id && validIds.has(id) && !out.includes(id)) {
      out.push(id);
    }
  }
  return out;
}

export function serializePinnedPlatforms(ids: readonly string[]): string {
  const clean = Array.from(new Set(ids.map((s) => s.trim().toLowerCase()).filter(Boolean)));
  return clean.length === 0 ? PINNED_PLATFORMS_EMPTY_SENTINEL : clean.join(",");
}

export function derivePinnedAIPlatformsFromTrace(
  rawPinnedRoutes: string | null | undefined,
  catalog: readonly PlatformDescriptor[],
): string[] {
  const validIds = new Set(catalog.map((d) => d.id));
  const routes = parseRawShellPinnedRoutes(rawPinnedRoutes, catalog);
  const out: string[] = [];
  for (const id of routes) {
    const clean = id.trim().toLowerCase();
    if (validIds.has(clean) && !out.includes(clean)) {
      out.push(clean);
    }
  }
  return out;
}

export function togglePinnedAIPlatformInTrace(
  rawPinnedRoutes: string | null | undefined,
  platformId: string,
  catalog: readonly PlatformDescriptor[],
): string {
  const cleanTarget = platformId.trim().toLowerCase();
  const validIds = new Set(catalog.map((d) => d.id));
  const routes = parseRawShellPinnedRoutes(rawPinnedRoutes, catalog);
  if (routes.includes(cleanTarget)) {
    const next = routes.filter((id) => id !== cleanTarget);
    return next.length === 0 ? PINNED_PLATFORMS_EMPTY_SENTINEL : next.join(",");
  }
  let insertAt = -1;
  for (let i = routes.length - 1; i >= 0; i--) {
    if (validIds.has(routes[i]) || routes[i] === AI_OVERVIEW_ROUTE_ID) {
      insertAt = i + 1;
      break;
    }
  }
  const next = [...routes];
  if (insertAt >= 0) {
    next.splice(insertAt, 0, cleanTarget);
  } else {
    next.unshift(cleanTarget);
  }
  return next.join(",");
}

export function setAllAIPlatformsPinnedInTrace(
  rawPinnedRoutes: string | null | undefined,
  catalog: readonly PlatformDescriptor[],
): string {
  let current = parseRawShellPinnedRoutes(rawPinnedRoutes, catalog).join(",");
  const ordered = [...catalog].sort((a, b) => (a.order !== b.order ? a.order - b.order : a.id.localeCompare(b.id)));
  for (const desc of ordered) {
    const routes = parseRawShellPinnedRoutes(current, catalog);
    if (!routes.includes(desc.id)) {
      current = togglePinnedAIPlatformInTrace(current, desc.id, catalog);
    }
  }
  return current || PINNED_PLATFORMS_EMPTY_SENTINEL;
}
