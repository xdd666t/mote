import React from "react";
import { CheckCircle2, Cpu, Download, ExternalLink } from "lucide-react";
import { MainRouteIds, type MainRouteId, type RouteMeta } from "@mote/core-navigation";
import type { EngineHubSnapshot } from "@mote/domain";
import { MoteBadge, MoteButton, MoteCard } from "@mote/core-design-system";

/**
 * Phase 2–5 规划工坊的真实引擎预备视图：直连后端引擎探测结果，可提前一键拉取校验所需开源底座。
 */
export const WorkshopPreviewPage: React.FC<{
  readonly route: RouteMeta;
  readonly enginesSnapshot: EngineHubSnapshot | null;
  readonly onInstallEngine: (engineId: string) => void;
  readonly onOpenEngines: (route: MainRouteId, opts?: { highlightEngineId?: string }) => void;
}> = ({ route, enginesSnapshot, onInstallEngine, onOpenEngines }) => {
  const matched =
    enginesSnapshot?.engines.filter((e) => e.spec.category === route.engineCategory) ?? [];

  return (
    <div className="mx-auto flex w-full max-w-[1040px] flex-col gap-5 p-6">
      <MoteCard className="p-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <div className="flex items-center gap-2">
              <h1 className="text-[18px] font-bold" style={{ color: "var(--mote-text-primary)" }}>
                {route.label}
              </h1>
              <MoteBadge tone="accent">下一阶段交互工坊 · 引擎中心已就绪</MoteBadge>
            </div>
            <p className="mt-1.5 text-[13px]" style={{ color: "var(--mote-text-secondary)" }}>
              {route.description}
            </p>
          </div>
          <MoteButton
            variant="secondary"
            icon={<Cpu size={14} />}
            onClick={() => onOpenEngines(MainRouteIds.engines)}
          >
            前往引擎中心管理
          </MoteButton>
        </div>
      </MoteCard>

      <div>
        <div className="mb-3 text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
          本工坊绑定的权威开源内核（可提前拉取或自动复用本机已有安装）
        </div>
        <div
          className="grid gap-3"
          style={{ gridTemplateColumns: "repeat(auto-fill, minmax(300px, 1fr))" }}
        >
          {matched.map((item) => {
            const isReady = item.status === "ready" || item.status === "builtin";
            return (
              <MoteCard key={item.spec.id} className="flex flex-col justify-between gap-3 p-4">
                <div>
                  <div className="flex items-center justify-between gap-2">
                    <span className="truncate text-[14px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                      {item.spec.name}
                    </span>
                    <MoteBadge tone={isReady ? "success" : "neutral"} dot>
                      {item.status === "builtin"
                        ? "已内置"
                        : item.status === "ready"
                          ? item.source === "system_path"
                            ? "本机复用"
                            : "已安装"
                          : item.status === "installing"
                            ? "安装中"
                            : `~${item.spec.approxSizeMB} MB`}
                    </MoteBadge>
                  </div>
                  <p className="mt-1.5 text-xs leading-5" style={{ color: "var(--mote-text-secondary)" }}>
                    {item.spec.summary}
                  </p>
                </div>

                <div className="flex items-center justify-between gap-2 pt-1">
                  <span className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    协议：{item.spec.license}
                  </span>
                  {isReady ? (
                    <span className="inline-flex items-center gap-1 text-xs font-medium" style={{ color: "var(--mote-success)" }}>
                      <CheckCircle2 size={14} />
                      已就绪
                    </span>
                  ) : item.canInstallAuto ? (
                    <MoteButton
                      size="sm"
                      variant="primary"
                      icon={<Download size={13} />}
                      disabled={item.status === "installing"}
                      onClick={() => onInstallEngine(item.spec.id)}
                    >
                      {item.status === "installing" ? "拉取中..." : "一键预装"}
                    </MoteButton>
                  ) : (
                    <MoteButton
                      size="sm"
                      variant="secondary"
                      icon={<ExternalLink size={13} />}
                      onClick={() =>
                        onOpenEngines(MainRouteIds.engines, { highlightEngineId: item.spec.id })
                      }
                    >
                      绑定路径
                    </MoteButton>
                  )}
                </div>
              </MoteCard>
            );
          })}
        </div>
      </div>
    </div>
  );
};
