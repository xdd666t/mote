import React, { useEffect, useRef, useState } from "react";
import { BellRing, CalendarCheck2, Layers, Search, Users, X } from "lucide-react";
import { MoteIconButton } from "@mote/core-design-system";
import type { PlatformSubTab } from "./AIHubState";
import type { RegionFilterValue } from "./types";

export interface PlatformSubTabContext {
  readonly activeSubTab: PlatformSubTab;
  readonly accountsCount: number;
  readonly instancesCount: number;
  readonly wakeupCount: number;
  readonly onChangeSubTab: (tab: PlatformSubTab) => void;
}

export interface RegionFilterContext {
  readonly value: RegionFilterValue;
  readonly cnCount: number;
  readonly globalCount: number;
  readonly onChange: (value: RegionFilterValue) => void;
}

export interface WorkBuddyCheckinContext {
  readonly busy: boolean;
  readonly label?: string;
  readonly testId?: string;
  readonly onCheckinAll: () => void;
}

export const RegionFilterPill: React.FC<{ readonly context: RegionFilterContext }> = ({ context }) => (
  <div
    data-testid="aihub-region-filter"
    role="group"
    aria-label="区域渠道筛选"
    className="inline-flex h-8 shrink-0 items-center gap-0.5 rounded-[9px] p-0.5"
    style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
  >
    {(
      [
        { id: "all", label: "全部" },
        { id: "cn", label: `国内 ${context.cnCount}` },
        { id: "global", label: `国际 ${context.globalCount}` },
      ] as readonly { id: RegionFilterValue; label: string }[]
    ).map((opt) => {
      const active = context.value === opt.id;
      return (
        <button
          key={opt.id}
          type="button"
          data-testid={`region-filter-${opt.id}`}
          aria-pressed={active}
          onClick={() => context.onChange(opt.id)}
          className="mote-focus-ring inline-flex h-[26px] shrink-0 items-center rounded-[7px] px-2 text-[11px] font-medium whitespace-nowrap cursor-pointer transition-colors"
          style={{
            backgroundColor: active ? "var(--mote-surface)" : "transparent",
            color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
            boxShadow: active ? "var(--mote-shadow-pill)" : "none",
          }}
        >
          {opt.label}
        </button>
      );
    })}
  </div>
);

export const PlatformSubTabs: React.FC<{ readonly context: PlatformSubTabContext }> = ({ context }) => (
  <div
    data-testid="aihub-platform-subtabs"
    className="inline-flex h-8 shrink-0 items-center gap-0.5 rounded-[9px] p-0.5"
    style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
  >
    {(
      [
        { id: "accounts", label: "账号", icon: <Users size={11} /> },
        { id: "instances", label: "多开", icon: <Layers size={11} /> },
        { id: "automation", label: "守护", icon: <BellRing size={11} /> },
      ] as readonly { id: PlatformSubTab; label: string; icon: React.ReactNode }[]
    ).map((tab) => {
      const active = context.activeSubTab === tab.id;
      return (
        <button
          key={tab.id}
          type="button"
          data-testid={`platform-subtab-${tab.id}`}
          onClick={() => context.onChangeSubTab(tab.id)}
          className="mote-focus-ring inline-flex h-[26px] shrink-0 items-center gap-1 rounded-[7px] px-2 text-[11px] font-medium whitespace-nowrap cursor-pointer transition-colors"
          style={{
            backgroundColor: active ? "var(--mote-surface)" : "transparent",
            color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
            boxShadow: active ? "var(--mote-shadow-pill)" : "none",
          }}
        >
          {tab.icon}
          <span>{tab.label}</span>
        </button>
      );
    })}
  </div>
);

export const WorkBuddyCheckinAllButton: React.FC<{ readonly context: WorkBuddyCheckinContext }> = ({ context }) => (
  <button
    type="button"
    data-testid={context.testId ?? "ai-checkin-all"}
    disabled={context.busy}
    onClick={context.onCheckinAll}
    className="mote-focus-ring inline-flex h-8 shrink-0 items-center gap-1 rounded-[9px] px-2.5 text-xs font-medium whitespace-nowrap cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)] disabled:opacity-50"
    style={{
      backgroundColor: "var(--mote-surface-subtle)",
      color: "var(--mote-text-secondary)",
      border: "1px solid var(--mote-border)",
    }}
  >
    <CalendarCheck2 size={13} />
    {context.label ?? "全签"}
  </button>
);

export const ToolbarSearchPopover: React.FC<{
  readonly value: string;
  readonly onChange: (value: string) => void;
}> = ({ value, onChange }) => {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement | null>(null);
  const inputRef = useRef<HTMLInputElement | null>(null);
  const hasQuery = value.trim().length > 0;

  useEffect(() => {
    if (!open) return;
    inputRef.current?.focus();
    const onDown = (e: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  return (
    <div className="relative shrink-0" ref={rootRef}>
      <MoteIconButton
        data-testid="ai-search-trigger"
        title={hasQuery ? `当前搜索：${value.trim()}（点击编辑）` : "搜索账号、套餐、标签或备注"}
        aria-label="搜索 AI 账号"
        aria-expanded={open}
        aria-haspopup="dialog"
        active={open || hasQuery}
        onClick={() => setOpen((v) => !v)}
      >
        <Search size={14} />
      </MoteIconButton>

      {open && (
        <div
          role="dialog"
          aria-label="搜索 AI 账号"
          data-testid="ai-search-popover"
          className="mote-animate-panel absolute right-0 top-10 z-50 flex w-[288px] max-w-[88vw] flex-col gap-2 rounded-[12px] p-2.5"
          style={{
            backgroundColor: "var(--mote-surface)",
            border: "1px solid var(--mote-border)",
            boxShadow: "var(--mote-shadow-float)",
          }}
        >
          <div
            className="relative flex h-8 items-center rounded-[9px] px-2.5 transition-colors focus-within:border-[var(--mote-accent)]"
            style={{
              backgroundColor: "var(--mote-surface-subtle)",
              border: "1px solid var(--mote-border)",
            }}
          >
            <Search size={13} className="mr-2 shrink-0" style={{ color: "var(--mote-text-tertiary)" }} />
            <input
              ref={inputRef}
              type="text"
              data-testid="ai-search-input"
              value={value}
              aria-label="搜索 AI 账号"
              onChange={(e) => onChange(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") setOpen(false);
              }}
              placeholder="搜索账号、套餐、标签或备注..."
              className="h-full min-w-0 flex-1 bg-transparent text-xs outline-none placeholder:text-[var(--mote-text-tertiary)]"
              style={{ color: "var(--mote-text-primary)" }}
            />
            {value && (
              <button
                type="button"
                data-testid="ai-search-clear"
                aria-label="清空搜索"
                onClick={() => {
                  onChange("");
                  inputRef.current?.focus();
                }}
                className="ml-1 inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-full cursor-pointer hover:bg-[var(--mote-border)]"
                style={{ color: "var(--mote-text-tertiary)" }}
              >
                <X size={10} />
              </button>
            )}
          </div>
          <div className="flex items-center justify-between px-0.5 text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
            <span>支持邮箱、套餐、标签或备注</span>
            <span>Enter / Esc 关闭</span>
          </div>
        </div>
      )}
    </div>
  );
};
