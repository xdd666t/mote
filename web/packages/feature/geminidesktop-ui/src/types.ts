export interface GeminiDesktopPayload {
  readonly email?: string;
  readonly gaiaId?: string;
  readonly profileName?: string;
  readonly profilePhotoUrl?: string;
  readonly hostedDomain?: string;
  readonly alias?: string;
  readonly scopes?: readonly string[];
  readonly planType?: string;
  readonly isWorkspace?: boolean;
  readonly expiresAt?: number;
}

export interface GeminiUsageWindow {
  readonly poolType: number;
  readonly title?: string;
  readonly tooltip?: string;
  readonly pctUsed: number;
  readonly remainingPct: number;
  readonly remaining?: number;
  readonly cap?: number;
  readonly refreshesAtMs?: number;
}

export interface GeminiOverageCredits {
  readonly creditsRemaining: number;
  readonly useOverage?: boolean;
  readonly title?: string;
  readonly description?: string;
  readonly expiresAtMs?: number;
}

export interface GeminiDesktopQuota {
  readonly userTier?: string;
  readonly userTierCode?: number;
  readonly hasUsage?: boolean;
  readonly fiveHour?: GeminiUsageWindow;
  readonly weekly?: GeminiUsageWindow;
  readonly overageCredits?: GeminiOverageCredits;
  readonly isWorkspace?: boolean;
  readonly smartModelSelection?: boolean;
  readonly remainingPercent?: number;
  readonly updatedAt?: number;
}

export interface GeminiDesktopSettings {
  readonly autoSwitch?: {
    readonly enabled: boolean;
    readonly threshold: number;
    readonly scopeMode?: string;
  };
  readonly restartOnSwitch?: boolean;
}
