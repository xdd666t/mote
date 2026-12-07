import type {
  AccountCredentialsInput,
  BatchProgressState,
  CheckinTask,
  FeedSource,
  FreebiesSnapshot,
  HumanActionNotice,
  OfferItem,
  PolicyConfig,
  TrackStatus,
} from "../types";

export type {
  BatchProgressState,
  CheckinTask,
  FeedSource,
  FreebiesSnapshot,
  HumanActionNotice,
  OfferItem,
  PolicyConfig,
  TrackStatus,
};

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
