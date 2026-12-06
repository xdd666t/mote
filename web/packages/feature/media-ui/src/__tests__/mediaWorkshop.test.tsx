import React from "react";
import "@testing-library/jest-dom/vitest";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { LocalFileRef } from "@mote/core-foundation";
import { MediaTraceDefaults } from "../generated/traceKeys";

const mockTraceStore = new Map<string, string>();
const mockBackendCall = vi.fn();
const mockRegisterLocalFiles = vi.fn();
const mockSubscribers = new Map<string, Set<(payload: unknown) => void>>();
const mockNavigate = vi.fn();
const mockOpenJobDrawer = vi.fn();
const mockAddToFileTray = vi.fn();
const mockConsumeRelay = vi.fn();
const mockToast = vi.fn();

vi.mock("@mote/app-desktop-ipc", () => ({
  useAppEnvironment: () => ({
    backend: {
      call: mockBackendCall,
      registerLocalFiles: mockRegisterLocalFiles,
      resolveStreamUrl: (ref: LocalFileRef) => ref.streamUrl || `http://127.0.0.1:18180/api/local-file/${ref.token}`,
      subscribe: (topic: string, fn: (payload: unknown) => void) => {
        if (!mockSubscribers.has(topic)) mockSubscribers.set(topic, new Set());
        mockSubscribers.get(topic)!.add(fn);
        return () => mockSubscribers.get(topic)?.delete(fn);
      },
    },
  }),
  useTraceState: <T,>(key: string, normalize: (raw: string) => T) => {
    const [val, setVal] = React.useState<T>(() =>
      normalize(mockTraceStore.get(key) ?? (MediaTraceDefaults as Record<string, string>)[key] ?? ""),
    );
    const update = (next: T) => {
      mockTraceStore.set(key, String(next));
      setVal(next);
    };
    return [val, update] as const;
  },
  useTraceString: (key: string) => {
    const [val, setVal] = React.useState<string>(() =>
      mockTraceStore.get(key) ?? (MediaTraceDefaults as Record<string, string>)[key] ?? "",
    );
    const update = (next: string) => {
      mockTraceStore.set(key, next);
      setVal(next);
    };
    return [val, update] as const;
  },
  useTraceBool: (key: string) => {
    const [val, setVal] = React.useState<boolean>(
      () => (mockTraceStore.get(key) ?? (MediaTraceDefaults as Record<string, string>)[key]) === "true",
    );
    const update = (next: boolean) => {
      mockTraceStore.set(key, String(next));
      setVal(next);
    };
    return [val, update] as const;
  },
  useTraceNumber: (key: string, min?: number, max?: number) => {
    const initRaw = Number(mockTraceStore.get(key) ?? (MediaTraceDefaults as Record<string, string>)[key] ?? "0");
    const [val, setVal] = React.useState<number>(() => initRaw);
    const update = (next: number) => {
      const clamped = Math.min(max ?? Infinity, Math.max(min ?? -Infinity, next));
      mockTraceStore.set(key, String(clamped));
      setVal(clamped);
    };
    return [val, update] as const;
  },
}));

vi.mock("@mote/core-navigation", () => ({
  MainRouteIds: { engines: "engines", media: "media" },
  useMoteNavigation: () => ({
    navigate: mockNavigate,
    openJobDrawer: mockOpenJobDrawer,
    addToFileTray: mockAddToFileTray,
    consumeRelay: mockConsumeRelay,
    relayToWorkshop: vi.fn(),
    pendingRelay: null,
  }),
}));

vi.mock("@mote/core-design-system", async () => {
  const actual = await vi.importActual<typeof import("@mote/core-design-system")>("@mote/core-design-system");
  return {
    ...actual,
    showMoteToast: (...args: unknown[]) => mockToast(...args),
  };
});

import { MediaPage } from "../MediaPage";
import { formatMediaDuration, formatPreciseTime, isAudioOnlyExt } from "../mediaTypes";

function makeRef(name: string, token = `tok-${name}`, path = `D:\\videos\\${name}`): LocalFileRef {
  return {
    token,
    name,
    path,
    ext: name.includes(".") ? name.slice(name.lastIndexOf(".") + 1) : "",
    mimeType: name.endsWith(".mp3") ? "audio/mpeg" : "video/mp4",
    sizeBytes: 2_500_000,
    streamUrl: `http://127.0.0.1:18180/api/local-file/${token}`,
    addedAt: Date.now(),
  };
}

function emitBackendEvent(topic: string, payload: unknown) {
  mockSubscribers.get(topic)?.forEach((fn) => fn(payload));
}

describe("MediaPage & 音视频工坊核心流程", () => {
  beforeEach(() => {
    mockTraceStore.clear();
    mockBackendCall.mockReset();
    mockRegisterLocalFiles.mockReset();
    mockSubscribers.clear();
    mockNavigate.mockReset();
    mockOpenJobDrawer.mockReset();
    mockAddToFileTray.mockReset();
    mockConsumeRelay.mockReset();
    mockToast.mockReset();

    mockConsumeRelay.mockReturnValue(null);
    mockBackendCall.mockImplementation(async (method: string) => {
      if (method === "media.availability") {
        return {
          ffmpegReady: true,
          ffmpegPath: "C:\\ffmpeg\\ffmpeg.exe",
          ffprobePath: "C:\\ffmpeg\\ffprobe.exe",
          hwEncoders: [],
          ytdlpReady: true,
          ytdlpPath: "C:\\yt-dlp\\yt-dlp.exe",
          sherpaReady: true,
          sherpaPath: "C:\\sherpa\\sherpa-onnx-offline.exe",
          senseVoiceReady: true,
          senseVoiceDir: "C:\\sherpa\\models",
          sileroVadReady: false,
          sileroVadPath: "",
        };
      }
      if (method === "media.probe") {
        return {
          path: "D:\\videos\\clip.mp4",
          fileName: "clip.mp4",
          formatName: "mov,mp4",
          durationSec: 40,
          sizeBytes: 2_500_000,
          bitrateKbps: 1800,
          width: 1920,
          height: 1080,
          fps: 30,
          videoCodec: "h264",
          audioCodec: "aac",
          sampleRate: 48000,
          channels: 2,
          audioTracks: [{ index: 1, type: "audio", codec: "aac", language: "zh", title: "" }],
          subtitleTracks: [],
        };
      }
      if (method === "media.extractTimeline") {
        return { path: "D:\\videos\\clip.mp4", durationSec: 40, frames: [], waveform: [0.2, 0.8, 0.5] };
      }
      return {};
    });
  });

  afterEach(() => {
    cleanup();
  });

  it("格式化辅助函数与纯音频扩展名识别准确", () => {
    expect(formatMediaDuration(0)).toBe("00:00");
    expect(formatMediaDuration(3665)).toBe("1:01:05");
    expect(formatPreciseTime(12.34)).toBe("00:12.3");
    expect(isAudioOnlyExt("song.MP3")).toBe(true);
    expect(isAudioOnlyExt("demo.mp4")).toBe(false);
  });

  it("纯音频转码预设隐藏视频参数并展示音频码率与提交 audioBitrate", async () => {
    const clip = makeRef("clip.mp4");
    mockConsumeRelay.mockReturnValueOnce({ files: [clip], subTab: "ffmpeg" });

    render(<MediaPage />);
    await waitFor(() => expect(mockBackendCall).toHaveBeenCalledWith("media.probe", { path: clip.path }));

    fireEvent.click(screen.getByText("GPU 压制"));
    const presetSelect = screen.getByLabelText("封装与编码预设") as HTMLSelectElement;
    fireEvent.change(presetSelect, { target: { value: "mp3" } });

    expect(screen.getByLabelText("音频码率")).toBeInTheDocument();
    expect(screen.queryByText("剥离音轨（静音输出）")).not.toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("音频码率"), { target: { value: "320" } });
    fireEvent.click(screen.getByRole("button", { name: /开始压制/ }));

    await waitFor(() =>
      expect(mockBackendCall).toHaveBeenCalledWith(
        "media.transcode",
        expect.objectContaining({
          preset: "mp3",
          audioBitrate: 320,
          muteAudio: false,
          scaleHeight: 0,
        }),
      ),
    );
  });

  it("yt-dlp 选中纯音频流时传递 formatHasVideo=false 且改 URL 自动清除旧流 ID", async () => {
    mockTraceStore.set("media.active_tab", "ytdlp");
    mockBackendCall.mockImplementation(async (method: string) => {
      if (method === "media.availability") {
        return {
          ffmpegReady: true,
          hwEncoders: [],
          ytdlpReady: true,
          sherpaReady: false,
          senseVoiceReady: false,
        };
      }
      if (method === "media.probeYTDLP") {
        return {
          url: "https://example.com/video-1",
          title: "示例视频",
          uploader: "测试UP",
          durationSec: 120,
          thumbnail: "https://example.com/t.jpg",
          webpageUrl: "https://example.com/video-1",
          isPlaylist: false,
          formats: [
            { formatId: "137", ext: "mp4", resolution: "1080p", height: 1080, fps: 60, vcodec: "avc1", acodec: "none", filesizeBytes: 10000000, tbr: 3200, note: "", hasVideo: true, hasAudio: false },
            { formatId: "140", ext: "m4a", resolution: "纯音频", height: 0, fps: 0, vcodec: "none", acodec: "mp4a", filesizeBytes: 2000000, tbr: 128, note: "", hasVideo: false, hasAudio: true },
          ],
          subtitles: ["zh"],
          playlistEntries: [],
        };
      }
      return {};
    });

    render(<MediaPage />);
    const probeBtn = screen.getByRole("button", { name: /探测格式列表/ });
    await waitFor(() => expect(probeBtn).not.toBeDisabled());
    const input = screen.getByPlaceholderText(/粘贴 YouTube/);
    fireEvent.change(input, { target: { value: "https://example.com/video-1" } });
    fireEvent.click(probeBtn);

    await waitFor(() => expect(screen.getByText("示例视频")).toBeInTheDocument());
    fireEvent.click(screen.getByText(/纯音频流/));
    fireEvent.click(screen.getByText("140"));
    expect(screen.getByRole("button", { name: "下载流 140" })).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "下载流 140" }));
    await waitFor(() =>
      expect(mockBackendCall).toHaveBeenCalledWith(
        "media.downloadYTDLP",
        expect.objectContaining({
          mode: "custom_format",
          formatId: "140",
          formatHasVideo: false,
          formatHasAudio: true,
        }),
      ),
    );

    // 切换新链接后自动清除旧流 ID，防止跨视频错用 formatId
    fireEvent.change(input, { target: { value: "https://example.com/video-2" } });
    expect(screen.getByRole("button", { name: "加入本地下载队列" })).toBeInTheDocument();
  });

  it("Sherpa-ONNX 重复转写同一文件生成同名 SRT 时自动刷新字幕且支持安全时间偏移", async () => {
    mockTraceStore.set("media.active_tab", "sherpa");
    let readCount = 0;
    mockBackendCall.mockImplementation(async (method: string) => {
      if (method === "media.availability") {
        return { ffmpegReady: true, hwEncoders: [], ytdlpReady: false, sherpaReady: true, senseVoiceReady: true };
      }
      if (method === "media.readTranscript") {
        readCount += 1;
        return {
          sourcePath: "D:\\videos\\clip.mp4",
          srtPath: "D:\\videos\\clip.srt",
          jsonPath: "",
          segments: [{ index: 1, startSec: 0.2, endSec: 0.4, text: `第 ${readCount} 次识别结果` }],
          plainText: `第 ${readCount} 次识别结果`,
        };
      }
      if (method === "media.exportTranscript") {
        return { outputPath: "D:\\videos\\clip_edited.srt" };
      }
      return {};
    });
    mockRegisterLocalFiles.mockResolvedValue([makeRef("clip.srt", "tok-srt", "D:\\videos\\clip.srt")]);

    render(<MediaPage />);
    act(() => {
      emitBackendEvent("jobs.updated", {
        job: { id: "job-1", kind: "media.transcribe", title: "离线转写", status: "succeeded", outputPath: "D:\\videos\\clip.srt", errorMessage: "" },
      });
    });
    await waitFor(() => expect(screen.getByDisplayValue("第 1 次识别结果")).toBeInTheDocument());

    // 同一路径但新 jobId 必须重新加载新转写结果
    act(() => {
      emitBackendEvent("jobs.updated", {
        job: { id: "job-2", kind: "media.transcribe", title: "离线转写", status: "succeeded", outputPath: "D:\\videos\\clip.srt", errorMessage: "" },
      });
    });
    await waitFor(() => expect(screen.getByDisplayValue("第 2 次识别结果")).toBeInTheDocument());

    // 向前偏移 -0.5s 不会产生负时间或倒挂，且支持导出
    fireEvent.click(screen.getByRole("button", { name: "-0.5s" }));
    fireEvent.click(screen.getByRole("button", { name: "导出 .srt" }));
    await waitFor(() =>
      expect(mockBackendCall).toHaveBeenCalledWith(
        "media.exportTranscript",
        expect.objectContaining({
          format: "srt",
          segments: [expect.objectContaining({ startSec: 0, endSec: 0.1 })],
        }),
      ),
    );
  });

  it("多段拼接支持同一片段重复添加且移除互不误删", async () => {
    mockTraceStore.set("media.active_tab", "concat_gif");
    mockTraceStore.set("media.concat_submode", "concat");
    const dup = makeRef("intro.mp4", "tok-same");
    mockBackendCall.mockImplementation(async (method: string) => {
      if (method === "media.availability") {
        return { ffmpegReady: true, hwEncoders: [], ytdlpReady: false, sherpaReady: false, senseVoiceReady: false };
      }
      if (method === "host.pickFiles") {
        return { paths: [dup.path, dup.path] };
      }
      return {};
    });
    mockRegisterLocalFiles.mockResolvedValue([dup, dup]);

    render(<MediaPage />);
    fireEvent.click(screen.getByRole("button", { name: "追加片段" }));

    await waitFor(() => expect(screen.getAllByText("intro.mp4")).toHaveLength(2));
    // 移除第一条，第二条必须保留
    const removeBtns = screen.getAllByTitle("移除");
    fireEvent.click(removeBtns[0]!);
    expect(screen.getAllByText("intro.mp4")).toHaveLength(1);
  });
});
