export type FreebiesToolId = "overview" | "radar" | "tasks" | "vault" | "policy";

export type OfferCategory = "daily" | "weekly" | "monthly" | "other";
export type TrackStatus = "none" | "watching" | "claimed" | "ignored";
export type TaskMode = "http" | "webview";
export type AccountStatus =
  | "idle"
  | "ok"
  | "already"
  | "needs_human"
  | "auth_expired"
  | "circuit_open"
  | "failed";

export interface PolicyConfig {
  readonly autoCheckinEnabled: boolean;
  readonly windowStart: string;
  readonly windowEnd: string;
  readonly minJitterSec: number;
  readonly maxJitterSec: number;
  readonly circuitThreshold: number;
  readonly autoRefreshFeedHours: number;
  readonly logRetentionCount: number;
  readonly showWebViewOnRun: boolean;
}

export interface FeedSource {
  readonly id: string;
  readonly name: string;
  readonly kind: "aihot_md" | "custom_md" | "custom_json" | "manual";
  readonly url: string;
  readonly enabled: boolean;
  readonly builtIn: boolean;
  readonly etag?: string;
  readonly lastFetchedAt?: number;
  readonly sourceUpdated?: string;
  readonly lastError?: string;
  readonly cooldownMin: number;
  readonly attributionUrl?: string;
  readonly itemCount: number;
  readonly updatedAt: number;
}

export interface OfferItem {
  readonly id: string;
  readonly feedId: string;
  readonly category: OfferCategory;
  readonly title: string;
  readonly provider: string;
  readonly valueText: string;
  readonly cnyValue: number;
  readonly howToClaim: string;
  readonly usableModels: string;
  readonly thresholds: readonly string[];
  readonly validityText: string;
  readonly deadlineAt?: number;
  readonly deadlineText?: string;
  readonly verifiedAtText?: string;
  readonly claimUrl: string;
  readonly diffStatus: "" | "new" | "changed" | "removed";
  readonly expiringSoon: boolean;
  readonly firstSeenAt: number;
  readonly lastSeenAt: number;
  readonly removedAt?: number;
  readonly trackStatus: TrackStatus;
  readonly starred: boolean;
  readonly linkedTaskId?: string;
  readonly linkedKeyId?: string;
  readonly note?: string;
}

export interface HTTPCheckinConfig {
  readonly method: string;
  readonly url: string;
  readonly headers?: Record<string, string>;
  readonly body?: string;
  readonly contentType?: string;
  readonly balanceUrl?: string;
  readonly balanceMethod?: string;
  readonly balanceJsonPath?: string;
  readonly balanceDivisor?: number;
  readonly balanceUnit?: string;
  readonly successJsonPath?: string;
  readonly successExpected?: string;
  readonly successKeywords?: readonly string[];
  readonly alreadyKeywords?: readonly string[];
  readonly authFailKeywords?: readonly string[];
  readonly rewardJsonPath?: string;
  readonly rewardRegex?: string;
  readonly timeoutSec?: number;
}

export interface WebViewCheckinConfig {
  readonly loginUrl: string;
  readonly checkinUrl: string;
  readonly visible: boolean;
  readonly waitMs: number;
  readonly clickSelector?: string;
  readonly autoClickTexts?: readonly string[];
  readonly successKeywords?: readonly string[];
  readonly alreadyKeywords?: readonly string[];
  readonly loginUrlKeywords?: readonly string[];
  readonly rewardRegex?: string;
  readonly localStorageKeys?: readonly string[];
  readonly sessionStoreKeys?: readonly string[];
  readonly timeoutSec?: number;
}

export interface CheckinTask {
  readonly id: string;
  readonly name: string;
  readonly siteUrl: string;
  readonly category: OfferCategory;
  readonly mode: TaskMode;
  readonly templateId?: string;
  readonly linkedOfferId?: string;
  readonly enabled: boolean;
  readonly resetHour: number;
  readonly scheduleWindowStart?: string;
  readonly scheduleWindowEnd?: string;
  readonly httpConfig?: HTTPCheckinConfig;
  readonly webViewConfig?: WebViewCheckinConfig;
  readonly createdAt: number;
  readonly updatedAt: number;
}

export interface AccountCredentialsInput {
  readonly cookie?: string;
  readonly authorization?: string;
  readonly userId?: string;
  readonly headers?: Record<string, string>;
  readonly localStorage?: Record<string, string>;
}

export interface AccountView {
  readonly id: string;
  readonly taskId: string;
  readonly label: string;
  readonly identity?: string;
  readonly enabled: boolean;
  readonly proxyId?: string;
  readonly sessionName: string;
  readonly hasCredentials: boolean;
  readonly credentialSummary: string;
  readonly status: AccountStatus;
  readonly consecutiveAuthFailures: number;
  readonly circuitOpen: boolean;
  readonly circuitReason?: string;
  readonly streakDays: number;
  readonly lastCheckinDate?: string;
  readonly lastCheckinAt?: number;
  readonly lastRewardText?: string;
  readonly lastBalanceText?: string;
  readonly lastMessage?: string;
  readonly nextRunAt?: number;
  readonly humanReason?: string;
  readonly humanWindowOpen?: boolean;
  readonly createdAt: number;
  readonly updatedAt: number;
}

export interface CheckinLogEntry {
  readonly id: string;
  readonly taskId: string;
  readonly accountId: string;
  readonly taskName: string;
  readonly accountLabel: string;
  readonly mode: TaskMode;
  readonly trigger: string;
  readonly status: AccountStatus;
  readonly rewardText?: string;
  readonly balanceText?: string;
  readonly httpStatus?: number;
  readonly message: string;
  readonly durationMs: number;
  readonly createdAt: number;
}

export interface VaultKeyView {
  readonly id: string;
  readonly name: string;
  readonly provider: string;
  readonly apiStyle: "openai" | "anthropic" | "gemini" | "custom";
  readonly baseUrl: string;
  readonly keyMask: string;
  readonly hasKey: boolean;
  readonly freeModels: readonly string[];
  readonly dailyLimitText?: string;
  readonly expiresAt?: number;
  readonly expiringSoon: boolean;
  readonly proxyId?: string;
  readonly linkedOfferId?: string;
  readonly probeUrl?: string;
  readonly status: "unknown" | "healthy" | "expiring" | "expired" | "error";
  readonly lastProbeAt?: number;
  readonly lastLatencyMs?: number;
  readonly lastBalanceText?: string;
  readonly lastModelsCount?: number;
  readonly lastError?: string;
  readonly notes?: string;
  readonly createdAt: number;
  readonly updatedAt: number;
}

export interface ProxyView {
  readonly id: string;
  readonly name: string;
  readonly scheme: "http" | "https" | "socks5" | "socks5h";
  readonly host: string;
  readonly port: number;
  readonly username?: string;
  readonly hasPassword: boolean;
  readonly enabled: boolean;
  readonly lastLatencyMs?: number;
  readonly lastTestAt?: number;
  readonly lastError?: string;
  readonly createdAt: number;
  readonly updatedAt: number;
}

export interface ProtocolTemplate {
  readonly id: string;
  readonly name: string;
  readonly category: OfferCategory;
  readonly mode: TaskMode;
  readonly description: string;
  readonly siteUrl?: string;
  readonly resetHour: number;
  readonly httpConfig?: HTTPCheckinConfig;
  readonly webViewConfig?: WebViewCheckinConfig;
  readonly hints?: readonly string[];
}

export interface CurlParseResult {
  readonly siteUrl: string;
  readonly suggestedName: string;
  readonly httpConfig: HTTPCheckinConfig;
  readonly extractedSecrets: AccountCredentialsInput;
  readonly detectedSecretNames: readonly string[];
  readonly warnings?: readonly string[];
}

export interface AICheckinPlatformSummary {
  readonly platformId: string;
  readonly displayName: string;
  readonly shortName: string;
  readonly totalAccounts: number;
  readonly checkedInTodayCount: number;
  readonly pendingCount: number;
  readonly lastCheckinAt?: number;
  readonly lastMessage?: string;
}

export interface DailyTrendPoint {
  readonly date: string;
  readonly success: number;
  readonly already: number;
  readonly failed: number;
}

export interface OverviewStats {
  readonly date: string;
  readonly freebiesTotalAccounts: number;
  readonly freebiesDoneToday: number;
  readonly freebiesPendingToday: number;
  readonly freebiesNeedsHuman: number;
  readonly freebiesCircuitOpen: number;
  readonly aiPlatforms: readonly AICheckinPlatformSummary[];
  readonly totalAllAccounts: number;
  readonly doneAllToday: number;
  readonly pendingAllToday: number;
  readonly activeOffersCount: number;
  readonly newOffersCount: number;
  readonly expiringOffersCount: number;
  readonly totalCnyValue: number;
  readonly vaultKeysCount: number;
  readonly vaultHealthyCount: number;
  readonly vaultExpiringCount: number;
  readonly trend14d: readonly DailyTrendPoint[];
}

export interface RecommendedSite {
  readonly id: string;
  readonly name: string;
  readonly provider: string;
  readonly siteUrl: string;
  readonly category: OfferCategory;
  readonly valueText?: string;
  readonly resetHour: number;
  readonly offerId?: string;
  readonly mode: TaskMode;
  readonly configured: boolean;
}

export interface SmartSetupSiteResult {
  readonly status: "ready" | "needs_login" | "needs_human" | "failed";
  readonly detectedProtocol: string;
  readonly siteName: string;
  readonly task: CheckinTask;
  readonly account: AccountView;
  readonly guideText?: string;
  readonly message: string;
  readonly canSyncKeys?: boolean;
}

export interface PollLoginCaptureResult {
  readonly status: "waiting" | "ready" | "needs_human" | "window_closed" | "failed";
  readonly account: AccountView;
  readonly message: string;
  readonly guideText?: string;
  readonly cookieCount?: number;
  readonly canSyncKeys?: boolean;
}

export interface VaultProviderHint {
  readonly id: string;
  readonly name: string;
  readonly baseUrl: string;
  readonly apiStyle: "openai" | "anthropic" | "gemini" | "custom";
}

export interface SmartVaultImportResult {
  readonly status: "saved" | "needs_base_url";
  readonly key?: VaultKeyView;
  readonly detectedKeyMask?: string;
  readonly detectedStyle?: string;
  readonly message: string;
  readonly suggestedProviders?: readonly VaultProviderHint[];
}

export interface SyncTaskKeysResult {
  readonly scannedTasks: number;
  readonly imported: number;
  readonly updated: number;
  readonly skipped: number;
  readonly message: string;
  readonly hints?: readonly string[];
}

export interface LoginAssistSession {
  readonly accountId: string;
  readonly taskId: string;
  readonly siteName: string;
  readonly accountLabel: string;
  readonly guideText: string;
  readonly canSyncKeys?: boolean;
}

export interface FreebiesSnapshot {
  readonly overview: OverviewStats;
  readonly policy: PolicyConfig;
  readonly feeds: readonly FeedSource[];
  readonly offers: readonly OfferItem[];
  readonly tasks: readonly CheckinTask[];
  readonly accounts: readonly AccountView[];
  readonly logs: readonly CheckinLogEntry[];
  readonly vaultKeys: readonly VaultKeyView[];
  readonly proxies: readonly ProxyView[];
  readonly templates: readonly ProtocolTemplate[];
  readonly recommendedSites?: readonly RecommendedSite[];
  readonly updatedAtMs: number;
}

export interface BatchProgressState {
  readonly batchId: string;
  readonly status: "running" | "done";
  readonly done: number;
  readonly total: number;
  readonly label?: string;
}

export interface HumanActionNotice {
  readonly accountId: string;
  readonly taskId: string;
  readonly taskName: string;
  readonly accountLabel: string;
  readonly reason: string;
  readonly windowOpen: boolean;
}

export function formatShortTime(ts?: number): string {
  if (!ts || ts <= 0) return "--";
  const d = new Date(ts);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function formatDeadlineCountdown(deadlineAt?: number): string {
  if (!deadlineAt || deadlineAt <= 0) return "";
  const diffMs = deadlineAt - Date.now();
  if (diffMs <= 0) return "已截止";
  const days = Math.ceil(diffMs / (24 * 3600 * 1000));
  if (days <= 1) return "24h 内截止";
  return `剩 ${days} 天`;
}

export function statusMeta(status: AccountStatus): {
  readonly label: string;
  readonly tone: "neutral" | "accent" | "success" | "warning" | "danger" | "purple";
} {
  switch (status) {
    case "ok":
      return { label: "今日已签", tone: "success" };
    case "already":
      return { label: "已领取", tone: "success" };
    case "needs_human":
      return { label: "待人工验证", tone: "warning" };
    case "auth_expired":
      return { label: "凭据失效", tone: "danger" };
    case "circuit_open":
      return { label: "已熔断暂停", tone: "danger" };
    case "failed":
      return { label: "执行失败", tone: "danger" };
    default:
      return { label: "待签到", tone: "neutral" };
  }
}
