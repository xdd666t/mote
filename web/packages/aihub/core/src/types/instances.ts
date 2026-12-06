import type { AIPlatformId } from "./index";

export type ProxyMode = "account" | "inherit" | "direct" | "profile" | "custom";
export type FingerprintMode = "auto_isolated" | "bound_profile" | "system_default";
export type ExtensionsMode = "shared" | "isolated";

export interface ProxyProbeResult {
  readonly reachable: boolean;
  readonly latencyMs: number;
  readonly exitIp?: string;
  readonly countryCode?: string;
  readonly countryName?: string;
  readonly region?: string;
  readonly city?: string;
  readonly isp?: string;
  readonly countryMatched: boolean;
  readonly error?: string;
  readonly checkedAt: number;
}

export interface ProxyProfileView {
  readonly id: string;
  readonly name: string;
  readonly scheme: "http" | "https" | "socks5" | "socks5h" | string;
  readonly host: string;
  readonly port: number;
  readonly username?: string;
  readonly hasPassword: boolean;
  readonly displayEndpoint: string;
  readonly expectedCountry?: string;
  readonly bypassList?: string;
  readonly notes?: string;
  readonly lastProbe?: ProxyProbeResult;
  readonly createdAt: number;
  readonly updatedAt: number;
}

export interface ProxyProfileInput {
  readonly id?: string;
  readonly name: string;
  readonly rawUrl?: string;
  readonly scheme?: string;
  readonly host?: string;
  readonly port?: number;
  readonly username?: string;
  readonly password?: string;
  readonly clearPassword?: boolean;
  readonly expectedCountry?: string;
  readonly bypassList?: string;
  readonly notes?: string;
}

export interface ProxyBindingConfig {
  readonly mode?: ProxyMode | string;
  readonly profileId?: string;
  readonly customUrl?: string;
  readonly customUrlRedacted?: string;
  readonly hasCustomAuth?: boolean;
  readonly expectedCountry?: string;
  readonly bypassList?: string;
  readonly failClosed?: boolean;
  readonly strictDnsGuard?: boolean;
  readonly webRtcLeakGuard?: boolean;
}

export interface DeviceFingerprintProfile {
  readonly id: string;
  readonly name: string;
  readonly platformHint?: string;
  readonly source?: "generated" | "captured" | "manual" | string;
  readonly machineId: string;
  readonly macMachineId: string;
  readonly devDeviceId: string;
  readonly sqmId: string;
  readonly serviceMachineId: string;
  readonly cliMachineId?: string;
  readonly notes?: string;
  readonly createdAt: number;
  readonly updatedAt: number;
}

export interface FingerprintProfileInput {
  readonly id?: string;
  readonly name: string;
  readonly platformHint?: string;
  readonly machineId?: string;
  readonly macMachineId?: string;
  readonly devDeviceId?: string;
  readonly sqmId?: string;
  readonly serviceMachineId?: string;
  readonly cliMachineId?: string;
  readonly notes?: string;
}

export interface InstancePreflightCheck {
  readonly key: "directory" | "account" | "concurrency" | "fingerprint" | "proxy" | "platform" | string;
  readonly label: string;
  readonly status: "pass" | "warn" | "block" | string;
  readonly message: string;
  readonly detail?: string;
}

export interface InstancePreflightReport {
  readonly instanceId: string;
  readonly canStart: boolean;
  readonly blockingError?: string;
  readonly effectiveProxyLabel?: string;
  readonly proxyProbe?: ProxyProbeResult;
  readonly checks: readonly InstancePreflightCheck[];
  readonly checkedAt: number;
}

export interface ManagedInstance {
  readonly id: string;
  readonly platform: AIPlatformId;
  readonly name: string;
  readonly isDefault?: boolean;
  readonly profileDir: string;
  readonly bindAccountId?: string;
  readonly launchMode: "app" | "cli";
  readonly targetVariant?: string;
  readonly extensionsMode?: ExtensionsMode | string;
  readonly syncEditorPrefs?: boolean;
  readonly workDir?: string;
  readonly extraArgs?: string;
  readonly fingerprintMode?: FingerprintMode | string;
  readonly fingerprintId?: string;
  readonly inlineFingerprint?: DeviceFingerprintProfile;
  readonly disableTelemetry?: boolean;
  readonly proxy?: ProxyBindingConfig;
  readonly lastPid?: number;
  readonly running: boolean;
  readonly createdAt: number;
  readonly lastLaunchedAt?: number;
  readonly lastExitIp?: string;
  readonly lastExitCountry?: string;
  readonly effectiveProxyLabel?: string;
  readonly activeBridgeAddr?: string;
  readonly localStateReady?: boolean;
  readonly fingerprintLabel?: string;
  readonly fingerprintShort?: string;
  readonly isolationWarnings?: readonly string[];
}

export interface ManagedInstanceForm {
  readonly id?: string;
  readonly platform: AIPlatformId;
  readonly name: string;
  readonly bindAccountId?: string;
  readonly launchMode?: "app" | "cli";
  readonly targetVariant?: string;
  readonly extensionsMode?: ExtensionsMode | string;
  readonly syncEditorPrefs?: boolean;
  readonly workDir?: string;
  readonly extraArgs?: string;
  readonly fingerprintMode?: FingerprintMode | string;
  readonly fingerprintId?: string;
  readonly disableTelemetry?: boolean;
  readonly proxy?: ProxyBindingConfig;
}
