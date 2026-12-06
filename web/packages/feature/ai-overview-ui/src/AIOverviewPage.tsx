import React, { useMemo, useState } from "react";
import {
  ArrowRightLeft,
  CalendarCheck2,
  RefreshCw,
  Search,
  Settings2,
  SlidersHorizontal,
  Trash2,
  Upload,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { MoteBadge, MoteButton, MoteInput, showMoteToast } from "@mote/core-design-system";
import { useOptionalMoteNavigation } from "@mote/core-navigation";
import {
  PlatformBrandIcon,
  healthLabel,
  healthTone,
  maskEmailOrIdentity,
  useAIStore,
  useOverviewSnapshot,
} from "@mote/ai-sdk";
import { openPlatformUsageWindow } from "@mote/ai-usage";
import { ProgressBanner } from "@mote/ai-workbench";
import { DashboardOverviewSection } from "./DashboardOverviewSection";

export const AIOverviewPage: React.FC = () => {
  const env = useAppEnvironment();
  const nav = useOptionalMoteNavigation();
  const overview = useOverviewSnapshot();
  const loading = useAIStore((s) => s.loadingOverview);
  const [searchQuery, setSearchQuery] = useState("");

  const busyAccountIds = useAIStore((s) => s.busyAccountIds);
  const progress = useAIStore((s) => s.progress);
  const clearProgress = useAIStore((s) => s.clearProgress);
  const refreshAll = useAIStore((s) => s.refreshAll);
  const switchAccount = useAIStore((s) => s.switchAccount);
  const importLocal = useAIStore((s) => s.importLocal);
  const performCheckinAll = useAIStore((s) => s.performCheckinAll);
  const openDialog = useAIStore((s) => s.openDialog);

  const searchHits = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    if (!q || !overview) return [];
    return overview.platforms.flatMap((p) =>
      p.accounts
        .filter((acc) => acc.searchHaystack.toLowerCase().includes(q) || acc.title.toLowerCase().includes(q))
        .map((acc) => ({ descriptor: p.descriptor, account: acc, isActive: p.activeAccountId === acc.id })),
    );
  }, [overview, searchQuery]);

  if (!overview) {
    return (
      <div
        data-testid="ai-overview-loading"
        className="flex h-64 items-center justify-center text-xs"
        style={{ color: "var(--mote-text-tertiary)" }}
      >
        {loading ? "正在加载 AI 平台总览..." : "暂无 AI 平台数据"}
      </div>
    );
  }

  const privacyMode = overview.globalSettings.privacyMode;
  const checkinPlatforms = overview.platforms.filter((p) => p.descriptor.supportsCheckin && p.summary.total > 0);

  const handleSelectPlatform = (platformId: string) => {
    nav?.navigate(platformId);
  };

  const handleSwitch = async (platformId: string, accountId: string) => {
    try {
      const res = await switchAccount({
        platform: platformId,
        id: accountId,
        restartClient: overview.globalSettings.restartOnSwitch,
      });
      showMoteToast(res.message || `已切换至 ${res.accountLabel}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "切号失败");
    }
  };

  const handleImportLocal = async (platformId: string) => {
    try {
      await importLocal(platformId);
      showMoteToast("已从本机客户端导入账号");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "本机导入失败");
    }
  };

  const handleCheckinPlatform = async (platformId: string) => {
    try {
      const log = await performCheckinAll(platformId, "manual");
      showMoteToast(`签到完成：成功 ${log.successCount}，已签 ${log.alreadyCheckedCount}，失败 ${log.failedCount}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "签到失败");
    }
  };

  const handleCheckinAllSupported = async () => {
    for (const card of checkinPlatforms) {
      await handleCheckinPlatform(card.descriptor.id);
    }
  };

  return (
    <div className="flex flex-col gap-4 pb-6" data-testid="ai-overview-page">
      {/* 顶部全局控制栏 */}
      <header
        className="flex flex-wrap items-center justify-between gap-3 rounded-[16px] px-4 py-3.5"
        style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
      >
        <div className="flex min-w-[220px] flex-1 items-center gap-2.5">
          <div className="relative max-w-sm flex-1">
            <Search
              size={13}
              className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2"
              style={{ color: "var(--mote-text-tertiary)" }}
            />
            <MoteInput
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder="跨平台快速检索账号、套餐、邮箱或分区..."
              className="pl-8"
            />
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          <MoteButton
            size="sm"
            variant="primary"
            disabled={progress?.status === "running"}
            icon={<RefreshCw size={13} className={progress?.status === "running" ? "animate-spin" : ""} />}
            onClick={() => void refreshAll()}
          >
            刷新全部平台
          </MoteButton>
          {checkinPlatforms.length > 0 && (
            <MoteButton
              size="sm"
              variant="secondary"
              icon={<CalendarCheck2 size={13} />}
              onClick={() => void handleCheckinAllSupported()}
            >
              一键全签
            </MoteButton>
          )}
          <MoteButton
            size="sm"
            variant="secondary"
            icon={<SlidersHorizontal size={13} />}
            onClick={() => openDialog({ kind: "refresh_strategy" })}
          >
            刷新策略
          </MoteButton>
          <MoteButton
            size="sm"
            variant="ghost"
            icon={<Upload size={13} />}
            onClick={() => openDialog({ kind: "export" })}
          >
            备份导出
          </MoteButton>
          <MoteButton
            size="sm"
            variant="ghost"
            icon={<Trash2 size={13} />}
            onClick={() => openDialog({ kind: "recycle" })}
          >
            回收站{overview.recycledCount > 0 ? ` (${overview.recycledCount})` : ""}
          </MoteButton>
          <MoteButton
            size="sm"
            variant="ghost"
            icon={<Settings2 size={13} />}
            onClick={() => openDialog({ kind: "settings" })}
          >
            设置
          </MoteButton>
        </div>
      </header>

      {progress && <ProgressBanner progress={progress} onDismiss={clearProgress} />}

      {/* 跨平台即时检索结果 */}
      {searchQuery.trim() && (
        <section
          data-testid="ai-overview-search-results"
          className="flex flex-col gap-2 rounded-[14px] p-3.5 text-xs"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          <div className="font-semibold" style={{ color: "var(--mote-text-secondary)" }}>
            跨平台检索命中 ({searchHits.length})
          </div>
          {searchHits.length === 0 ? (
            <div className="py-4 text-center" style={{ color: "var(--mote-text-tertiary)" }}>
              未找到匹配「{searchQuery}」的账号
            </div>
          ) : (
            <div className="flex flex-col gap-1.5">
              {searchHits.map(({ descriptor, account, isActive }) => (
                <div
                  key={`${descriptor.id}:${account.id}`}
                  className="flex items-center justify-between gap-2 rounded-[10px] px-3 py-2"
                  style={{ backgroundColor: "var(--mote-surface-subtle)" }}
                >
                  <div className="flex min-w-0 items-center gap-2">
                    <span style={{ color: descriptor.brandColorLight }}>
                      <PlatformBrandIcon platformId={descriptor.id} descriptor={descriptor} size={14} />
                    </span>
                    <span className="font-medium truncate">{maskEmailOrIdentity(account.title, privacyMode)}</span>
                    <MoteBadge tone="neutral">{descriptor.shortName}</MoteBadge>
                    <MoteBadge tone="neutral">{account.planLabel}</MoteBadge>
                    <MoteBadge tone={healthTone(account.health)}>{healthLabel(account.health)}</MoteBadge>
                    {isActive && <MoteBadge tone="accent">当前</MoteBadge>}
                  </div>
                  <div className="flex items-center gap-1.5">
                    <span className="font-mono text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                      {account.primaryMetric}
                    </span>
                    <MoteButton
                      size="sm"
                      variant="secondary"
                      icon={<ArrowRightLeft size={12} />}
                      onClick={() => void handleSwitch(descriptor.id, account.id)}
                    >
                      切换
                    </MoteButton>
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>
      )}

      <DashboardOverviewSection
        overview={overview}
        privacyMode={privacyMode}
        busyAccountIds={busyAccountIds}
        onSelectPlatform={handleSelectPlatform}
        onSwitchAccount={(p, id) => void handleSwitch(p, id)}
        onRefreshPlatform={(p) => void refreshAll(p)}
        onImportLocal={(p) => void handleImportLocal(p)}
        onOpenImport={(p) => openDialog({ kind: "import", platform: p })}
        onCheckinPlatform={(p) => void handleCheckinPlatform(p)}
        onOpenUsage={(p) => void openPlatformUsageWindow(env, p)}
      />
    </div>
  );
};
