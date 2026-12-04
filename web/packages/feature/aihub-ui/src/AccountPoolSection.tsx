import React, { useEffect, useState } from "react";
import {
  DndContext,
  PointerSensor,
  closestCenter,
  useSensor,
  useSensors,
  type DragEndEvent,
} from "@dnd-kit/core";
import {
  SortableContext,
  arrayMove,
  rectSortingStrategy,
  useSortable,
} from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { Clock, Edit3, Plus, RotateCcw, Trash2 } from "lucide-react";
import { formatCountdown } from "@mote/core-foundation";
import type { AccountEntry } from "@mote/domain";
import {
  MoteBadge,
  MoteButton,
  MoteCard,
  MoteProgressBar,
  MoteSwitch,
} from "@mote/core-design-system";

const SortableAccountCard: React.FC<{
  readonly account: AccountEntry;
  readonly nowMs: number;
  readonly onToggle: (enabled: boolean) => void;
  readonly onEdit: () => void;
  readonly onDelete: () => void;
  readonly onResetCooldown: () => void;
}> = ({ account, nowMs, onToggle, onEdit, onDelete, onResetCooldown }) => {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id: account.id,
  });

  const inCooldown = account.status === "cooldown" && account.cooldownUntil > nowMs;
  const quotaTone = (pct: number) =>
    pct <= 15 ? "danger" : pct <= 40 ? "warning" : "success";

  return (
    <div
      ref={setNodeRef}
      style={{
        transform: CSS.Transform.toString(transform),
        transition,
        opacity: isDragging ? 0.65 : 1,
        zIndex: isDragging ? 30 : "auto",
      }}
      {...attributes}
      {...listeners}
      className="cursor-grab active:cursor-grabbing"
    >
      <MoteCard className="flex flex-col justify-between gap-3 p-4">
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <span className="truncate text-[14px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                {account.name}
              </span>
            </div>
            <div className="mt-1 flex flex-wrap items-center gap-1.5">
              <MoteBadge tone="accent">{account.provider.toUpperCase()}</MoteBadge>
              <MoteBadge
                tone={
                  !account.enabled
                    ? "neutral"
                    : inCooldown
                      ? "warning"
                      : "success"
                }
                dot
              >
                {!account.enabled
                  ? "已停用"
                  : inCooldown
                    ? `冷却中 ${formatCountdown(account.cooldownUntil, nowMs)}`
                    : "就绪"}
              </MoteBadge>
              {account.authMode === "oauth_cli" && (
                <MoteBadge tone="neutral">OAuth</MoteBadge>
              )}
            </div>
          </div>

          <div onPointerDown={(e) => e.stopPropagation()}>
            <MoteSwitch
              checked={account.enabled}
              ariaLabel={`启用账号 ${account.name}`}
              onChange={onToggle}
            />
          </div>
        </div>

        {/* 双窗口实时额度条 */}
        <div className="flex flex-col gap-2">
          <div>
            <div className="mb-1 flex items-center justify-between text-[11px]">
              <span style={{ color: "var(--mote-text-secondary)" }}>5 小时窗口余量</span>
              <span className="flex items-center gap-1.5 font-mono">
                <strong style={{ color: "var(--mote-text-primary)" }}>
                  {Math.round(account.quotaWindow5h)}%
                </strong>
                {account.reset5hAt > nowMs && (
                  <span className="inline-flex items-center gap-0.5" style={{ color: "var(--mote-text-tertiary)" }}>
                    <Clock size={10} />
                    {formatCountdown(account.reset5hAt, nowMs)}
                  </span>
                )}
              </span>
            </div>
            <MoteProgressBar percent={account.quotaWindow5h} tone={quotaTone(account.quotaWindow5h)} height={5} />
          </div>

          <div>
            <div className="mb-1 flex items-center justify-between text-[11px]">
              <span style={{ color: "var(--mote-text-secondary)" }}>周额度余量</span>
              <span className="font-mono font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                {Math.round(account.quotaWeekly)}%
              </span>
            </div>
            <MoteProgressBar percent={account.quotaWeekly} tone={quotaTone(account.quotaWeekly)} height={5} />
          </div>
        </div>

        {account.lastError && (
          <div
            className="truncate rounded-[6px] px-2 py-1 text-[11px]"
            title={account.lastError}
            style={{ backgroundColor: "var(--mote-danger-soft)", color: "var(--mote-danger)" }}
          >
            {account.lastError}
          </div>
        )}

        <div
          className="flex items-center justify-between gap-2 pt-2.5 text-[11px]"
          style={{ borderTop: "1px solid var(--mote-border)", color: "var(--mote-text-tertiary)" }}
          onPointerDown={(e) => e.stopPropagation()}
        >
          <span className="truncate font-mono">
            请求 {account.requestCount} · 切号 {account.failoverCount}
          </span>
          <div className="flex items-center gap-1 shrink-0">
            {inCooldown && (
              <MoteButton size="sm" variant="ghost" icon={<RotateCcw size={12} />} onClick={onResetCooldown}>
                解冷
              </MoteButton>
            )}
            <MoteButton size="sm" variant="ghost" icon={<Edit3 size={12} />} onClick={onEdit}>
              编辑
            </MoteButton>
            <MoteButton size="sm" variant="danger" icon={<Trash2 size={12} />} onClick={onDelete} aria-label="删除账号" />
          </div>
        </div>
      </MoteCard>
    </div>
  );
};

export const AccountPoolSection: React.FC<{
  readonly accounts: readonly AccountEntry[];
  readonly onAdd: () => void;
  readonly onEdit: (account: AccountEntry) => void;
  readonly onDelete: (id: string) => void;
  readonly onToggle: (id: string, enabled: boolean) => void;
  readonly onResetCooldown: (id: string) => void;
  readonly onReorder: (orderedIds: string[]) => void;
}> = ({ accounts, onAdd, onEdit, onDelete, onToggle, onResetCooldown, onReorder }) => {
  const [nowMs, setNowMs] = useState(() => Date.now());
  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 6 } }));

  useEffect(() => {
    const timer = setInterval(() => setNowMs(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);

  const handleDragEnd = (event: DragEndEvent) => {
    const { active, over } = event;
    if (!over || active.id === over.id) return;
    const oldIdx = accounts.findIndex((a) => a.id === active.id);
    const newIdx = accounts.findIndex((a) => a.id === over.id);
    if (oldIdx < 0 || newIdx < 0) return;
    const reordered = arrayMove([...accounts], oldIdx, newIdx).map((a) => a.id);
    onReorder(reordered);
  };

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-xs" style={{ color: "var(--mote-text-secondary)" }}>
          直接拖拽卡片调整故障转移顺位（遇 429 / 5xx 自动切换至下一就绪账号并冷却原账号）
        </span>
        <MoteButton size="sm" variant="primary" icon={<Plus size={14} />} onClick={onAdd} data-testid="add-account-btn">
          添加账号 / API Key
        </MoteButton>
      </div>

      {accounts.length === 0 ? (
        <MoteCard className="flex flex-col items-center justify-center gap-3 py-12 text-center">
          <div className="text-[14px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
            额度池暂无账号
          </div>
          <p className="max-w-[420px] text-xs leading-5" style={{ color: "var(--mote-text-secondary)" }}>
            添加 2 个及以上 Claude / Codex / Gemini / DeepSeek / OpenRouter 账号后，启动本地代理网关即可获得全自动 429 无感故障转移。
          </p>
          <MoteButton variant="primary" icon={<Plus size={14} />} onClick={onAdd}>
            立即添加第一个账号
          </MoteButton>
        </MoteCard>
      ) : (
        <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={handleDragEnd}>
          <SortableContext items={accounts.map((a) => a.id)} strategy={rectSortingStrategy}>
            <div
              className="grid gap-3"
              style={{ gridTemplateColumns: "repeat(auto-fill, minmax(290px, 1fr))" }}
            >
              {accounts.map((acc) => (
                <SortableAccountCard
                  key={acc.id}
                  account={acc}
                  nowMs={nowMs}
                  onToggle={(enabled) => onToggle(acc.id, enabled)}
                  onEdit={() => onEdit(acc)}
                  onDelete={() => onDelete(acc.id)}
                  onResetCooldown={() => onResetCooldown(acc.id)}
                />
              ))}
            </div>
          </SortableContext>
        </DndContext>
      )}
    </div>
  );
};
