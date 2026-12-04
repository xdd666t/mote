import React, { useState } from "react";
import { Activity, Cpu, Download, FolderOpen, Mic } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { MainRouteIds, useMoteNavigation } from "@mote/core-navigation";
import {
  MoteBadge,
  MoteButton,
  MoteCard,
  MoteInput,
  MoteSelect,
  MoteSwitch,
  showMoteToast,
} from "@mote/core-design-system";
import { formatMediaDuration } from "./FFmpegStudioTab";

interface YTDLPProbe {
  url: string;
  title: string;
  uploader: string;
  durationSec: number;
  thumbnail: string;
  formats: string[];
}

export const YtdlpDownloadTab: React.FC<{
  readonly ytdlpReady: boolean;
  readonly ytdlpPath: string;
}> = ({ ytdlpReady, ytdlpPath }) => {
  const env = useAppEnvironment();
  const nav = useMoteNavigation();

  const [ytUrl, setYtUrl] = useState("");
  const [ytProbe, setYtProbe] = useState<YTDLPProbe | null>(null);
  const [ytProbing, setYtProbing] = useState(false);
  const [ytOutputDir, setYtOutputDir] = useState("");
  const [ytMode, setYtMode] = useState<"best_video" | "1080p" | "audio_mp3">("1080p");
  const [ytSubtitles, setYtSubtitles] = useState(false);
  const [submitting, setSubmitting] = useState(false);

  const handleProbe = async () => {
    if (!ytUrl.trim()) {
      showMoteToast("请输入视频页面链接");
      return;
    }
    setYtProbing(true);
    try {
      const res = (await env.backend.call("media.probeYTDLP", { url: ytUrl.trim() })) as unknown as YTDLPProbe;
      setYtProbe(res);
      showMoteToast(`已解析：${res.title || "视频信息"}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : String(err));
      setYtProbe(null);
    } finally {
      setYtProbing(false);
    }
  };

  const handleDownload = async () => {
    if (!ytUrl.trim()) {
      showMoteToast("请先输入视频页面链接");
      return;
    }
    setSubmitting(true);
    try {
      await env.backend.call("media.downloadYTDLP", {
        url: ytUrl.trim(),
        outputDir: ytOutputDir.trim(),
        mode: ytMode,
        subtitles: ytSubtitles,
      });
      showMoteToast("已加入 yt-dlp 本地下载队列");
      nav.openJobDrawer();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : String(err));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <MoteCard className="flex flex-col gap-4 p-5">
      <div className="flex flex-wrap items-end gap-2.5">
        <div className="min-w-[260px] flex-1">
          <label className="mb-1.5 block text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
            视频 / 播客页面链接
          </label>
          <MoteInput
            value={ytUrl}
            onChange={(e) => setYtUrl(e.target.value)}
            placeholder="https://www.youtube.com/watch?v=... 或 https://www.bilibili.com/video/..."
          />
        </div>
        <MoteButton variant="secondary" icon={<Activity size={13} />} disabled={ytProbing} onClick={() => void handleProbe()}>
          {ytProbing ? "解析中..." : "解析格式"}
        </MoteButton>
      </div>

      {ytProbe && (
        <div
          className="rounded-[12px] px-4 py-3"
          style={{ backgroundColor: "var(--mote-surface-subtle)" }}
        >
          <div className="text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
            {ytProbe.title}
          </div>
          <div className="mt-1 flex flex-wrap items-center gap-3 text-xs" style={{ color: "var(--mote-text-secondary)" }}>
            <span>作者：{ytProbe.uploader || "未知"}</span>
            <span className="font-mono">时长：{formatMediaDuration(ytProbe.durationSec)}</span>
            <span className="font-mono">格式：{ytProbe.formats?.length ?? 0}</span>
          </div>
        </div>
      )}

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
        <div>
          <label className="mb-1.5 block text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
            保存目录
          </label>
          <div className="flex gap-2">
            <MoteInput value={ytOutputDir} onChange={(e) => setYtOutputDir(e.target.value)} placeholder="默认 Downloads" />
            <MoteButton
              variant="secondary"
              icon={<FolderOpen size={14} />}
              onClick={async () => {
                const res = await env.backend.call("host.pickDirectory", { title: "选择下载保存目录" });
                if (res.path) setYtOutputDir(res.path);
              }}
            />
          </div>
        </div>

        <div>
          <label className="mb-1.5 block text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
            下载画质策略
          </label>
          <MoteSelect
            value={ytMode}
            onChange={(e) => setYtMode(e.target.value as "best_video" | "1080p" | "audio_mp3")}
            className="w-full"
          >
            <option value="1080p">1080p 高清 MP4（推荐）</option>
            <option value="best_video">原画最高分辨率（自动混流）</option>
            <option value="audio_mp3">仅提取高码率 MP3 音频</option>
          </MoteSelect>
        </div>

        <div className="flex items-end">
          <div
            className="flex h-9 w-full items-center justify-between rounded-[10px] px-3 text-xs"
            style={{ backgroundColor: "var(--mote-surface-subtle)" }}
          >
            <span style={{ color: "var(--mote-text-secondary)" }}>同步下载中英字幕</span>
            <MoteSwitch checked={ytSubtitles} onChange={setYtSubtitles} ariaLabel="同时下载字幕" />
          </div>
        </div>
      </div>

      <div className="flex items-center justify-between pt-3" style={{ borderTop: "1px solid var(--mote-border)" }}>
        {!ytdlpReady ? (
          <button
            type="button"
            onClick={() => nav.navigate(MainRouteIds.engines, { highlightEngineId: "yt-dlp" })}
            className="inline-flex items-center gap-1.5 text-xs font-medium cursor-pointer"
            style={{ color: "var(--mote-accent)" }}
          >
            <Cpu size={13} />
            前往引擎中心拉取 yt-dlp
          </button>
        ) : (
          <span className="truncate font-mono text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            {ytdlpPath}
          </span>
        )}
        <MoteButton variant="primary" icon={<Download size={14} />} disabled={submitting} onClick={() => void handleDownload()}>
          加入下载队列
        </MoteButton>
      </div>
    </MoteCard>
  );
};

export const SherpaTranscribeTab: React.FC<{ readonly sherpaReady: boolean }> = ({ sherpaReady }) => {
  const env = useAppEnvironment();
  const nav = useMoteNavigation();

  const [asrInput, setAsrInput] = useState("");
  const [asrModelDir, setAsrModelDir] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const handleTranscribe = async () => {
    if (!asrInput.trim()) {
      showMoteToast("请先选择音频或视频文件");
      return;
    }
    setSubmitting(true);
    try {
      await env.backend.call("media.transcribeOffline", {
        inputPath: asrInput.trim(),
        modelDir: asrModelDir.trim(),
      });
      showMoteToast("已提交 Sherpa-ONNX 离线转写任务");
      nav.openJobDrawer();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : String(err));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <MoteCard className="flex flex-col gap-4 p-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
          Sherpa-ONNX 本地语音离线转写
        </span>
        <MoteBadge tone={sherpaReady ? "success" : "warning"} dot>
          {sherpaReady ? "Sherpa-ONNX 就绪" : "需安装引擎"}
        </MoteBadge>
      </div>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div>
          <label className="mb-1.5 block text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
            待转写音频 / 视频文件
          </label>
          <div className="flex gap-2">
            <MoteInput value={asrInput} onChange={(e) => setAsrInput(e.target.value)} placeholder="选择本地会议录音、播客或视频..." />
            <MoteButton
              variant="secondary"
              icon={<FolderOpen size={14} />}
              onClick={async () => {
                const res = await env.backend.call("host.pickFile", { title: "选择音视频文件" });
                if (res.path) setAsrInput(res.path);
              }}
            />
          </div>
        </div>

        <div>
          <label className="mb-1.5 block text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
            本地 ONNX 模型目录（留空使用默认）
          </label>
          <div className="flex gap-2">
            <MoteInput value={asrModelDir} onChange={(e) => setAsrModelDir(e.target.value)} placeholder="包含 tokens.txt 与 *.onnx 的目录" />
            <MoteButton
              variant="secondary"
              icon={<FolderOpen size={14} />}
              onClick={async () => {
                const res = await env.backend.call("host.pickDirectory", { title: "选择 Sherpa-ONNX 模型目录" });
                if (res.path) setAsrModelDir(res.path);
              }}
            />
          </div>
        </div>
      </div>

      <div className="flex items-center justify-between pt-3" style={{ borderTop: "1px solid var(--mote-border)" }}>
        {!sherpaReady ? (
          <button
            type="button"
            onClick={() => nav.navigate(MainRouteIds.engines, { highlightEngineId: "sherpa-onnx" })}
            className="inline-flex items-center gap-1.5 text-xs font-medium cursor-pointer"
            style={{ color: "var(--mote-accent)" }}
          >
            <Cpu size={13} />
            前往引擎中心安装 Sherpa-ONNX
          </button>
        ) : (
          <span className="text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            自动经 FFmpeg 抽取 16kHz 单声道离线推理
          </span>
        )}
        <MoteButton variant="primary" icon={<Mic size={14} />} disabled={submitting} onClick={() => void handleTranscribe()}>
          开始离线转写
        </MoteButton>
      </div>
    </MoteCard>
  );
};
