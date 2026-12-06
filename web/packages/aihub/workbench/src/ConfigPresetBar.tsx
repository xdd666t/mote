import React, { useEffect, useRef, useState } from "react";
import { Check, Plus, Save, Settings2, Trash2 } from "lucide-react";
import type { AIHubConfigPreset } from "@mote/aihub-core";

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
  const [managing, setManaging] = useState(false);
  const [pendingDeleteId, setPendingDeleteId] = useState<string | null>(null);
  const inputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    if (creating) {
      inputRef.current?.focus();
    }
  }, [creating]);

  useEffect(() => {
    if (presets.length === 0) {
      if (managing) setManaging(false);
      if (pendingDeleteId) setPendingDeleteId(null);
      return;
    }
    if (pendingDeleteId && !presets.some((p) => p.id === pendingDeleteId)) {
      setPendingDeleteId(null);
    }
  }, [presets, managing, pendingDeleteId]);

  const activePreset = activePresetId ? presets.find((p) => p.id === activePresetId) : undefined;
  const pendingDeletePreset = pendingDeleteId ? presets.find((p) => p.id === pendingDeleteId) : undefined;
  const canManage = Boolean(onDeletePreset && presets.length > 0);

  const submitNew = () => {
    const clean = draftName.trim();
    if (!clean) return;
    onSavePreset(clean);
    setDraftName("");
    setCreating(false);
  };

  const enterManage = () => {
    setCreating(false);
    setDraftName("");
    setPendingDeleteId(null);
    setManaging(true);
  };

  const exitManage = () => {
    setManaging(false);
    setPendingDeleteId(null);
  };

  const confirmDelete = () => {
    if (!pendingDeletePreset || !onDeletePreset) return;
    onDeletePreset(pendingDeletePreset.id);
    setPendingDeleteId(null);
  };

  return (
    <div className="flex flex-col gap-1.5" data-testid="config-preset-bar">
      <div className="flex items-center justify-between gap-2">
        <span className="text-[11px] font-semibold" style={{ color: "var(--mote-text-secondary)" }}>
          {managing ? "管理配置方案" : "配置方案"}
        </span>
        <div className="flex shrink-0 items-center gap-1.5">
          {managing ? (
            <button
              type="button"
              data-testid="config-preset-manage-done"
              onClick={exitManage}
              className="mote-focus-ring inline-flex h-5 items-center gap-1 rounded-[6px] px-2 text-[10px] font-semibold cursor-pointer transition-opacity hover:opacity-90"
              style={{ backgroundColor: "var(--mote-accent)", color: "#fff" }}
            >
              <Check size={10} />
              <span>退出管理</span>
            </button>
          ) : (
            <>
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
              {canManage && (
                <button
                  type="button"
                  data-testid="config-preset-manage-trigger"
                  onClick={enterManage}
                  className="mote-focus-ring inline-flex h-5 items-center gap-0.5 rounded-[6px] px-1.5 text-[10px] font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
                  style={{ color: "var(--mote-text-secondary)", border: "1px solid var(--mote-border)" }}
                >
                  <Settings2 size={10} />
                  <span>管理</span>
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
            </>
          )}
        </div>
      </div>

      {/* 方案切换 Tabs（平时绝不显示删除叉号，进入管理态后才可触发二次确认删除） */}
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
          disabled={managing}
          title={managing ? "默认方案不可删除" : undefined}
          data-testid="config-preset-tab-default"
          onClick={() => {
            if (!managing) onSelectPreset("");
          }}
          className={`mote-focus-ring inline-flex h-6 items-center rounded-[7px] px-2 text-[11px] font-medium transition-colors ${
            managing ? "cursor-default opacity-50" : "cursor-pointer"
          }`}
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
          const confirming = pendingDeleteId === p.id;
          if (!managing) {
            return (
              <button
                key={p.id}
                type="button"
                role="tab"
                aria-selected={active}
                data-testid={`config-preset-tab-${p.id}`}
                onClick={() => onSelectPreset(p.id)}
                className="mote-focus-ring inline-flex h-6 max-w-[132px] items-center gap-1 rounded-[7px] px-2 text-[11px] font-medium cursor-pointer transition-colors"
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
              </button>
            );
          }

          return (
            <div
              key={p.id}
              data-testid={`config-preset-manage-item-${p.id}`}
              className="inline-flex h-6 max-w-[144px] items-center gap-1 rounded-[7px] pl-2 pr-1 text-[11px] font-medium transition-colors"
              style={{
                backgroundColor: confirming ? "var(--mote-danger-soft)" : "var(--mote-surface-subtle)",
                color: confirming ? "var(--mote-danger)" : "var(--mote-text-primary)",
                border: confirming ? "1px solid var(--mote-danger)" : "1px dashed var(--mote-border)",
              }}
            >
              <span className="truncate">{p.name}</span>
              {onDeletePreset && (
                <button
                  type="button"
                  data-testid={`config-preset-delete-${p.id}`}
                  title={`删除方案 ${p.name}`}
                  aria-label={`删除方案 ${p.name}`}
                  onClick={() => setPendingDeleteId(p.id)}
                  className="mote-focus-ring inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-[5px] cursor-pointer transition-colors hover:bg-[var(--mote-danger-soft)]"
                  style={{ color: "var(--mote-danger)" }}
                >
                  <Trash2 size={10} />
                </button>
              )}
            </div>
          );
        })}
      </div>

      {/* 管理态二次确认删除栏 */}
      {managing && pendingDeletePreset && (
        <div
          data-testid="config-preset-delete-confirm-bar"
          className="flex items-center justify-between gap-2 rounded-[8px] px-2.5 py-1.5 text-[11px]"
          style={{
            backgroundColor: "var(--mote-danger-soft)",
            border: "1px solid var(--mote-danger)",
            color: "var(--mote-danger)",
          }}
        >
          <span className="min-w-0 truncate font-medium">确认删除方案「{pendingDeletePreset.name}」？</span>
          <div className="flex shrink-0 items-center gap-1">
            <button
              type="button"
              data-testid="config-preset-delete-confirm"
              onClick={confirmDelete}
              className="mote-focus-ring h-6 rounded-[6px] px-2 text-[10px] font-semibold cursor-pointer transition-opacity hover:opacity-90"
              style={{ backgroundColor: "var(--mote-danger)", color: "#fff" }}
            >
              确认删除
            </button>
            <button
              type="button"
              data-testid="config-preset-delete-cancel"
              onClick={() => setPendingDeleteId(null)}
              className="mote-focus-ring h-6 rounded-[6px] px-2 text-[10px] font-medium cursor-pointer"
              style={{
                backgroundColor: "var(--mote-surface)",
                color: "var(--mote-text-secondary)",
                border: "1px solid var(--mote-border)",
              }}
            >
              取消
            </button>
          </div>
        </div>
      )}

      {/* 新建保存方案行 */}
      {!managing && creating && (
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
