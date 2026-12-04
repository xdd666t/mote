import React, { useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { pinyin } from "pinyin-pro";
import { ArrowRight, Cpu, Power, Search, Terminal } from "lucide-react";
import { MoteRoutes, type MainRouteId } from "@mote/core-navigation";
import { MoteBadge } from "@mote/core-design-system";

interface PaletteItem {
  readonly id: string;
  readonly label: string;
  readonly description: string;
  readonly category: string;
  readonly searchable: string;
  readonly run: () => void;
}

function buildSearchableText(label: string, desc: string, keywords: readonly string[]): string {
  const pyFull = pinyin(label, { toneType: "none", type: "array" }).join("");
  const pyInitial = pinyin(label, { pattern: "first", toneType: "none", type: "array" }).join("");
  return `${label} ${desc} ${keywords.join(" ")} ${pyFull} ${pyInitial}`.toLowerCase();
}

export const CommandPaletteDialog: React.FC<{
  readonly open: boolean;
  readonly proxyRunning: boolean;
  readonly onClose: () => void;
  readonly onNavigate: (route: MainRouteId) => void;
  readonly onToggleProxy: () => void;
  readonly onOpenJobs: () => void;
}> = ({ open, proxyRunning, onClose, onNavigate, onToggleProxy, onOpenJobs }) => {
  const [query, setQuery] = useState("");
  const [selectedIndex, setSelectedIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement | null>(null);

  const allItems = useMemo<PaletteItem[]>(() => {
    const routeItems: PaletteItem[] = MoteRoutes.map((r) => ({
      id: `route:${r.id}`,
      label: r.label,
      description: r.description,
      category: r.phaseStatus === "live" ? "工坊" : "路线图",
      searchable: buildSearchableText(r.label, r.description, r.keywords),
      run: () => {
        onNavigate(r.id);
        onClose();
      },
    }));

    const quickActions: PaletteItem[] = [
      {
        id: "action:toggle-proxy",
        label: proxyRunning ? "停止本地 AI 代理网关" : "启动本地 AI 代理网关",
        description: "立即切换 127.0.0.1 本地多账号故障转移网关状态",
        category: "快捷动作",
        searchable: buildSearchableText("启停本地AI代理网关", "proxy gateway start stop", ["proxy", "ai", "dl"]),
        run: () => {
          onToggleProxy();
          onClose();
        },
      },
      {
        id: "action:open-jobs",
        label: "打开后台任务队列",
        description: "查看正在进行的引擎下载与本地批处理任务进度",
        category: "快捷动作",
        searchable: buildSearchableText("打开后台任务队列", "jobs tasks progress", ["job", "task", "rw"]),
        run: () => {
          onOpenJobs();
          onClose();
        },
      },
    ];
    return [...quickActions, ...routeItems];
  }, [proxyRunning, onNavigate, onClose, onToggleProxy, onOpenJobs]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return allItems;
    return allItems.filter((item) => item.searchable.includes(q));
  }, [allItems, query]);

  useEffect(() => {
    if (!open) return;
    setQuery("");
    setSelectedIndex(0);
    const t = setTimeout(() => inputRef.current?.focus(), 20);
    return () => clearTimeout(t);
  }, [open]);

  useEffect(() => {
    setSelectedIndex(0);
  }, [query]);

  if (!open || typeof document === "undefined") return null;

  return createPortal(
    <div
      role="dialog"
      aria-modal="true"
      aria-label="全局命令面板"
      data-testid="command-palette-dialog"
      className="mote-animate-fade fixed inset-0 z-[940] flex items-start justify-center pt-[12vh] px-4"
      style={{ backgroundColor: "rgba(14, 18, 27, 0.48)" }}
      onMouseDown={onClose}
    >
      <div
        className="mote-animate-panel flex w-full max-w-[560px] flex-col overflow-hidden rounded-[12px] shadow-2xl"
        style={{
          backgroundColor: "var(--mote-surface)",
          border: "1px solid var(--mote-border)",
          maxHeight: "min(480px, 72vh)",
        }}
        onMouseDown={(e) => e.stopPropagation()}
        onKeyDown={(e) => {
          if (e.key === "Escape") {
            e.preventDefault();
            onClose();
          } else if (e.key === "ArrowDown") {
            e.preventDefault();
            setSelectedIndex((i) => (filtered.length > 0 ? (i + 1) % filtered.length : 0));
          } else if (e.key === "ArrowUp") {
            e.preventDefault();
            setSelectedIndex((i) => (filtered.length > 0 ? (i - 1 + filtered.length) % filtered.length : 0));
          } else if (e.key === "Enter" && filtered[selectedIndex]) {
            e.preventDefault();
            filtered[selectedIndex].run();
          }
        }}
      >
        <div
          className="flex h-12 items-center gap-2.5 px-4 shrink-0"
          style={{ borderBottom: "1px solid var(--mote-border)" }}
        >
          <Search size={16} style={{ color: "var(--mote-text-tertiary)" }} />
          <input
            ref={inputRef}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="搜索工坊、开源引擎或快捷动作（支持拼音首字母，如 ed / yq）..."
            className="h-full flex-1 bg-transparent text-[14px] outline-none"
            style={{ color: "var(--mote-text-primary)" }}
          />
          <kbd
            className="rounded px-1.5 py-0.5 text-[11px] font-mono"
            style={{
              backgroundColor: "var(--mote-surface-subtle)",
              color: "var(--mote-text-tertiary)",
            }}
          >
            ESC
          </kbd>
        </div>

        <div className="flex-1 overflow-y-auto p-2">
          {filtered.length === 0 ? (
            <div className="py-10 text-center text-[13px]" style={{ color: "var(--mote-text-tertiary)" }}>
              未匹配到相关命令或工坊
            </div>
          ) : (
            filtered.map((item, idx) => {
              const active = idx === selectedIndex;
              return (
                <button
                  key={item.id}
                  type="button"
                  onMouseEnter={() => setSelectedIndex(idx)}
                  onClick={item.run}
                  className="flex w-full items-center justify-between gap-3 rounded-[8px] px-3 py-2.5 text-left cursor-pointer transition-colors"
                  style={{
                    backgroundColor: active ? "var(--mote-accent-soft)" : "transparent",
                  }}
                >
                  <div className="flex min-w-0 items-center gap-2.5">
                    <span
                      className="flex h-7 w-7 shrink-0 items-center justify-center rounded-[7px]"
                      style={{
                        backgroundColor: active ? "var(--mote-accent)" : "var(--mote-surface-subtle)",
                        color: active ? "var(--mote-on-accent)" : "var(--mote-text-secondary)",
                      }}
                    >
                      {item.id.startsWith("action:toggle") ? (
                        <Power size={14} />
                      ) : item.id.includes("engines") ? (
                        <Cpu size={14} />
                      ) : (
                        <Terminal size={14} />
                      )}
                    </span>
                    <div className="min-w-0">
                      <div className="truncate text-[13px] font-medium" style={{ color: "var(--mote-text-primary)" }}>
                        {item.label}
                      </div>
                      <div className="truncate text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                        {item.description}
                      </div>
                    </div>
                  </div>
                  <div className="flex items-center gap-2 shrink-0">
                    <MoteBadge tone={item.category === "路线图" ? "neutral" : "accent"}>
                      {item.category}
                    </MoteBadge>
                    {active && <ArrowRight size={14} style={{ color: "var(--mote-accent)" }} />}
                  </div>
                </button>
              );
            })
          )}
        </div>
      </div>
    </div>,
    document.body,
  );
};
