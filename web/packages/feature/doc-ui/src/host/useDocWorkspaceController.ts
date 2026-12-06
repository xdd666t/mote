import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { MainRouteIds, useMoteNavigation } from "@mote/core-navigation";
import { DOC_ROUTE_ID } from "../manifest";
import "../generated/rpcContract";
import { DocTraceKeys } from "../generated/traceKeys";
import { showMoteToast } from "@mote/core-design-system";
import {
  createOfficeFileFromBytes,
  createOfficeFileFromNativeFile,
  DEFAULT_PINNED_TOOL_IDS,
  doesToolAcceptFile,
  formatRejectedFilesNotice,
  getCompatibleToolsForExtension,
  getToolById,
  isValidToolId,
  normalizeToolIdList,
  normalizeToolPreferencesMap,
  sanitizeToolPrefsPatch,
  type DocEngineAvailability,
  type OfficeFileItem,
  type SmartRouteReason,
  type ToolId,
  type ToolPreferencesMap,
  type WorkflowPreferences,
  type WorkflowRuntimeContextValue,
} from "../office/business";
import { readLocalFileRefToBytes, usePlatform } from "../office/shared/platform";
import { getFileExtension } from "../office/shared/utils";
import { ALL_DOC_IMPORT_EXTENSIONS } from "./sidebar/docSidebarConstants";
import { useDocSidebarState } from "./sidebar/useDocSidebarState";

const MAX_KEEP_ALIVE_SLOTS = 3;
const PREFS_STORAGE_KEY = "mote:doc:tool-prefs:v1";
const PINNED_STORAGE_KEY = "mote:doc:pinned-tools:v1";

const LEGACY_SUBTAB_ALIAS: Record<string, ToolId> = {
  pdf: "pdf-pages",
  "pdf-image": "pdf-to-image",
  "pdf-stamp": "pdf-watermark-stamp",
  "pdf-invoice": "pdf-imposition",
  word: "word-studio",
  excel: "excel-studio",
  ppt: "ppt-studio",
  diff: "doc-diff",
  office_diff: "doc-diff",
  ocr: "doc-ocr",
  convert: "doc-engine-convert",
  "privacy-ocr": "privacy-scrub",
};

export function resolveRelayToolId(subTab?: string, firstExt?: string): ToolId {
  if (subTab) {
    if (isValidToolId(subTab)) return subTab;
    const mapped = LEGACY_SUBTAB_ALIAS[subTab];
    if (mapped) return mapped;
  }
  const ext = (firstExt ?? "").toLowerCase();
  if (ext === "docx") return "word-studio";
  if (ext === "xlsx" || ext === "csv" || ext === "tsv") return "excel-studio";
  if (ext === "pptx") return "ppt-studio";
  if (["png", "jpg", "jpeg", "webp", "bmp"].includes(ext)) return "image-to-pdf";
  return "pdf-pages";
}

export function pushLruKeepAliveSlot(prev: readonly ToolId[], nextId: ToolId): ToolId[] {
  const next = [...prev.filter((id) => id !== nextId), nextId];
  return next.length > MAX_KEEP_ALIVE_SLOTS ? next.slice(-MAX_KEEP_ALIVE_SLOTS) : next;
}

function readStoredToolPrefs(): ToolPreferencesMap {
  try {
    const raw = window.localStorage.getItem(PREFS_STORAGE_KEY);
    return raw ? normalizeToolPreferencesMap(JSON.parse(raw)) : {};
  } catch {
    return {};
  }
}

function readStoredPinnedTools(): ToolId[] {
  try {
    const raw = window.localStorage.getItem(PINNED_STORAGE_KEY);
    if (!raw) return [...DEFAULT_PINNED_TOOL_IDS];
    return normalizeToolIdList(JSON.parse(raw), DEFAULT_PINNED_TOOL_IDS);
  } catch {
    return [...DEFAULT_PINNED_TOOL_IDS];
  }
}

export function useDocWorkspaceController() {
  const env = useAppEnvironment();
  const nav = useMoteNavigation();
  const platform = usePlatform();
  const sidebar = useDocSidebarState();

  const [activeToolId, setActiveToolId] = useState<ToolId>(() => {
    const saved = env.traceManager.get(DocTraceKeys.docActiveTool);
    return isValidToolId(saved) ? saved : "pdf-pages";
  });
  const [lruSlots, setLruSlots] = useState<ToolId[]>(() => [activeToolId]);

  useEffect(() => {
    if (typeof env.traceManager.subscribe !== "function") return;
    return env.traceManager.subscribe(() => {
      const saved = env.traceManager.get(DocTraceKeys.docActiveTool);
      if (isValidToolId(saved)) {
        setActiveToolId((prev) => {
          if (prev === saved) return prev;
          setLruSlots((slots) => pushLruKeepAliveSlot(slots, saved));
          return saved;
        });
      }
    });
  }, [env]);
  const [pinnedToolIds, setPinnedToolIds] = useState<ToolId[]>(readStoredPinnedTools);
  const [toolPrefs, setToolPrefs] = useState<ToolPreferencesMap>(readStoredToolPrefs);
  const [toolInputs, setToolInputs] = useState<Partial<Record<ToolId, OfficeFileItem[]>>>({});
  const [localTrayItems, setLocalTrayItems] = useState<OfficeFileItem[]>([]);
  const [smartRoute, setSmartRoute] = useState<{
    id: number;
    files: OfficeFileItem[];
    reason: SmartRouteReason;
  } | null>(null);
  const [avail, setAvail] = useState<DocEngineAvailability>({
    pdfcpuBuiltin: true,
    paddleOcrReady: false,
    pandocReady: false,
    typstReady: false,
    libreOfficeReady: false,
  });

  const routeSeqRef = useRef(0);
  const loadedGlobalTokensRef = useRef<Set<string>>(new Set());

  useEffect(() => {
    if (nav.activeRoute !== DOC_ROUTE_ID) return;
    let cancelled = false;
    void env.backend
      .call("doc.availability", {})
      .then((res) => {
        if (cancelled) return;
        const r = res as Partial<DocEngineAvailability>;
        setAvail({
          pdfcpuBuiltin: true,
          paddleOcrReady: Boolean(r.paddleOcrReady),
          pandocReady: Boolean(r.pandocReady),
          typstReady: Boolean(r.typstReady),
          libreOfficeReady: Boolean(r.libreOfficeReady),
        });
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [env, nav.activeRoute]);

  useEffect(() => {
    const pendingRefs = nav.fileTray.filter((f) => !loadedGlobalTokensRef.current.has(f.token));
    if (pendingRefs.length === 0) return;
    for (const ref of pendingRefs) loadedGlobalTokensRef.current.add(ref.token);
    void Promise.all(
      pendingRefs.map(async (ref) => {
        try {
          const bytes = await readLocalFileRefToBytes(env, ref);
          return createOfficeFileFromBytes({
            name: ref.name,
            bytes,
            localPath: ref.path,
            sourceLabel: ref.sourceLabel ?? "全局暂存箱",
          });
        } catch {
          return null;
        }
      }),
    ).then((items) => {
      const valid = items.filter((x): x is OfficeFileItem => x !== null);
      if (valid.length > 0) setLocalTrayItems((prev) => [...valid, ...prev].slice(0, 60));
    });
  }, [nav.fileTray, env]);

  const selectTool = useCallback(
    (nextId: ToolId) => {
      setActiveToolId(nextId);
      setLruSlots((prev) => pushLruKeepAliveSlot(prev, nextId));
      sidebar.ensureToolVisibleInSpace(nextId);
      env.traceManager.set(DocTraceKeys.docActiveTool, nextId);
    },
    [env, sidebar.ensureToolVisibleInSpace],
  );

  const sendFilesToTool = useCallback(
    (targetId: ToolId, files: OfficeFileItem[], sourceLabel?: string) => {
      if (files.length > 0) {
        const tagged = sourceLabel ? files.map((f) => ({ ...f, sourceLabel })) : files;
        setToolInputs((prev) => ({ ...prev, [targetId]: [...(prev[targetId] ?? []), ...tagged] }));
      }
      selectTool(targetId);
    },
    [selectTool],
  );

  useEffect(() => {
    const relay = nav.consumeRelay(DOC_ROUTE_ID);
    if (!relay) return;
    const targetTool = resolveRelayToolId(relay.subTab, relay.files[0]?.ext);
    if (relay.files.length === 0) {
      selectTool(targetTool);
      return;
    }
    void Promise.all(
      relay.files.map(async (ref) => {
        const bytes = await readLocalFileRefToBytes(env, ref);
        return createOfficeFileFromBytes({
          name: ref.name,
          bytes,
          localPath: ref.path,
          sourceLabel: relay.sourceLabel ?? "全局投递",
        });
      }),
    )
      .then((items) => sendFilesToTool(targetTool, items, relay.sourceLabel))
      .catch((err) => showMoteToast(err instanceof Error ? err.message : "读取投递文件失败"));
  }, [nav, nav.pendingRelay, env, selectTool, sendFilesToTool]);

  const stageItemsToRefs = useCallback(
    async (files: readonly OfficeFileItem[]) => {
      const refs = await Promise.all(
        files.map(async (item) => {
          if (item.localPath) {
            const regs = await env.backend.registerLocalFiles([item.localPath]);
            return regs[0] ?? null;
          }
          const copy = new ArrayBuffer(item.bytes.byteLength);
          new Uint8Array(copy).set(item.bytes);
          return env.backend.stageFile(new File([copy], item.name, { type: item.mimeType }));
        }),
      );
      return refs.filter((r): r is NonNullable<typeof r> => r !== null);
    },
    [env],
  );

  const addToTray = useCallback(
    (files: OfficeFileItem[], silent = false) => {
      if (files.length === 0) return;
      setLocalTrayItems((prev) => {
        const existing = new Set(prev.map((x) => x.id));
        return [...files.filter((f) => !existing.has(f.id)), ...prev].slice(0, 60);
      });
      void stageItemsToRefs(files)
        .then((valid) => {
          for (const r of valid) loadedGlobalTokensRef.current.add(r.token);
          if (valid.length > 0) nav.addToFileTray(valid, "文档与 Office 工坊");
        })
        .catch(() => {});
      if (!silent) showMoteToast(`已将 ${files.length} 个文件存入暂存箱`);
    },
    [stageItemsToRefs, nav],
  );

  const triggerSmartRoute = useCallback((files: OfficeFileItem[], reason: SmartRouteReason) => {
    if (files.length === 0) return;
    routeSeqRef.current += 1;
    setSmartRoute({ id: routeSeqRef.current, files, reason });
  }, []);

  const updateToolPrefs = useCallback((toolId: ToolId, patch: Record<string, unknown>) => {
    const cleaned = sanitizeToolPrefsPatch(patch);
    if (Object.keys(cleaned).length === 0) return;
    setToolPrefs((prev) => {
      const next: ToolPreferencesMap = { ...prev, [toolId]: { ...(prev[toolId] ?? {}), ...cleaned } };
      try {
        window.localStorage.setItem(PREFS_STORAGE_KEY, JSON.stringify(next));
      } catch {
        // ignore quota errors
      }
      return next;
    });
  }, []);

  const togglePinTool = useCallback((toolId: ToolId) => {
    setPinnedToolIds((prev) => {
      const next = prev.includes(toolId) ? prev.filter((id) => id !== toolId) : [...prev, toolId];
      try {
        window.localStorage.setItem(PINNED_STORAGE_KEY, JSON.stringify(next));
      } catch {
        // ignore
      }
      return next;
    });
  }, []);

  const relayToExternalAge = useCallback(
    (files: OfficeFileItem[]) => {
      if (files.length === 0) return;
      void stageItemsToRefs(files).then((valid) => {
        if (valid.length > 0) {
          nav.relayToWorkshop({
            targetRoute: "sysgeek",
            subTab: "files:age",
            files: valid,
            sourceLabel: "文档与 Office 工坊",
          });
        }
      });
    },
    [stageItemsToRefs, nav],
  );

  useEffect(() => {
    if (nav.activeRoute !== DOC_ROUTE_ID) return;
    const onPaste = (e: ClipboardEvent) => {
      const el = document.activeElement as HTMLElement | null;
      if (el?.tagName === "INPUT" || el?.tagName === "TEXTAREA" || el?.isContentEditable) return;
      const nativeFiles = Array.from(e.clipboardData?.items ?? [])
        .filter((it) => it.kind === "file")
        .map((it) => it.getAsFile())
        .filter((f): f is File => Boolean(f));
      if (nativeFiles.length === 0) return;
      e.preventDefault();
      void Promise.all(nativeFiles.map((f) => createOfficeFileFromNativeFile(f, "local"))).then((officeFiles) => {
        const currentTool = getToolById(activeToolId);
        if (officeFiles.every((f) => doesToolAcceptFile(currentTool, f.name))) {
          sendFilesToTool(activeToolId, officeFiles, "剪贴板粘贴");
          showMoteToast(`已从剪贴板载入 ${officeFiles.length} 个文件`);
        } else {
          triggerSmartRoute(officeFiles, "global-paste");
        }
      });
    };
    window.addEventListener("paste", onPaste);
    return () => window.removeEventListener("paste", onPaste);
  }, [nav.activeRoute, activeToolId, sendFilesToTool, triggerSmartRoute]);

  const activeTool = getToolById(activeToolId);

  const handleDroppedFiles = useCallback(
    async (dropped: readonly File[]) => {
      if (dropped.length === 0) return;
      const accepted: OfficeFileItem[] = [];
      const routable: OfficeFileItem[] = [];
      const unsupported: string[] = [];
      for (const file of dropped) {
        if (doesToolAcceptFile(activeTool, file.name)) {
          accepted.push(await createOfficeFileFromNativeFile(file, "local"));
        } else if (getCompatibleToolsForExtension(getFileExtension(file.name), activeTool.id).length > 0) {
          routable.push(await createOfficeFileFromNativeFile(file, "local"));
        } else {
          unsupported.push(file.name);
        }
      }
      if (accepted.length > 0) sendFilesToTool(activeToolId, accepted, "工作区拖入");
      if (routable.length > 0) triggerSmartRoute(routable, "canvas-drop");
      if (unsupported.length > 0) {
        const label = activeTool.acceptedExtensions.map((ext) => ext.toUpperCase()).join("/");
        showMoteToast(formatRejectedFilesNotice(label, unsupported));
      }
    },
    [activeTool, activeToolId, sendFilesToTool, triggerSmartRoute],
  );

  const handleDropFilesToTool = useCallback(
    async (dropped: readonly File[], targetToolId: ToolId) => {
      if (dropped.length === 0) return;
      const targetTool = getToolById(targetToolId);
      const accepted: OfficeFileItem[] = [];
      const routable: OfficeFileItem[] = [];
      const unsupported: string[] = [];
      for (const file of dropped) {
        if (doesToolAcceptFile(targetTool, file.name)) {
          accepted.push(await createOfficeFileFromNativeFile(file, "local"));
        } else if (getCompatibleToolsForExtension(getFileExtension(file.name), targetTool.id).length > 0) {
          routable.push(await createOfficeFileFromNativeFile(file, "local"));
        } else {
          unsupported.push(file.name);
        }
      }
      if (accepted.length > 0) {
        sendFilesToTool(targetToolId, accepted, "侧栏拖入");
        showMoteToast(`已送入「${targetTool.shortName}」（${accepted.length} 个文件）`);
      }
      if (routable.length > 0) triggerSmartRoute(routable, "wrong-format");
      if (unsupported.length > 0) {
        const label = targetTool.acceptedExtensions.map((ext) => ext.toUpperCase()).join("/");
        showMoteToast(formatRejectedFilesNotice(label, unsupported));
      }
    },
    [sendFilesToTool, triggerSmartRoute],
  );

  const handleImportFromDialog = useCallback(async () => {
    try {
      const picked = await platform.openFileDialog({
        title: "导入本地文档或图片",
        multiple: true,
        binary: true,
        filters: [{ name: "支持的文档与图片", extensions: [...ALL_DOC_IMPORT_EXTENSIONS] }],
      });
      if (!picked || picked.length === 0) return;
      const items: OfficeFileItem[] = [];
      for (const res of picked) {
        const bytes =
          res.bytes ?? (res.content !== undefined ? new TextEncoder().encode(res.content) : null);
        if (!bytes) continue;
        items.push(
          createOfficeFileFromBytes({
            name: res.fileName,
            bytes,
            localPath: res.filePath,
            sourceLabel: "侧栏导入",
          }),
        );
      }
      if (items.length === 0) return;
      const accepted: OfficeFileItem[] = [];
      const routable: OfficeFileItem[] = [];
      const unsupported: string[] = [];
      for (const item of items) {
        if (doesToolAcceptFile(activeTool, item.name)) {
          accepted.push(item);
        } else if (getCompatibleToolsForExtension(item.extension, activeTool.id).length > 0) {
          routable.push(item);
        } else {
          unsupported.push(item.name);
        }
      }
      if (accepted.length > 0) {
        sendFilesToTool(activeToolId, accepted, "侧栏导入");
        showMoteToast(`已导入 ${accepted.length} 个文件到「${activeTool.shortName}」`);
      }
      if (routable.length > 0) triggerSmartRoute(routable, "wrong-format");
      if (unsupported.length > 0) {
        const label = activeTool.acceptedExtensions.map((ext) => ext.toUpperCase()).join("/");
        showMoteToast(formatRejectedFilesNotice(label, unsupported));
      }
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "导入本地文档失败");
    }
  }, [platform, activeTool, activeToolId, sendFilesToTool, triggerSmartRoute]);

  const clearToolInputs = useCallback((id: ToolId) => {
    setToolInputs((prev) => {
      if (!prev[id]?.length) return prev;
      const next = { ...prev };
      delete next[id];
      return next;
    });
  }, []);

  const toolQueueCounts = useMemo(() => {
    const counts: Partial<Record<ToolId, number>> = {};
    for (const [id, list] of Object.entries(toolInputs)) {
      if (list && list.length > 0) counts[id as ToolId] = list.length;
    }
    return counts;
  }, [toolInputs]);

  const workflowPrefs = useMemo<WorkflowPreferences>(
    () => ({ defaultImageDpi: 144, defaultExportNaming: "suffix", autoAddOutputToTray: false, zipMultipleOutputs: true }),
    [],
  );

  const trayFileIds = useMemo(() => new Set(localTrayItems.map((f) => f.id)), [localTrayItems]);

  const baseRuntime = useMemo<WorkflowRuntimeContextValue>(
    () => ({
      workflowPrefs,
      toolPrefs,
      updateToolPrefs,
      trayFileIds,
      onOpenTray: nav.openFileTray,
      onSmartRouteFiles: triggerSmartRoute,
      docAvailability: avail,
      onOpenEngines: (engineId) => nav.navigate(MainRouteIds.engines, { highlightEngineId: engineId }),
      onShowInFolder: (p) => void env.backend.call("host.showInFolder", { path: p }),
      onRelayToExternalAge: relayToExternalAge,
    }),
    [workflowPrefs, toolPrefs, updateToolPrefs, trayFileIds, nav, triggerSmartRoute, avail, env, relayToExternalAge],
  );

  return {
    nav,
    avail,
    sidebar,
    activeToolId,
    activeTool,
    lruSlots,
    pinnedToolIds,
    toolInputs,
    toolQueueCounts,
    localTrayItems,
    smartRoute,
    workflowPrefs,
    baseRuntime,
    selectTool,
    sendFilesToTool,
    clearToolInputs,
    addToTray,
    togglePinTool,
    handleDroppedFiles,
    handleDropFilesToTool,
    handleImportFromDialog,
    dismissSmartRoute: () => setSmartRoute(null),
    pushToast: (text: string) => showMoteToast(text),
  };
}
