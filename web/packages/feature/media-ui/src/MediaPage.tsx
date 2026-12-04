import React, { useEffect, useState } from "react";
import { Download, Film, Mic } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { MainRouteIds, useMoteNavigation } from "@mote/core-navigation";
import { FFmpegStudioTab } from "./FFmpegStudioTab";
import { SherpaTranscribeTab, YtdlpDownloadTab } from "./YtdlpSherpaTab";

type MediaTab = "ffmpeg" | "ytdlp" | "sherpa";

interface MediaAvailability {
  ffmpegReady: boolean;
  ffmpegPath: string;
  ffprobePath: string;
  ytdlpReady: boolean;
  ytdlpPath: string;
  sherpaReady: boolean;
  sherpaPath: string;
}

export const MediaPage: React.FC = () => {
  const env = useAppEnvironment();
  const nav = useMoteNavigation();

  const [tab, setTab] = useState<MediaTab>("ffmpeg");
  const [avail, setAvail] = useState<MediaAvailability>({
    ffmpegReady: false,
    ffmpegPath: "",
    ffprobePath: "",
    ytdlpReady: false,
    ytdlpPath: "",
    sherpaReady: false,
    sherpaPath: "",
  });

  useEffect(() => {
    const loadAvail = () => {
      void env.backend
        .call("media.availability", {})
        .then((res) => {
          const r = res as Partial<MediaAvailability>;
          setAvail({
            ffmpegReady: Boolean(r.ffmpegReady),
            ffmpegPath: r.ffmpegPath ?? "",
            ffprobePath: r.ffprobePath ?? "",
            ytdlpReady: Boolean(r.ytdlpReady),
            ytdlpPath: r.ytdlpPath ?? "",
            sherpaReady: Boolean(r.sherpaReady),
            sherpaPath: r.sherpaPath ?? "",
          });
        })
        .catch(() => {});
    };
    loadAvail();
    return env.backend.subscribe("engines.updated", loadAvail);
  }, [env]);

  const engineBadges = [
    { id: "ffmpeg", label: "FFmpeg", ready: avail.ffmpegReady },
    { id: "yt-dlp", label: "yt-dlp", ready: avail.ytdlpReady },
    { id: "sherpa-onnx", label: "Sherpa-ONNX", ready: avail.sherpaReady },
  ];

  return (
    <div className="mx-auto flex w-full max-w-[1220px] flex-col gap-5 p-6">
      {/* 顶部标题 + 引擎就绪状态条 */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-[18px] font-bold tracking-tight" style={{ color: "var(--mote-text-primary)" }}>
            音视频与离线转写工坊
          </h1>
          <p className="mt-0.5 text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            基于 FFmpeg / yt-dlp / Sherpa-ONNX 本地引擎，所有流媒体处理均在本机后台队列静默执行
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {engineBadges.map((eng) => (
            <button
              key={eng.id}
              type="button"
              onClick={() => nav.navigate(MainRouteIds.engines, { highlightEngineId: eng.id })}
              className="inline-flex h-8 items-center gap-1.5 rounded-[8px] px-2.5 text-xs font-medium cursor-pointer transition-colors hover:border-[var(--mote-border-strong)]"
              style={{
                backgroundColor: "var(--mote-surface)",
                border: "1px solid var(--mote-border)",
                color: eng.ready ? "var(--mote-text-primary)" : "var(--mote-text-tertiary)",
              }}
            >
              <span
                className="h-2 w-2 rounded-full"
                style={{ backgroundColor: eng.ready ? "var(--mote-success)" : "var(--mote-warning)" }}
              />
              <span>{eng.label}</span>
              <span className="text-[11px]" style={{ color: eng.ready ? "var(--mote-success)" : "var(--mote-warning)" }}>
                {eng.ready ? "就绪" : "待装"}
              </span>
            </button>
          ))}
        </div>
      </div>

      {/* 导航分段切换 */}
      <div
        className="inline-flex w-fit items-center gap-1 rounded-[10px] p-1"
        style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
      >
        {(
          [
            { id: "ffmpeg", label: "FFmpeg 剪辑与压制", icon: <Film size={14} /> },
            { id: "ytdlp", label: "yt-dlp 本地下载", icon: <Download size={14} /> },
            { id: "sherpa", label: "Sherpa 离线转写", icon: <Mic size={14} /> },
          ] as const
        ).map((item) => {
          const active = tab === item.id;
          return (
            <button
              key={item.id}
              type="button"
              data-testid={`media-tab-${item.id}`}
              onClick={() => setTab(item.id)}
              className="inline-flex h-8 items-center gap-1.5 rounded-[7px] px-3.5 text-xs font-medium cursor-pointer transition-all"
              style={{
                backgroundColor: active ? "var(--mote-surface)" : "transparent",
                color: active ? "var(--mote-text-primary)" : "var(--mote-text-secondary)",
                boxShadow: active ? "0 1px 2px rgba(15, 23, 42, 0.08)" : "none",
              }}
            >
              {item.icon}
              <span>{item.label}</span>
            </button>
          );
        })}
      </div>

      {tab === "ffmpeg" && <FFmpegStudioTab ffmpegReady={avail.ffmpegReady} />}
      {tab === "ytdlp" && <YtdlpDownloadTab ytdlpReady={avail.ytdlpReady} ytdlpPath={avail.ytdlpPath} />}
      {tab === "sherpa" && <SherpaTranscribeTab sherpaReady={avail.sherpaReady} />}
    </div>
  );
};
