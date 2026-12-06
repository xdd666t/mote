import { beforeEach, describe, expect, it } from "vitest";
import { clearSmartSniffRules, sniffSmartText } from "@mote/core-foundation";
import {
  analyzeDroppedFiles,
  clearFeatureManifests,
  getDefaultPinnedRouteIds,
  getFileTrayTargets,
  getRegisteredExtraView,
  getRegisteredRoutes,
  registerFeatureManifests,
  unregisterFeatureManifests,
} from "@mote/core-navigation";
import { buildBoundlessFeatureManifest } from "@mote/feature-boundless-ui";
import { DESKTOP_FEATURE_MANIFESTS } from "../featureRegistry";

describe("Desktop FeatureRegistry integration", () => {
  beforeEach(() => {
    clearSmartSniffRules();
    clearFeatureManifests();
    registerFeatureManifests(DESKTOP_FEATURE_MANIFESTS);
  });

  it("registers split AI sidebar tabs, systools, settings, and extra views (taskbar-popover, platform-usage, file-unlocker)", () => {
    expect(getDefaultPinnedRouteIds()).toEqual([
      "ai-overview",
      "codex",
      "antigravity",
      "workbuddy",
      "systools",
    ]);
    expect(getRegisteredRoutes().map((r) => r.id)).toEqual([
      "ai-overview",
      "codex",
      "antigravity",
      "workbuddy",
      "trae",
      "qoder",
      "kiro",
      "cursor",
      "systools",
      "toolbox",
      "settings",
    ]);
    expect(getRegisteredExtraView("taskbar-popover")).not.toBeNull();
    expect(getRegisteredExtraView("platform-usage")).not.toBeNull();
    expect(getRegisteredExtraView("file-unlocker")).not.toBeNull();
  });

  it("dynamically mounts and cleanly unmounts Boundless workshops with drop/tray/sniff rules", () => {
    const docManifest = buildBoundlessFeatureManifest(
      {
        id: "doc",
        label: "文档与 Office 深度工坊",
        shortLabel: "Office",
        description: "PDF 与 Office 离线处理",
        iconKey: "file-text",
        order: 20,
        defaultPinned: false,
        requiresNativeBackend: false,
        keywords: ["pdf", "docx"],
        entryPath: "/?workshop=doc",
        dropRules: [
          {
            id: "doc-drop",
            matchKinds: ["doc"],
            titleTemplate: "送往文档工坊处理 {count} 份文档",
            subtitle: "Word / PDF / Excel",
            subTab: "auto-doc",
            badge: "文档",
          },
        ],
        fileTrayRules: [
          { matchKinds: ["pdf", "office"], subTab: "auto-doc", label: "文档与 Office 深度工坊" },
        ],
        smartSniffPresets: ["path-doc"],
      },
      { nativeBackend: true, renderPage: () => null },
    );

    const sysgeekManifest = buildBoundlessFeatureManifest(
      {
        id: "sysgeek",
        label: "系统与极客",
        shortLabel: "系统极客",
        description: "开发编解码与极客工具",
        iconKey: "terminal",
        order: 40,
        defaultPinned: false,
        requiresNativeBackend: false,
        keywords: ["jwt", "json"],
        entryPath: "/?workshop=sysgeek",
        smartSniffPresets: ["jwt", "json", "timestamp", "cron"],
      },
      { nativeBackend: true, renderPage: () => null },
    );

    registerFeatureManifests([docManifest, sysgeekManifest]);

    expect(getRegisteredRoutes().map((r) => r.id)).toContain("doc");
    expect(getRegisteredRoutes().map((r) => r.id)).toContain("sysgeek");

    const dropped = analyzeDroppedFiles(["contract-scan.pdf"]);
    expect(dropped.suggestions.some((s) => s.targetRoute === "doc")).toBe(true);

    const trayTargets = getFileTrayTargets([
      {
        token: "f1",
        path: "D:/a.docx",
        name: "a.docx",
        ext: "docx",
        sizeBytes: 1024,
        mimeType: "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
        streamUrl: "",
        addedAt: 1,
      },
    ]);
    expect(trayTargets.some((t) => t.route === "doc" && t.subTab === "word-studio")).toBe(true);

    const jwt = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiJtb3RlIn0.sig";
    expect(sniffSmartText(jwt)[0]?.kind).toBe("jwt");
    expect(sniffSmartText(`{"ok": true, "n": 3}`)[0]?.kind).toBe("json");
    expect(sniffSmartText("1770000000")[0]?.kind).toBe("timestamp");
    expect(sniffSmartText("0 9 * * 1-5")[0]?.kind).toBe("cron");

    unregisterFeatureManifests(["doc", "sysgeek"], { purgePinned: true });

    expect(getRegisteredRoutes().map((r) => r.id)).toEqual([
      "ai-overview",
      "codex",
      "antigravity",
      "workbuddy",
      "trae",
      "qoder",
      "kiro",
      "cursor",
      "systools",
      "toolbox",
      "settings",
    ]);
    expect(sniffSmartText(jwt)).toEqual([]);
  });
});
