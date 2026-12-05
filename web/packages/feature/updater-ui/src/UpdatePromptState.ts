import { ObservableStateBase } from "@mote/core-foundation";
import {
  snoozeUpdaterVersion,
  type UpdatePromptCallbacks,
  type UpdaterPromptInfo,
} from "@mote/domain";

export type UpdatePromptStatusKind = "downloading" | "ready" | "installing" | "failed";

export interface UpdatePromptInput {
  readonly info: UpdaterPromptInfo;
  readonly primaryLabel?: string;
  readonly onInstall: () => void;
  readonly onClose: () => void;
  readonly callbacks?: UpdatePromptCallbacks;
}

export class UpdatePromptState extends ObservableStateBase {
  public info: UpdaterPromptInfo;
  public primaryLabel: string;
  public onInstall: () => void;
  public onClose: () => void;
  public callbacks?: UpdatePromptCallbacks;

  public constructor(input: UpdatePromptInput) {
    super();
    this.info = input.info;
    this.primaryLabel = input.primaryLabel ?? "";
    this.onInstall = input.onInstall;
    this.onClose = input.onClose;
    this.callbacks = input.callbacks;
  }

  public update(input: UpdatePromptInput): void {
    this.info = input.info;
    this.primaryLabel = input.primaryLabel ?? "";
    this.onInstall = input.onInstall;
    this.onClose = input.onClose;
    this.callbacks = input.callbacks;
    this.notify();
  }
}

export class UpdatePromptViewModel {
  public readonly state: UpdatePromptState;

  public constructor(input: UpdatePromptInput) {
    this.state = new UpdatePromptState(input);
  }

  public updatePrompt(input: UpdatePromptInput): void {
    this.state.update(input);
  }

  public get info(): UpdaterPromptInfo {
    return this.state.info;
  }

  public get statusKind(): UpdatePromptStatusKind {
    const phase = (this.info.phase ?? "").toLowerCase();
    if (phase === "failed") return "failed";
    if (phase === "installing") return "installing";
    if (phase === "ready" || this.info.readyToInstall) return "ready";
    return "downloading";
  }

  public get progressPercent(): number {
    const raw = this.info.progressPercent;
    if (typeof raw !== "number" || !Number.isFinite(raw)) {
      return this.statusKind === "ready" ? 100 : 0;
    }
    return Math.max(0, Math.min(100, Math.round(raw)));
  }

  public get titleText(): string {
    if (this.info.forceUpdate) return "发现重要版本更新";
    if (this.statusKind === "ready") return "新版本已准备就绪";
    if (this.statusKind === "failed") return "应用更新失败";
    return "发现新版本";
  }

  public get statusBannerText(): string {
    if (this.info.message?.trim()) return this.info.message.trim();
    switch (this.statusKind) {
      case "failed":
        return "更新包下载或签名校验失败，请重试。";
      case "installing":
        return "正在重启 Mote 以应用新版...";
      case "ready":
        return "已完成 Ed25519 验签与本地热替换，重启即可生效。";
      default:
        return `正在后台下载并校验更新包 (${this.progressPercent}%)...`;
    }
  }

  public get noteLines(): readonly string[] {
    const raw = (this.info.releaseNotes ?? "").replace(/\r\n/g, "\n").trim();
    if (!raw) return [];
    return raw
      .split("\n")
      .map((line) => line.trim())
      .filter(Boolean);
  }

  public get canRetry(): boolean {
    return this.statusKind === "failed";
  }

  public get isPrimaryDisabled(): boolean {
    return this.statusKind === "downloading" || this.statusKind === "installing";
  }

  public get showSkipButton(): boolean {
    return !this.info.forceUpdate && Boolean(this.info.latestVersion) && this.statusKind !== "installing";
  }

  public get primaryButtonText(): string {
    if (this.state.primaryLabel) return this.state.primaryLabel;
    switch (this.statusKind) {
      case "failed":
        return "重试检查";
      case "installing":
        return "正在重启...";
      case "downloading":
        return `正在下载 ${this.progressPercent}%`;
      default:
        return "立即重启更新";
    }
  }

  public closeFromHeader(): void {
    if (this.info.forceUpdate) return;
    this.state.onClose();
  }

  public snooze(): void {
    if (this.info.forceUpdate) return;
    if (this.info.latestVersion) {
      snoozeUpdaterVersion(this.info.latestVersion);
    }
    this.state.onClose();
  }

  public skipVersion(): void {
    if (this.info.forceUpdate) return;
    const ver = this.info.latestVersion ?? "";
    if (ver) {
      this.state.callbacks?.onSkipVersion?.(ver);
    }
    this.state.onClose();
  }

  public triggerPrimary(): void {
    if (this.isPrimaryDisabled) return;
    if (this.canRetry) {
      this.state.callbacks?.onRetry?.();
      return;
    }
    this.state.onInstall();
  }
}
