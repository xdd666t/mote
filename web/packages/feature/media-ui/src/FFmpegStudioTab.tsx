import React, { useState } from "react";
import { Activity, Film, FolderOpen, Play, Scissors, SlidersHorizontal, Sparkles } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { formatBytes } from "@mote/core-foundation";
import { useMoteNavigation } from "@mote/core-navigation";
import { MoteBadge, MoteButton, MoteCard, MoteInput, showMoteToast } from "@mote/core-design-system";

type FFmpegMode = "trim" | "transcode" | "gif";

interface MediaProbe {
  path: string;
  fileName: string;
  formatName: string;
  durationSec: number;
  sizeBytes: number;
  bitrateKbps: number;
  width: number;
  height: number;
  videoCodec: string;
  audioCodec: string;
}

export function formatMediaDuration(sec: number): string {
  if (!Number.isFinite(sec) || sec <= 0) return "00:00";
  const total = Math.floor(sec);
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  const pad = (n: number) => String(n).padStart(2, "0");
  return h > 0 ? `${h}:${pad(m)}:${pad(s)}` : `${pad(m)}:${pad(s)}`;
}

export const FFmpegStudioTab: React.FC<{ readonly ffmpegReady: boolean }> = ({ ffmpegReady }) => {
  const env = useAppEnvironment();
  const nav = useMoteNavigation();

  const [mediaPath, setMediaPath] = useState("");
  const [probe, setProbe] = useState<MediaProbe | null>(null);
  const [probing, setProbing] = useState(false);
  const [ffMode, setFFMode] = useState<FFmpegMode>("trim");
  const [startSec, setStartSec] = useState("0");
  const [endSec, setEndSec] = useState("15");
  const [preset, setPreset] = useState("mp4_h264");
  const [crf, setCrf] = useState(23);
  const [loudnorm, setLoudnorm] = useState(false);
  const [gifFps, setGifFps] = useState(15);
  const [gifWidth, setGifWidth] = useState(640);
  const [submitting, setSubmitting] = useState(false);

  const probeLocalMedia = async (targetPath: string) => {
    const clean = targetPath.trim();
    if (!clean) return;
    setProbing(true);
    try {
      const res = (await env.backend.call("media.probe", { path: clean })) as unknown as MediaProbe;
      setProbe(res);
      if (res.durationSec > 0) {
        setEndSec(String(Math.min(Math.round(res.durationSec), 30)));
      }
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : String(err));
      setProbe(null);
    } finally {
      setProbing(false);
    }
  };

  const pickMediaFile = async () => {
    const res = await env.backend.call("host.pickFile", { title: "选择音视频文件" });
    if (res.path) {
      setMediaPath(res.path);
      void probeLocalMedia(res.path);
    }
  };

  const submitFFmpegJob = async () => {
    if (!mediaPath.trim()) {
      showMoteToast("请先选择本地音视频文件");
      return;
    }
    setSubmitting(true);
    try {
      if (ffMode === "trim") {
        await env.backend.call("media.trimLossless", {
          inputPath: mediaPath.trim(),
          startSec: Number(startSec) || 0,
          endSec: Number(endSec) || 0,
        });
        showMoteToast("已提交无损快剪任务，可在右下角任务队列查看进度");
      } else if (ffMode === "transcode") {
        await env.backend.call("media.transcode", {
          inputPath: mediaPath.trim(),
          preset,
          crf,
          loudnorm,
        });
        showMoteToast("已提交智能压制任务");
      } else {
        await env.backend.call("media.makeGIF", {
          inputPath: mediaPath.trim(),
          startSec: Number(startSec) || 0,
          endSec: Number(endSec) || 10,
          fps: gifFps,
          width: gifWidth,
        });
        showMoteToast("已提交双通道高画质 GIF 导出任务");
      }
      nav.openJobDrawer();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : String(err));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="flex flex-col gap-4">
      <MoteCard className="p-5">
        <div className="flex flex-wrap items-end gap-3">
          <div className="min-w-[260px] flex-1">
            <label className="mb-1.5 flex items-center gap-1.5 text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              <Film size={13} />
              本地音视频源路径
            </label>
            <MoteInput
              value={mediaPath}
              onChange={(e) => setMediaPath(e.target.value)}
              placeholder="选择或粘贴本地 MP4 / MKV / MOV / MP3 / WAV 文件路径..."
            />
          </div>
          <MoteButton variant="secondary" onClick={() => void pickMediaFile()}>
            <FolderOpen size={14} />
            选择文件
          </MoteButton>
          <MoteButton
            variant="secondary"
            disabled={probing || !mediaPath.trim()}
            onClick={() => void probeLocalMedia(mediaPath)}
          >
            <Activity size={14} />
            {probing ? "探测中..." : "ffprobe 探针"}
          </MoteButton>
        </div>

        {probe && (
          <div
            className="mt-4 grid grid-cols-2 gap-3 rounded-[10px] p-3.5 sm:grid-cols-5"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          >
            <div>
              <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>时长</div>
              <div className="mt-0.5 font-mono text-sm font-semibold">{formatMediaDuration(probe.durationSec)}</div>
            </div>
            <div>
              <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>分辨率</div>
              <div className="mt-0.5 font-mono text-sm font-semibold">
                {probe.width > 0 ? `${probe.width}×${probe.height}` : "纯音频"}
              </div>
            </div>
            <div>
              <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>视频 / 音频编码</div>
              <div className="mt-0.5 font-mono text-xs font-semibold">
                {(probe.videoCodec || "-").toUpperCase()} / {(probe.audioCodec || "-").toUpperCase()}
              </div>
            </div>
            <div>
              <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>平均码率</div>
              <div className="mt-0.5 font-mono text-sm font-semibold">{probe.bitrateKbps || 0} kbps</div>
            </div>
            <div>
              <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>文件体积</div>
              <div className="mt-0.5 font-mono text-sm font-semibold">{formatBytes(probe.sizeBytes)}</div>
            </div>
          </div>
        )}
      </MoteCard>

      <MoteCard className="p-5">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            {(
              [
                { id: "trim", label: "无损秒级快剪 (-c copy)", icon: <Scissors size={13} /> },
                { id: "transcode", label: "智能压制 & 响度均衡", icon: <SlidersHorizontal size={13} /> },
                { id: "gif", label: "双通道调色板 GIF", icon: <Sparkles size={13} /> },
              ] as const
            ).map((m) => (
              <button
                key={m.id}
                type="button"
                onClick={() => setFFMode(m.id)}
                className="inline-flex h-8 items-center gap-1.5 rounded-[8px] px-3 text-xs font-medium cursor-pointer transition-colors"
                style={{
                  backgroundColor: ffMode === m.id ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                  color: ffMode === m.id ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                  border: ffMode === m.id ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                }}
              >
                {m.icon}
                <span>{m.label}</span>
              </button>
            ))}
          </div>
          {!ffmpegReady && <MoteBadge tone="warning">需先在引擎中心安装 FFmpeg</MoteBadge>}
        </div>

        {ffMode === "trim" && (
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div>
              <label className="mb-1.5 block text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                起始时间（秒）
              </label>
              <MoteInput type="number" min={0} step={0.5} value={startSec} onChange={(e) => setStartSec(e.target.value)} />
            </div>
            <div>
              <label className="mb-1.5 block text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                结束时间（秒，0 表示至结尾）
              </label>
              <MoteInput type="number" min={0} step={0.5} value={endSec} onChange={(e) => setEndSec(e.target.value)} />
            </div>
          </div>
        )}

        {ffMode === "transcode" && (
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            <div>
              <label className="mb-1.5 block text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                目标封装与编码预设
              </label>
              <select
                value={preset}
                onChange={(e) => setPreset(e.target.value)}
                className="h-9 w-full rounded-[8px] px-3 text-xs outline-none"
                style={{
                  backgroundColor: "var(--mote-app-bg)",
                  border: "1px solid var(--mote-border)",
                  color: "var(--mote-text-primary)",
                }}
              >
                <option value="mp4_h264">MP4 (H.264 + AAC 通用高兼容)</option>
                <option value="mp4_hevc">MP4 (H.265 HEVC 高压缩)</option>
                <option value="webm">WebM (VP9 + Opus 网页直出)</option>
                <option value="mp3">MP3 320k 纯音频提取</option>
                <option value="flac">FLAC 无损音频提取</option>
                <option value="wav_16k">WAV 16kHz 单声道 (适配离线语音识别)</option>
              </select>
            </div>
            <div>
              <label className="mb-1.5 block text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                画质 CRF 系数：<strong className="font-mono">{crf}</strong>（越小画质越高）
              </label>
              <input
                type="range"
                min={18}
                max={32}
                value={crf}
                onChange={(e) => setCrf(Number(e.target.value))}
                className="mt-2 w-full accent-[var(--mote-accent)]"
              />
            </div>
            <div className="flex items-end">
              <label className="flex h-9 cursor-pointer items-center gap-2 text-xs" style={{ color: "var(--mote-text-secondary)" }}>
                <input
                  type="checkbox"
                  checked={loudnorm}
                  onChange={(e) => setLoudnorm(e.target.checked)}
                  className="h-4 w-4 accent-[var(--mote-accent)]"
                />
                启用 EBU R128 响度标准化 (loudnorm)
              </label>
            </div>
          </div>
        )}

        {ffMode === "gif" && (
          <div className="grid grid-cols-2 gap-4 sm:grid-cols-4">
            <div>
              <label className="mb-1.5 block text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>起始（秒）</label>
              <MoteInput type="number" min={0} value={startSec} onChange={(e) => setStartSec(e.target.value)} />
            </div>
            <div>
              <label className="mb-1.5 block text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>结束（秒）</label>
              <MoteInput type="number" min={1} value={endSec} onChange={(e) => setEndSec(e.target.value)} />
            </div>
            <div>
              <label className="mb-1.5 block text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>帧率 FPS</label>
              <MoteInput type="number" min={5} max={30} value={gifFps} onChange={(e) => setGifFps(Number(e.target.value))} />
            </div>
            <div>
              <label className="mb-1.5 block text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>输出宽度 (px)</label>
              <MoteInput type="number" min={240} max={1280} value={gifWidth} onChange={(e) => setGifWidth(Number(e.target.value))} />
            </div>
          </div>
        )}

        <div className="mt-5 flex items-center justify-end gap-2">
          <MoteButton variant="primary" disabled={submitting} onClick={() => void submitFFmpegJob()}>
            <Play size={14} />
            {submitting ? "提交中..." : "提交至后台处理队列"}
          </MoteButton>
        </div>
      </MoteCard>
    </div>
  );
};
