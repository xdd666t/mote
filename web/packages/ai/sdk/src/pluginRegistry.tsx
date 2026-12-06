import React, { useSyncExternalStore } from "react";
import type {
  AccountGroup,
  AccountUsageSummary,
  PlatformDescriptor,
  PlatformSnapshot,
  PublicAccountEnvelope,
  UsageDashboardResult,
} from "./types";

export interface PlatformIconProps {
  readonly size?: number;
  readonly className?: string;
}

export interface PlatformCardRenderContext<
  TPayload = Record<string, unknown>,
  TQuota = Record<string, unknown>,
> {
  readonly account: PublicAccountEnvelope<TPayload, TQuota>;
  readonly isActive: boolean;
  readonly isRecommended: boolean;
  readonly isSelected: boolean;
  readonly isBusy: boolean;
  readonly privacyMode: boolean;
  readonly groupName?: string;
  readonly proxyLabel?: string;
  readonly fingerprintLabel?: string;
  readonly usageSummary?: AccountUsageSummary;
  readonly onToggleSelect: () => void;
  readonly onSwitch: () => void;
  readonly onRefresh: () => void;
  readonly onDelete: () => void;
  readonly onOpenDetail: () => void;
  readonly onOpenMeta: () => void;
  readonly onOpenLaunch: () => void;
  readonly onOpenUsage?: () => void;
  readonly onCheckin?: () => void;
}

export interface PlatformImportRenderContext {
  readonly platform: string;
  readonly onDone: () => void;
  readonly onClose: () => void;
}

export interface PlatformToolbarRenderContext<
  TPayload = Record<string, unknown>,
  TQuota = Record<string, unknown>,
  TSettings = Record<string, unknown>,
> {
  readonly snapshot: PlatformSnapshot<TPayload, TQuota, TSettings>;
  readonly refresh: () => Promise<void>;
}

export interface PlatformAutoGuardRenderContext<TSettings = Record<string, unknown>> {
  readonly platform: string;
  readonly settings: TSettings;
  readonly groups: readonly AccountGroup[];
  readonly accounts: readonly PublicAccountEnvelope[];
  readonly saving: boolean;
  readonly onSave: (next: TSettings) => Promise<void>;
}

export interface PlatformUsageStripContext<
  TPayload = Record<string, unknown>,
  TQuota = Record<string, unknown>,
> {
  readonly account: PublicAccountEnvelope<TPayload, TQuota>;
  readonly summary: AccountUsageSummary;
  readonly currency: string;
  readonly fxRate: number;
  readonly onOpenUsage: () => void;
}

export interface PlatformUsageExtraTab {
  readonly id: string;
  readonly label: string;
  readonly render: () => React.ReactNode;
}

export interface PlatformUsageExtraTabsContext {
  readonly platform: string;
  readonly dashboard: UsageDashboardResult | null;
  readonly accountKey: string;
  readonly currency: string;
  readonly fxRate: number;
}

export interface PlatformSettingsRenderContext<TSettings = Record<string, unknown>> {
  readonly platform: string;
  readonly settings: TSettings;
  readonly onChange: (next: TSettings) => void;
}

/**
 * 每个独立 AI 平台前端包必须导出并注册的强类型客户端插件契约。
 * 共享 SDK、总览页、工作台组件与用量面板严格只消费本接口，零硬编码平台名。
 */
export interface AIPlatformClientPlugin<
  TPayload = Record<string, unknown>,
  TQuota = Record<string, unknown>,
  TSettings = Record<string, unknown>,
> {
  readonly id: string;
  readonly displayName: string;
  readonly shortName: string;
  readonly route: string;
  readonly brandColorLight: string;
  readonly brandColorDark: string;
  readonly order: number;
  readonly defaultPinned?: boolean;
  readonly renderIcon: (props: PlatformIconProps) => React.ReactNode;
  readonly renderAccountCard: (ctx: PlatformCardRenderContext<TPayload, TQuota>) => React.ReactNode;
  readonly renderDetailSections?: (acc: PublicAccountEnvelope<TPayload, TQuota>) => React.ReactNode;
  readonly renderImportTab?: (ctx: PlatformImportRenderContext) => React.ReactNode;
  readonly renderImportWizardExtras?: (ctx: PlatformImportRenderContext) => React.ReactNode;
  readonly renderPlatformToolbarExtra?: (
    ctx: PlatformToolbarRenderContext<TPayload, TQuota, TSettings>,
  ) => React.ReactNode;
  readonly renderAutoGuardSection?: (ctx: PlatformAutoGuardRenderContext<TSettings>) => React.ReactNode;
  readonly renderUsageStrip?: (ctx: PlatformUsageStripContext<TPayload, TQuota>) => React.ReactNode;
  readonly renderUsageExtraTabs?: (ctx: PlatformUsageExtraTabsContext) => readonly PlatformUsageExtraTab[];
  readonly renderSettingsSection?: (ctx: PlatformSettingsRenderContext<TSettings>) => React.ReactNode;
  readonly formatQuotaSummary?: (acc: PublicAccountEnvelope<TPayload, TQuota>) => string;
}

type AnyPlatformPlugin = AIPlatformClientPlugin<any, any, any>;

const pluginRegistry = new Map<string, AnyPlatformPlugin>();
const listeners = new Set<() => void>();
let registryRevision = 0;
let cachedSorted: readonly AnyPlatformPlugin[] = [];

function notifyListeners(): void {
  registryRevision += 1;
  cachedSorted = Array.from(pluginRegistry.values()).sort((a, b) =>
    a.order !== b.order ? a.order - b.order : a.id.localeCompare(b.id),
  );
  for (const fn of listeners) {
    fn();
  }
}

export function registerAIPlatformPlugin(plugin: AnyPlatformPlugin): void {
  const key = plugin.id.trim().toLowerCase();
  if (!key) return;
  pluginRegistry.set(key, plugin);
  notifyListeners();
}

export function registerAIPlatformPlugins(plugins: readonly AnyPlatformPlugin[]): void {
  let changed = false;
  for (const p of plugins) {
    const key = p.id.trim().toLowerCase();
    if (!key) continue;
    pluginRegistry.set(key, p);
    changed = true;
  }
  if (changed) notifyListeners();
}

export function unregisterAIPlatformPlugin(id: string): void {
  if (pluginRegistry.delete(id.trim().toLowerCase())) {
    notifyListeners();
  }
}

export function clearAIPlatformPlugins(): void {
  if (pluginRegistry.size > 0) {
    pluginRegistry.clear();
    notifyListeners();
  }
}

export function getAIPlatformPlugin<
  TPayload = Record<string, unknown>,
  TQuota = Record<string, unknown>,
  TSettings = Record<string, unknown>,
>(id: string | null | undefined): AIPlatformClientPlugin<TPayload, TQuota, TSettings> | undefined {
  if (!id) return undefined;
  return pluginRegistry.get(id.trim().toLowerCase()) as
    | AIPlatformClientPlugin<TPayload, TQuota, TSettings>
    | undefined;
}

export function getAllAIPlatformPlugins(): readonly AnyPlatformPlugin[] {
  return cachedSorted;
}

export function subscribeAIPlatformPlugins(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function getAIPlatformRegistryRevision(): number {
  return registryRevision;
}

export function useAIPlatformPlugins(): readonly AnyPlatformPlugin[] {
  return useSyncExternalStore(
    subscribeAIPlatformPlugins,
    getAllAIPlatformPlugins,
    getAllAIPlatformPlugins,
  );
}

export function useAIPlatformPlugin<
  TPayload = Record<string, unknown>,
  TQuota = Record<string, unknown>,
  TSettings = Record<string, unknown>,
>(id: string | null | undefined): AIPlatformClientPlugin<TPayload, TQuota, TSettings> | undefined {
  useSyncExternalStore(
    subscribeAIPlatformPlugins,
    getAIPlatformRegistryRevision,
    getAIPlatformRegistryRevision,
  );
  return getAIPlatformPlugin<TPayload, TQuota, TSettings>(id);
}

/**
 * 通用矢量品牌图标渲染器：优先调用已注册平台插件图标，缺省时直接消费后端下发的 Descriptor.glyphLayers。
 */
export const PlatformBrandIcon: React.FC<{
  readonly platformId: string;
  readonly descriptor?: PlatformDescriptor;
  readonly size?: number;
  readonly className?: string;
}> = ({ platformId, descriptor, size = 18, className }) => {
  const plugin = useAIPlatformPlugin(platformId);
  if (plugin) {
    return <>{plugin.renderIcon({ size, className })}</>;
  }
  const layers = descriptor?.glyphLayers ?? [];
  if (layers.length > 0) {
    return (
      <svg
        width={size}
        height={size}
        viewBox="0 0 24 24"
        fill="currentColor"
        className={className}
        aria-hidden="true"
      >
        {layers.map((layer, idx) => (
          <path key={idx} d={layer.path} fillOpacity={layer.opacity} />
        ))}
      </svg>
    );
  }
  const code = (descriptor?.shortName || platformId.slice(0, 2)).toUpperCase();
  return (
    <span
      className={`inline-flex items-center justify-center rounded font-bold ${className ?? ""}`}
      style={{ width: size, height: size, fontSize: Math.max(9, Math.round(size * 0.5)) }}
      aria-hidden="true"
    >
      {code}
    </span>
  );
};
