import React, { useEffect, useState } from "react";
import {
  DndContext,
  PointerSensor,
  closestCenter,
  useSensor,
  useSensors,
  type DragEndEvent,
} from "@dnd-kit/core";
import { SortableContext, arrayMove, useSortable, verticalListSortingStrategy } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { Film, Layers, Plus, Sparkles, Trash2 } from "lucide-react";
import { useAppEnvironment, useTraceBool, useTraceNumber, useTraceState } from "@mote/app-desktop-ipc";
import { OperationTraceKeys } from "@mote/core-persistence";
import { formatBytes, type LocalFileRef } from "@mote/core-foundation";
import { useMoteNavigation } from "@mote/core-navigation";
import {
  MoteButton,
  MoteCard,
  MoteFilterPills,
  MoteIconButton,
  MoteInput,
  MoteSwitch,
  SplitWorkbenchLayout,
  showMoteToast,
} from "@mote/core-design-system";
import { MediaPlayerTimeline } from "./MediaPlayerTimeline";
import { isAudioOnlyExt, type MediaProbe, type TimelinePreview } from "./mediaTypes";

const SortableClipRow: React.FC<{
  readonly clip: LocalFileRef;
  readonly index: number;
  readonly onRemove: () => void;
}> = ({ clip, index, onRemove }) => {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({ id: clip.token });
  return (
    <div
      ref={setNodeRef}
      {...attributes}
      {...listeners}
      className="flex items-center justify-between gap-2 rounded-[10px] px-3 py-2 text-xs cursor-grab active:cursor-grabbing"
      style={{
        transform: CSS.Transform.toString(transform),
        transition,
        opacity: isDragging ? 0.65 : 1,
        backgroundColor: "var(--mote-surface-subtle)",
      }}
    >
      <div className="flex min-w-0 items-center gap-2">
        <span className="font-mono text-[11px] font-bold" style={{ color: "var(--mote-accent)" }}>#{index + 1}</span>
        <span className="truncate font-mono">{clip.name}</span>
        <span className="shrink-0 font-mono text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>{formatBytes(clip.sizeBytes)}</span>
      </div>
      <div onPointerDown={(e) => e.stopPropagation()}>
        <MoteIconButton size="sm" variant="danger" title="移除" onClick={onRemove}>
          <Trash2 size={12} />
        </MoteIconButton>
      </div>
    </div>
  );
};

const normalizeConcatMode = (raw: string): "gif" | "concat" => (raw === "concat" ? "concat" : "gif");

export const ConcatGifTab: React.FC<{
  readonly ffmpegReady: boolean;
  readonly files: readonly LocalFileRef[];
  readonly onAddFiles: () => void;
}> = ({ ffmpegReady, files, onAddFiles }) => {
  const env = useAppEnvironment();
  const nav = useMoteNavigation();
  const [subMode, setSubMode] = useTraceState<"gif" | "concat">(OperationTraceKeys.mediaConcatSubmode, normalizeConcatMode);

  // GIF 制作状态
  const activeVideo = files[0] ?? null;
  const [probe, setProbe] = useState<MediaProbe | null>(null);
  const [timeline, setTimeline] = useState<TimelinePreview | null>(null);
  const [startSec, setStartSec] = useState(0);
  const [endSec, setEndSec] = useState(6);
  const [gifFps, setGifFps] = useTraceNumber(OperationTraceKeys.mediaConcatGifFps, 1, 60);
  const [gifWidth, setGifWidth] = useTraceNumber(OperationTraceKeys.mediaConcatGifWidth, 120, 4096);

  // 多段拼接状态
  const [clips, setClips] = useState<LocalFileRef[]>(() => [...files]);
  const [reencode, setReencode] = useTraceBool(OperationTraceKeys.mediaConcatReencode);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (files.length > 0 && clips.length === 0) {
      setClips([...files]);
    }
  }, [files]);

  useEffect(() => {
    if (!activeVideo || subMode !== "gif") return;
    let dead = false;
    void env.backend
      .call("media.probe", { path: activeVideo.path })
      .then((res) => {
        if (dead) return;
        const p = res as unknown as MediaProbe;
        setProbe(p);
        setStartSec(0);
        setEndSec(Math.min(8, p.durationSec > 0 ? Math.round(p.durationSec * 10) / 10 : 6));
      })
      .catch(() => {});
    if (ffmpegReady) {
      void env.backend
        .call("media.extractTimeline", { path: activeVideo.path })
        .then((res) => {
          if (!dead) setTimeline(res as unknown as TimelinePreview);
        })
        .catch(() => {});
    }
    return () => {
      dead = true;
    };
  }, [activeVideo?.path, subMode, ffmpegReady, env]);

  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 5 } }));
  const handleClipDragEnd = (event: DragEndEvent) => {
    const { active, over } = event;
    if (!over || active.id === over.id) return;
    setClips((prev) => {
      const oldIdx = prev.findIndex((c) => c.token === active.id);
      const newIdx = prev.findIndex((c) => c.token === over.id);
      if (oldIdx < 0 || newIdx < 0) return prev;
      return arrayMove(prev, oldIdx, newIdx);
    });
  };

  const addClipsForConcat = async () => {
    const res = await env.backend.call("host.pickFiles", {
      title: "选择多个待拼接的视频片段",
      extensions: ["mp4", "mkv", "mov", "webm", "ts", "mp3", "wav"],
    });
    if (res.paths.length > 0) {
      const refs = await env.backend.registerLocalFiles(res.paths);
      setClips((prev) => [...prev, ...refs]);
    }
  };

  const submitGIF = async () => {
    if (!activeVideo) {
      showMoteToast("请先添加源视频文件");
      return;
    }
    setBusy(true);
    try {
      await env.backend.call("media.makeGIF", {
        inputPath: activeVideo.path,
        startSec,
        endSec,
        fps: gifFps,
        width: gifWidth,
      });
      showMoteToast("已提交两遍最优调色板 GIF 导出任务");
      nav.openJobDrawer();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const submitConcat = async () => {
    if (clips.length < 2) {
      showMoteToast("请至少添加 2 个视频/音频片段进行拼接");
      return;
    }
    setBusy(true);
    try {
      await env.backend.call("media.concatVideos", {
        inputPaths: clips.map((c) => c.path),
        reencode,
      });
      showMoteToast(`已提交 ${clips.length} 段媒体拼接任务`);
      nav.openJobDrawer();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <SplitWorkbenchLayout
      sidebarWidthClass="w-[290px]"
      sidebar={
        <div className="flex h-full flex-col justify-between gap-4 p-3.5 text-xs">
          <div className="flex flex-col gap-3.5">
            <MoteFilterPills
              value={subMode}
              onChange={setSubMode}
              items={[
                { id: "gif", label: "调色板 GIF", icon: <Sparkles size={12} /> },
                { id: "concat", label: "多段拼接", icon: <Layers size={12} /> },
              ]}
            />

            {subMode === "gif" ? (
              <div className="flex flex-col gap-3">
                <div className="grid grid-cols-2 gap-2">
                  <label className="flex flex-col gap-1">
                    <span style={{ color: "var(--mote-text-secondary)" }}>帧率 FPS</span>
                    <MoteInput type="number" min={5} max={30} value={gifFps} onChange={(e) => setGifFps(Number(e.target.value) || 12)} className="h-8 text-xs font-mono" />
                  </label>
                  <label className="flex flex-col gap-1">
                    <span style={{ color: "var(--mote-text-secondary)" }}>宽度 px</span>
                    <MoteInput type="number" min={160} max={1280} step={40} value={gifWidth} onChange={(e) => setGifWidth(Number(e.target.value) || 640)} className="h-8 text-xs font-mono" />
                  </label>
                </div>
                <p className="rounded-[9px] p-2.5 text-[11px] leading-5" style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}>
                  采用 FFmpeg `palettegen(diff) + paletteuse(bayer)` 两遍调色板算法，显著消除色带噪点。
                </p>
              </div>
            ) : (
              <div className="flex flex-col gap-3">
                <MoteButton size="sm" variant="secondary" icon={<Plus size={12} />} onClick={() => void addClipsForConcat()}>
                  添加拼接片段 ({clips.length})
                </MoteButton>
                <div className="flex items-center justify-between rounded-[9px] px-2.5 py-2" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
                  <div>
                    <div className="font-medium">统一重编码合并</div>
                    <div className="text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                      不同分辨率/编码片段请开启
                    </div>
                  </div>
                  <MoteSwitch checked={reencode} onChange={setReencode} ariaLabel="统一重编码合并" />
                </div>
              </div>
            )}
          </div>

          <div className="pt-2.5" style={{ borderTop: "1px solid var(--mote-border)" }}>
            {subMode === "gif" ? (
              <MoteButton variant="primary" className="w-full" icon={<Sparkles size={13} />} disabled={busy || !activeVideo || !ffmpegReady} onClick={() => void submitGIF()}>
                导出高画质 GIF
              </MoteButton>
            ) : (
              <MoteButton variant="primary" className="w-full" icon={<Layers size={13} />} disabled={busy || clips.length < 2 || !ffmpegReady} onClick={() => void submitConcat()}>
                合并 {clips.length} 段媒体
              </MoteButton>
            )}
          </div>
        </div>
      }
    >
      <div className="p-4">
        {subMode === "gif" ? (
          activeVideo ? (
            <MediaPlayerTimeline
              streamUrl={env.backend.resolveStreamUrl(activeVideo)}
              fileName={activeVideo.name}
              isAudioOnly={isAudioOnlyExt(activeVideo.ext || activeVideo.name)}
              durationSec={probe?.durationSec ?? 0}
              startSec={startSec}
              endSec={endSec}
              timeline={timeline}
              onChangeRange={(s, e) => {
                setStartSec(s);
                setEndSec(e);
              }}
            />
          ) : (
            <MoteCard className="flex h-[340px] flex-col items-center justify-center gap-3 text-center">
              <Film size={24} style={{ color: "var(--mote-text-tertiary)" }} />
              <div className="text-xs font-semibold">添加视频后即可拖动时间轴精确截取 GIF</div>
              <MoteButton size="sm" variant="primary" icon={<Plus size={12} />} onClick={onAddFiles}>
                选择视频文件
              </MoteButton>
            </MoteCard>
          )
        ) : (
          <MoteCard className="flex flex-col gap-2.5 p-4">
            <div className="flex items-center justify-between">
              <span className="text-xs font-semibold">拼接顺序清单（从上到下依次合并）</span>
              <MoteButton size="sm" variant="secondary" icon={<Plus size={12} />} onClick={() => void addClipsForConcat()}>
                追加片段
              </MoteButton>
            </div>
            {clips.length === 0 ? (
              <div className="py-14 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
                点击「追加片段」选择 2 个以上视频或音频文件
              </div>
            ) : (
              <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={handleClipDragEnd}>
                <SortableContext items={clips.map((c) => c.token)} strategy={verticalListSortingStrategy}>
                  <div className="flex flex-col gap-1.5">
                    {clips.map((c, idx) => (
                      <SortableClipRow
                        key={c.token}
                        clip={c}
                        index={idx}
                        onRemove={() => setClips((prev) => prev.filter((item) => item.token !== c.token))}
                      />
                    ))}
                  </div>
                </SortableContext>
              </DndContext>
            )}
          </MoteCard>
        )}
      </div>
    </SplitWorkbenchLayout>
  );
};
