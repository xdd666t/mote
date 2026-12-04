import React, { useState } from "react";
import { Activity, Cpu, Download, FolderOpen, Mic } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { MainRouteIds, useMoteNavigation } from "@mote/core-navigation";
import { MoteBadge, MoteButton, MoteCard, MoteInput, showMoteToast } from "@mote/core-design-system";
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
      <div className="flex flex-wrap items-end gap-3">
        <div className="min-w-[260px] flex-1">
          <label className="mb-1.5 block text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
            视频 / 播客页面地址（支持 YouTube、Bilibili 等千余站点）
          </label>
          <MoteInput
            value={ytUrl}
            onChange={(e) => setYtUrl(e.target.value)}
            placeholder="https://www.youtube.com/watch?v=... 或 https://www.bilibili.com/video/..."
          />
        </div>
        <MoteButton variant="secondary" disabled={ytProbing} onClick={() => void handleProbe()}>
          <Activity size={14} />
          {ytProbing ? "解析中..." : "解析标题与格式"}
        </MoteButton>
      </div>

      {ytProbe && (
        <div
          className="rounded-[10px] p-3.5"
          style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
        >
          <div className="text-sm font-semibold" style={{ color: "var(--mote-text-primary)" }}>
            {ytProbe.title}
          </div>
          <div className="mt-1 flex flex-wrap items-center gap-3 text-xs" style={{ color: "var(--mote-text-secondary)" }}>
            <span>UP 主 / 作者：{ytProbe.uploader || "未知"}</span>
            <span>时长：{formatMediaDuration(ytProbe.durationSec)}</span>
            <span>可用格式数：{ytProbe.formats?.length ?? 0}</span>
          </div>
        </div>
      )}

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
        <div>
          <label className="mb-1.5 block text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
            保存目录（留空默认用户下载目录）
          </label>
          <div className="flex gap-2">
            <MoteInput value={ytOutputDir} onChange={(e) => setYtOutputDir(e.target.value)} placeholder="默认 Downloads" />
            <MoteButton
              variant="secondary"
              onClick={async () => {
                const res = await env.backend.call("host.pickDirectory", { title: "选择下载保存目录" });
                if (res.path) setYtOutputDir(res.path);
              }}
            >
              <FolderOpen size={14} />
            </MoteButton>
          </div>
        </div>

        <div>
          <label className="mb-1.5 block text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
            下载画质策略
          </label>
          <select
            value={ytMode}
            onChange={(e) => setYtMode(e.target.value as "best_video" | "1080p" | "audio_mp3")}
            className="h-9 w-full rounded-[8px] px-3 text-xs outline-none"
            style={{
              backgroundColor: "var(--mote-app-bg)",
              border: "1px solid var(--mote-border)",
              color: "var(--mote-text-primary)",
            }}
          >
            <option value="1080p">1080p 高清 MP4（推荐）</option>
            <option value="best_video">原画最高分辨率（自动混流）</option>
            <option value="audio_mp3">仅提取高码率 MP3 音频</option>
          </select>
        </div>

        <div className="flex items-end">
          <label className="flex h-9 cursor-pointer items-center gap-2 text-xs" style={{ color: "var(--mote-text-secondary)" }}>
            <input
              type="checkbox"
              checked={ytSubtitles}
              onChange={(e) => setYtSubtitles(e.target.checked)}
              className="h-4 w-4 accent-[var(--mote-accent)]"
            />
            同时下载中/英文字幕（SRT）
          </label>
        </div>
      </div>

      <div className="flex items-center justify-between pt-1">
        {!ytdlpReady ? (
          <button
            type="button"
            onClick={() => nav.navigate(MainRouteIds.engines, { highlightEngineId: "yt-dlp" })}
            className="inline-flex items-center gap-1.5 text-xs font-medium cursor-pointer"
            style={{ color: "var(--mote-accent)" }}
          >
            <Cpu size={13} />
            尚未安装 yt-dlp，点此一键前往引擎中心拉取
          </button>
        ) : (
          <span className="truncate text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            引擎就绪：{ytdlpPath}
          </span>
        )}
        <MoteButton variant="primary" disabled={submitting} onClick={() => void handleDownload()}>
          <Download size={14} />
          加入本地下载队列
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
        <div>
          <div className="text-sm font-semibold" style={{ color: "var(--mote-text-primary)" }}>
            Sherpa-ONNX 100% 本地语音转写（音频不出本机）
          </div>
          <div className="mt-0.5 text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            自动通过 FFmpeg 抽取 16kHz 单声道 WAV 并交由 Sherpa-ONNX 推理输出文本稿
          </div>
        </div>
        <MoteBadge tone={sherpaReady ? "success" : "warning"}>
          {sherpaReady ? "Sherpa-ONNX 已就绪" : "需安装 Sherpa-ONNX"}
        </MoteBadge>
      </div>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div>
          <label className="mb-1.5 block text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
            待转写音频 / 视频文件
          </label>
          <div className="flex gap-2">
            <MoteInput value={asrInput} onChange={(e) => setAsrInput(e.target.value)} placeholder="选择本地会议录音、播客或视频文件..." />
            <MoteButton
              variant="secondary"
              onClick={async () => {
                const res = await env.backend.call("host.pickFile", { title: "选择音视频文件" });
                if (res.path) setAsrInput(res.path);
              }}
            >
              <FolderOpen size={14} />
            </MoteButton>
          </div>
        </div>

        <div>
          <label className="mb-1.5 block text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
            本地 ONNX 模型目录（留空使用引擎默认模型路径）
          </label>
          <div className="flex gap-2">
            <MoteInput value={asrModelDir} onChange={(e) => setAsrModelDir(e.target.value)} placeholder="包含 tokens.txt 与 *.onnx 的目录" />
            <MoteButton
              variant="secondary"
              onClick={async () => {
                const res = await env.backend.call("host.pickDirectory", { title: "选择 Sherpa-ONNX 模型目录" });
                if (res.path) setAsrModelDir(res.path);
              }}
            >
              <FolderOpen size={14} />
            </MoteButton>
          </div>
        </div>
      </div>

      <div className="flex justify-end">
        <MoteButton variant="primary" disabled={submitting} onClick={() => void handleTranscribe()}>
          <Mic size={14} />
          开始离线语音转写
        </MoteButton>
      </div>
    </MoteCard>
  );
};
