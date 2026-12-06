import React from "react";
import { Download, Plus } from "lucide-react";
import { MoteButton } from "@mote/core-design-system";
import { PlatformBrandIcon, type PlatformDescriptor } from "@mote/ai-sdk";

export const AIEmptyState: React.FC<{
  readonly descriptor: PlatformDescriptor;
  readonly filtered?: boolean;
  readonly onResetFilter?: () => void;
  readonly onImportLocal?: () => void;
  readonly onOpenImport?: () => void;
}> = ({ descriptor, filtered, onResetFilter, onImportLocal, onOpenImport }) => (
  <div
    data-testid="ai-empty-state"
    className="flex flex-col items-center justify-center gap-3 rounded-[16px] px-6 py-12 text-center"
    style={{
      backgroundColor: "var(--mote-surface)",
      border: "1px dashed var(--mote-border-strong)",
    }}
  >
    <div
      className="flex h-11 w-11 items-center justify-center rounded-[12px]"
      style={{
        backgroundColor: "var(--mote-surface-subtle)",
        color: descriptor.brandColorLight,
      }}
    >
      <PlatformBrandIcon platformId={descriptor.id} descriptor={descriptor} size={22} />
    </div>
    <div className="flex flex-col gap-1">
      <div className="text-sm font-semibold" style={{ color: "var(--mote-text-primary)" }}>
        {filtered ? "没有匹配当前筛选条件的账号" : `尚未添加 ${descriptor.displayName} 账号`}
      </div>
      <div className="max-w-md text-xs leading-5" style={{ color: "var(--mote-text-tertiary)" }}>
        {filtered
          ? "尝试清空搜索关键字或放宽分组、套餐与健康度筛选条件。"
          : descriptor.subtitle}
      </div>
    </div>
    <div className="mt-1 flex flex-wrap items-center justify-center gap-2">
      {filtered ? (
        onResetFilter && (
          <MoteButton size="sm" variant="secondary" onClick={onResetFilter}>
            重置筛选
          </MoteButton>
        )
      ) : (
        <>
          {onImportLocal && (
            <MoteButton size="sm" variant="secondary" icon={<Download size={13} />} onClick={onImportLocal}>
              从本机导入
            </MoteButton>
          )}
          {onOpenImport && (
            <MoteButton size="sm" variant="primary" icon={<Plus size={13} />} onClick={onOpenImport}>
              添加账号
            </MoteButton>
          )}
        </>
      )}
    </div>
  </div>
);

export const AILoadingSkeleton: React.FC = () => (
  <div className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3" data-testid="ai-loading-skeleton">
    {[0, 1, 2].map((i) => (
      <div
        key={i}
        className="h-44 animate-pulse rounded-[14px]"
        style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
      />
    ))}
  </div>
);
