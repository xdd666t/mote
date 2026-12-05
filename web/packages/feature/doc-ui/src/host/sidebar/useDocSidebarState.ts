import { useCallback, useEffect, useMemo, useState } from "react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { OperationTraceKeys } from "@mote/core-persistence";
import { ALL_TOOL_IDS, type ToolId } from "../../office/business";
import {
  DEFAULT_DOC_SIDEBAR_WIDTH,
  filterDocToolIdsBySpace,
  normalizeDocNavOrder,
  normalizeDocSidebarSpace,
  normalizeDocSidebarWidth,
  type DocSidebarSpaceKey,
} from "./docSidebarConstants";

const NAV_ORDER_STORAGE_KEY = "mote:doc:nav-order:v1";
const NAV_COLLAPSED_STORAGE_KEY = "mote:doc:nav-collapsed:v1";

function readStoredNavOrder(): ToolId[] {
  try {
    const raw = window.localStorage.getItem(NAV_ORDER_STORAGE_KEY);
    return raw ? normalizeDocNavOrder(JSON.parse(raw)) : [...ALL_TOOL_IDS];
  } catch {
    return [...ALL_TOOL_IDS];
  }
}

function readStoredNavCollapsed(): boolean {
  try {
    return window.localStorage.getItem(NAV_COLLAPSED_STORAGE_KEY) === "true";
  } catch {
    return false;
  }
}

export function useDocSidebarState() {
  const env = useAppEnvironment();

  const [sidebarCollapsed, setSidebarCollapsedState] = useState<boolean>(
    () => env.traceManager.get(OperationTraceKeys.docSidebarCollapsed) === "true",
  );
  const [sidebarWidth, setSidebarWidthState] = useState<number>(() => {
    const saved = env.traceManager.get(OperationTraceKeys.docSidebarWidth);
    return saved ? normalizeDocSidebarWidth(saved) : DEFAULT_DOC_SIDEBAR_WIDTH;
  });
  const [sidebarSpace, setSidebarSpaceState] = useState<DocSidebarSpaceKey>(() =>
    normalizeDocSidebarSpace(env.traceManager.get(OperationTraceKeys.docSidebarSpace)),
  );
  const [navCollapsed, setNavCollapsedState] = useState<boolean>(readStoredNavCollapsed);
  const [orderedToolIds, setOrderedToolIdsState] = useState<ToolId[]>(readStoredNavOrder);

  useEffect(() => {
    if (typeof env.traceManager.subscribe !== "function") return;
    return env.traceManager.subscribe(() => {
      const nextCollapsed = env.traceManager.get(OperationTraceKeys.docSidebarCollapsed) === "true";
      const nextWidthRaw = env.traceManager.get(OperationTraceKeys.docSidebarWidth);
      const nextSpace = normalizeDocSidebarSpace(env.traceManager.get(OperationTraceKeys.docSidebarSpace));
      setSidebarCollapsedState((prev) => (prev === nextCollapsed ? prev : nextCollapsed));
      if (nextWidthRaw) {
        const nextWidth = normalizeDocSidebarWidth(nextWidthRaw);
        setSidebarWidthState((prev) => (prev === nextWidth ? prev : nextWidth));
      }
      setSidebarSpaceState((prev) => (prev === nextSpace ? prev : nextSpace));
    });
  }, [env]);

  const setSidebarCollapsed = useCallback(
    (collapsed: boolean) => {
      setSidebarCollapsedState(collapsed);
      env.traceManager.set(OperationTraceKeys.docSidebarCollapsed, collapsed ? "true" : "false");
    },
    [env],
  );

  const toggleSidebarCollapsed = useCallback(() => {
    setSidebarCollapsedState((prev) => {
      const next = !prev;
      env.traceManager.set(OperationTraceKeys.docSidebarCollapsed, next ? "true" : "false");
      return next;
    });
  }, [env]);

  const setSidebarWidth = useCallback(
    (width: number) => {
      const normalized = normalizeDocSidebarWidth(width);
      setSidebarWidthState(normalized);
      env.traceManager.set(OperationTraceKeys.docSidebarWidth, String(normalized));
    },
    [env],
  );

  const setSidebarSpace = useCallback(
    (space: DocSidebarSpaceKey) => {
      const normalized = normalizeDocSidebarSpace(space);
      setSidebarSpaceState(normalized);
      env.traceManager.set(OperationTraceKeys.docSidebarSpace, normalized);
    },
    [env],
  );

  const ensureToolVisibleInSpace = useCallback(
    (toolId: ToolId) => {
      setSidebarSpaceState((prev) => {
        if (prev === "all") return prev;
        if (filterDocToolIdsBySpace(ALL_TOOL_IDS, prev).includes(toolId)) return prev;
        env.traceManager.set(OperationTraceKeys.docSidebarSpace, "all");
        return "all";
      });
    },
    [env],
  );

  const toggleNavCollapsed = useCallback(() => {
    setNavCollapsedState((prev) => {
      const next = !prev;
      try {
        window.localStorage.setItem(NAV_COLLAPSED_STORAGE_KEY, next ? "true" : "false");
      } catch {
        // ignore
      }
      return next;
    });
  }, []);

  const updateNavOrder = useCallback((nextOrder: ToolId[]) => {
    const normalized = normalizeDocNavOrder(nextOrder);
    setOrderedToolIdsState(normalized);
    try {
      window.localStorage.setItem(NAV_ORDER_STORAGE_KEY, JSON.stringify(normalized));
    } catch {
      // ignore
    }
  }, []);

  const resetNavOrder = useCallback(() => {
    const defaults = [...ALL_TOOL_IDS];
    setOrderedToolIdsState(defaults);
    try {
      window.localStorage.setItem(NAV_ORDER_STORAGE_KEY, JSON.stringify(defaults));
    } catch {
      // ignore
    }
  }, []);

  const isCustomNavOrder = useMemo(
    () => orderedToolIds.some((id, idx) => id !== ALL_TOOL_IDS[idx]),
    [orderedToolIds],
  );

  return {
    sidebarCollapsed,
    sidebarWidth,
    sidebarSpace,
    navCollapsed,
    orderedToolIds,
    isCustomNavOrder,
    setSidebarCollapsed,
    toggleSidebarCollapsed,
    setSidebarWidth,
    setSidebarSpace,
    ensureToolVisibleInSpace,
    toggleNavCollapsed,
    updateNavOrder,
    resetNavOrder,
  };
}
