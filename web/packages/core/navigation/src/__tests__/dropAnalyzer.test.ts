import { describe, expect, it } from "vitest";
import { analyzeDroppedFiles, MainRouteIds } from "../index";

describe("analyzeDroppedFiles", () => {
  it("routes images, scanned pdfs and audio recordings to exact local workshops", () => {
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
    expect(routes.has(MainRouteIds.vision)).toBe(true);
    expect(routes.has(MainRouteIds.doc)).toBe(true);
    expect(routes.has(MainRouteIds.media)).toBe(true);
    expect(routes.has(MainRouteIds.sysgeek)).toBe(true);
  });
});
