import { describe, expect, it } from "vitest";
import { classifyFileExt, sniffSmartText } from "../index";

describe("smartSniff and classifyFileExt", () => {
  it("classifies common desktop extensions accurately", () => {
    expect(classifyFileExt("photo.avif")).toBe("image");
    expect(classifyFileExt("contract.pdf")).toBe("pdf");
    expect(classifyFileExt("report.xlsx")).toBe("office");
    expect(classifyFileExt("demo.mkv")).toBe("video");
    expect(classifyFileExt("meeting.flac")).toBe("audio");
    expect(classifyFileExt("backup.7z")).toBe("archive");
  });

  it("sniffs media URLs, JWTs, JSON, Unix timestamps, Cron, and Windows paths", () => {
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
