import type {
  AccountCredentialsInput,
  BatchProgressState,
  CheckinTask,
  FeedSource,
  FreebiesSnapshot,
  HumanActionNotice,
  LoginAssistSession,
  OfferItem,
  PolicyConfig,
  PollLoginCaptureResult,
  SmartSetupSiteResult,
  SmartVaultImportResult,
  SyncTaskKeysResult,
  TrackStatus,
} from "../types";

export type {
  BatchProgressState,
  CheckinTask,
  FeedSource,
  FreebiesSnapshot,
  HumanActionNotice,
  LoginAssistSession,
  OfferItem,
  PolicyConfig,
  PollLoginCaptureResult,
  SmartSetupSiteResult,
  SmartVaultImportResult,
  SyncTaskKeysResult,
  TrackStatus,
};

export interface SmartSetupSitePayload {
  readonly input?: string;
  readonly offerId?: string;
  readonly accountLabel?: string;
}

export interface SmartVaultImportPayload {
  readonly raw: string;
  readonly overrideBaseUrl?: string;
  readonly overrideName?: string;
  readonly overrideProvider?: string;
  readonly overrideApiStyle?: "openai" | "anthropic" | "gemini" | "custom";
  readonly linkedOfferId?: string;
  readonly dailyLimitText?: string;
  readonly expiresAt?: number;
  readonly notes?: string;
}

export interface AccountUpsertPayload {
  readonly id?: string;
  readonly taskId: string;
  readonly label: string;
  readonly identity?: string;
  readonly enabled: boolean;
  readonly proxyId?: string;
  readonly clearCredentials?: boolean;
  readonly credentials?: AccountCredentialsInput;
}

export interface VaultKeyUpsertPayload {
  readonly id?: string;
  readonly name: string;
  readonly provider: string;
  readonly apiStyle: "openai" | "anthropic" | "gemini" | "custom";
  readonly baseUrl: string;
  readonly apiKey?: string;
  readonly freeModels?: readonly string[];
  readonly dailyLimitText?: string;
  readonly expiresAt?: number;
  readonly proxyId?: string;
  readonly linkedOfferId?: string;
  readonly probeUrl?: string;
  readonly notes?: string;
}

export interface ProxyUpsertPayload {
  readonly id?: string;
  readonly name: string;
  readonly scheme: "http" | "https" | "socks5" | "socks5h";
  readonly host: string;
  readonly port: number;
  readonly username?: string;
  readonly password?: string;
  readonly clearPassword?: boolean;
  readonly enabled: boolean;
}
