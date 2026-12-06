import type { PlatformDescriptor } from "./types";

export const PINNED_PLATFORMS_EMPTY_SENTINEL = "__empty__";

export function resolveDefaultPinnedPlatforms(catalog: readonly PlatformDescriptor[]): string[] {
  return catalog
    .filter((d) => d.defaultPinned)
    .sort((a, b) => (a.order !== b.order ? a.order - b.order : a.id.localeCompare(b.id)))
    .map((d) => d.id);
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
