import { beforeEach, describe, expect, it } from "vitest";
import { clearSmartSniffRules, sniffSmartText } from "@mote/core-foundation";
import {
  analyzeDroppedFiles,
  clearFeatureManifests,
  getDefaultPinnedRouteIds,
  getFileTrayTargets,
  getRegisteredCommandEntries,
  getRegisteredExtraView,
  getRegisteredRoutes,
  registerFeatureManifests,
} from "@mote/core-navigation";
import { DESKTOP_FEATURE_MANIFESTS } from "../featureRegistry";

describe("Desktop FeatureRegistry integration", () => {
  beforeEach(() => {
    clearSmartSniffRules();
    clearFeatureManifests();
    registerFeatureManifests(DESKTOP_FEATURE_MANIFESTS);
  });

  it("registers all workshops, default pins, doc command entries, and floating-card view", () => {
    expect(getDefaultPinnedRouteIds()).toEqual(["aihub", "vision", "doc", "media", "systools", "sysgeek", "engines"]);
    expect(getRegisteredRoutes().map((r) => r.id)).toEqual([
      "aihub",
      "vision",
      "doc",
      "media",
      "systools",
      "sysgeek",
      "engines",
      "toolbox",
      "settings",
    ]);
    expect(getRegisteredCommandEntries().length).toBe(20);
    expect(getRegisteredExtraView("floating-card")).not.toBeNull();
    expect(getRegisteredExtraView("file-unlocker")).not.toBeNull();
  });

  it("aggregates drop suggestions and file tray targets across all registered workshops", () => {
    const res = analyzeDroppedFiles([
      "avatar.png",
      "receipt.jpg",
      "contract-scan.pdf",
      "standup-meeting.m4a",
    ]);
    expect(res.total).toBe(4);
    expect(res.summary).toContain("2 张图片");
    expect(res.summary).toContain("1 份文档");
    expect(res.summary).toContain("1 个音视频");
    const routes = new Set(res.suggestions.map((s) => s.targetRoute));
    expect(routes.has("vision")).toBe(true);
    expect(routes.has("doc")).toBe(true);
    expect(routes.has("media")).toBe(true);
    expect(routes.has("sysgeek")).toBe(true);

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
    expect(trayTargets.some((t) => t.route === "sysgeek" && t.subTab === "files:age")).toBe(true);
  });

  it("evaluates smartSniff rules contributed by media, sysgeek, doc, and vision manifests", () => {
    const mediaHits = sniffSmartText("https://www.bilibili.com/video/BV1xx411c7mD");
    expect(mediaHits[0]?.kind).toBe("url_media");
    expect(mediaHits[0]?.targetRoute).toBe("media");

    const jwt = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiJtb3RlIn0.sig";
    expect(sniffSmartText(jwt)[0]?.kind).toBe("jwt");
    expect(sniffSmartText(`{"ok": true, "n": 3}`)[0]?.kind).toBe("json");
    expect(sniffSmartText("1770000000")[0]?.kind).toBe("timestamp");
    expect(sniffSmartText("0 9 * * 1-5")[0]?.kind).toBe("cron");

    const pathHits = sniffSmartText(`D:\\Clips\\demo.mp4`);
    expect(pathHits[0]?.kind).toBe("path");
    expect(pathHits[0]?.targetRoute).toBe("media");
  });
});
