import React, { useEffect, useRef, useState } from "react";
import { Plus, Save, X } from "lucide-react";
import type { AIHubConfigPreset } from "./AIHubState";

export interface ConfigPresetBarProps {
  readonly presets: readonly AIHubConfigPreset[];
  readonly activePresetId: string;
  readonly isDirty: boolean;
  readonly onSelectPreset: (presetId: string) => void;
  readonly onSavePreset: (name: string, overwriteId?: string) => void;
  readonly onDeletePreset?: (presetId: string) => void;
}

export const ConfigPresetBar: React.FC<ConfigPresetBarProps> = ({
  presets,
  activePresetId,
  isDirty,
  onSelectPreset,
  onSavePreset,
  onDeletePreset,
}) => {
  const [creating, setCreating] = useState(false);
  const [draftName, setDraftName] = useState("");
  const inputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    if (creating) {
      inputRef.current?.focus();
    }
  }, [creating]);

  const activePreset = activePresetId ? presets.find((p) => p.id === activePresetId) : undefined;

  const submitNew = () => {
    const clean = draftName.trim();
    if (!clean) return;
    onSavePreset(clean);
    setDraftName("");
    setCreating(false);
  };

  return (
    <div className="flex flex-col gap-1.5" data-testid="config-preset-bar">
      <div className="flex items-center justify-between gap-2">
        <span className="text-[11px] font-semibold" style={{ color: "var(--mote-text-secondary)" }}>
          配置方案
        </span>
        <div className="flex shrink-0 items-center gap-1.5">
          {activePreset && isDirty && (
            <button
              type="button"
              data-testid="config-preset-save-current"
              onClick={() => onSavePreset(activePreset.name, activePreset.id)}
              className="mote-focus-ring inline-flex h-5 items-center gap-1 rounded-[6px] px-2 text-[10px] font-semibold cursor-pointer transition-opacity hover:opacity-90"
              style={{ backgroundColor: "var(--mote-accent)", color: "#fff" }}
            >
              <Save size={10} />
              <span>保存</span>
            </button>
          )}
          <button
            type="button"
            data-testid="config-preset-new-trigger"
            onClick={() => {
              setCreating((v) => !v);
              setDraftName("");
            }}
            className="mote-focus-ring inline-flex h-5 items-center gap-0.5 rounded-[6px] px-1.5 text-[10px] font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
            style={{ color: "var(--mote-accent)", border: "1px solid var(--mote-border)" }}
          >
            <Plus size={10} />
            <span>另存方案</span>
          </button>
        </div>
      </div>

      {/* 方案切换 Tabs */}
      <div
        role="tablist"
        aria-label="已保存配置方案"
        data-testid="config-preset-tabs"
        className="flex flex-wrap items-center gap-1"
      >
        <button
          type="button"
          role="tab"
          aria-selected={!activePresetId}
          data-testid="config-preset-tab-default"
          onClick={() => onSelectPreset("")}
          className="mote-focus-ring inline-flex h-6 items-center rounded-[7px] px-2 text-[11px] font-medium cursor-pointer transition-colors"
          style={{
            backgroundColor: !activePresetId ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
            color: !activePresetId ? "var(--mote-accent)" : "var(--mote-text-secondary)",
            border: !activePresetId ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
          }}
        >
          默认
        </button>

        {presets.map((p) => {
          const active = activePresetId === p.id;
          return (
            <div
              key={p.id}
              role="tab"
              aria-selected={active}
              data-testid={`config-preset-tab-${p.id}`}
              onClick={() => onSelectPreset(p.id)}
              onKeyDown={(e) => {
                if (e.key === "Enter" || e.key === " ") {
                  e.preventDefault();
                  onSelectPreset(p.id);
                }
              }}
              tabIndex={0}
              className="mote-focus-ring inline-flex h-6 max-w-[132px] items-center gap-1 rounded-[7px] pl-2 pr-1 text-[11px] font-medium cursor-pointer transition-colors"
              style={{
                backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                border: active ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
              }}
            >
              <span className="truncate">{p.name}</span>
              {active && isDirty && (
                <span
                  data-testid={`config-preset-dirty-${p.id}`}
                  title="当前修改尚未保存"
                  className="h-1.5 w-1.5 shrink-0 rounded-full"
                  style={{ backgroundColor: "var(--mote-warning)" }}
                />
              )}
              {onDeletePreset && (
                <button
                  type="button"
                  data-testid={`config-preset-delete-${p.id}`}
                  title={`删除方案 ${p.name}`}
                  aria-label={`删除方案 ${p.name}`}
                  onClick={(e) => {
                    e.stopPropagation();
                    onDeletePreset(p.id);
                  }}
                  className="inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-full opacity-60 cursor-pointer hover:bg-black/10 hover:opacity-100"
                >
                  <X size={10} />
                </button>
              )}
            </div>
          );
        })}
      </div>

      {/* 新建保存方案行 */}
      {creating && (
        <div className="flex items-center gap-1.5 pt-0.5">
          <input
            ref={inputRef}
            type="text"
            data-testid="config-preset-name-input"
            value={draftName}
            maxLength={24}
            placeholder="输入方案名称，如：主力付费"
            onChange={(e) => setDraftName(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                submitNew();
              } else if (e.key === "Escape") {
                e.stopPropagation();
                setCreating(false);
                setDraftName("");
              }
            }}
            className="h-7 min-w-0 flex-1 rounded-[7px] px-2 text-[11px] outline-none"
            style={{
              backgroundColor: "var(--mote-surface-subtle)",
              color: "var(--mote-text-primary)",
              border: "1px solid var(--mote-accent)",
            }}
          />
          <button
            type="button"
            data-testid="config-preset-save-confirm"
            disabled={!draftName.trim()}
            onClick={submitNew}
            className="h-7 shrink-0 rounded-[7px] px-2.5 text-[11px] font-semibold cursor-pointer disabled:opacity-45"
            style={{ backgroundColor: "var(--mote-accent)", color: "#fff" }}
          >
            保存
          </button>
          <button
            type="button"
            onClick={() => {
              setCreating(false);
              setDraftName("");
            }}
            className="h-7 shrink-0 rounded-[7px] px-2 text-[11px] cursor-pointer"
            style={{ color: "var(--mote-text-tertiary)", border: "1px solid var(--mote-border)" }}
          >
            取消
          </button>
        </div>
      )}
    </div>
  );
};
