import React, { useEffect, useState } from "react";
import { Download, Film, Mic } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { MainRouteIds, useMoteNavigation } from "@mote/core-navigation";
import { MoteSegmentedTabs, MoteToolbar } from "@mote/core-design-system";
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
    { id: "sherpa-onnx", label: "Sherpa", ready: avail.sherpaReady },
  ];

  return (
    <div className="mx-auto flex w-full max-w-[1280px] flex-col gap-3.5 p-5">
      {/* 单行极简顶栏：胶囊导航 + 引擎状态微标 */}
      <MoteToolbar>
        <MoteSegmentedTabs
          variant="subtle"
          value={tab}
          onChange={setTab}
          items={[
            { id: "ffmpeg", label: "FFmpeg 剪辑", icon: <Film size={13} />, testId: "media-tab-ffmpeg" },
            { id: "ytdlp", label: "yt-dlp 下载", icon: <Download size={13} />, testId: "media-tab-ytdlp" },
            { id: "sherpa", label: "Sherpa 转写", icon: <Mic size={13} />, testId: "media-tab-sherpa" },
          ]}
        />

        <div className="flex flex-wrap items-center gap-1.5 shrink-0">
          {engineBadges.map((eng) => (
            <button
              key={eng.id}
              type="button"
              onClick={() => nav.navigate(MainRouteIds.engines, { highlightEngineId: eng.id })}
              className="mote-focus-ring inline-flex h-8 items-center gap-1.5 rounded-full px-3 text-xs font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-hover)]"
              style={{
                backgroundColor: "var(--mote-surface-subtle)",
                color: eng.ready ? "var(--mote-text-primary)" : "var(--mote-text-tertiary)",
              }}
            >
              <span
                className="h-1.5 w-1.5 rounded-full"
                style={{ backgroundColor: eng.ready ? "var(--mote-success)" : "var(--mote-warning)" }}
              />
              <span>{eng.label}</span>
            </button>
          ))}
        </div>
      </MoteToolbar>

      {tab === "ffmpeg" && <FFmpegStudioTab ffmpegReady={avail.ffmpegReady} />}
      {tab === "ytdlp" && <YtdlpDownloadTab ytdlpReady={avail.ytdlpReady} ytdlpPath={avail.ytdlpPath} />}
      {tab === "sherpa" && <SherpaTranscribeTab sherpaReady={avail.sherpaReady} />}
    </div>
  );
};
