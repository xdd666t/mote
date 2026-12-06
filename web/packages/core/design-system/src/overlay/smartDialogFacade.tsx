import React, { useEffect, useRef, useState } from "react";
import {
  Alignment,
  NotifyType,
  SmartBackType,
  SmartDialog,
  SmartDialogProvider,
  SmartNonAnimationType,
  SmartStatus,
  type SmartDialogRenderContext,
} from "fe-smart-dialog/react";
import { MoteButton } from "../controls";
import {
  createMoteSmartAnimationBuilder,
  MOTE_MOTION,
  resolveMoteBackdropColor,
  type MoteOverlayMotion,
} from "./motionTokens";
import { MoteDialogSurface, type MoteDialogSize } from "./MoteDialogSurface";
import { MoteGlobalTooltipHost } from "./MoteTooltip";
import {
  focusInitialElement,
  getActiveDeclarativeOverlayCount,
  MOTE_BACKDROP_OPEN_GUARD_MS,
  MOTE_OVERLAY_RANK,
  MoteDismissShieldHost,
  registerMoteEscapeLayer,
  trapFocusOnTabKeyDown,
  triggerMoteDismissShield,
} from "./overlayStack";

/**
 * 全局轻提示胶囊，供 MoteOverlayProvider 统一渲染（始终位于 Toast 最高层 z=5340）。
 */
export const MoteToast: React.FC<{ readonly message: unknown }> = ({ message }) => {
  const text = typeof message === "string" ? message : message == null ? "" : String(message);
  return (
    <div
      role="status"
      aria-live="polite"
      data-testid="mote-toast"
      className="mote-animate-panel pointer-events-none mx-6 mb-12 max-w-[min(460px,88vw)] rounded-full px-5 py-2.5 text-center text-[13px] font-medium shadow-lg"
      style={{
        backgroundColor: "var(--mote-surface)",
        color: "var(--mote-text-primary)",
        border: "1px solid var(--mote-border-strong)",
      }}
    >
      {text}
    </div>
  );
};

export function showMoteToast(message: string): void {
  void SmartDialog.showToast(message);
}

export function showMoteLoading(msg = "处理中..."): Promise<unknown> {
  return SmartDialog.showLoading({
    msg,
    maskColor: resolveMoteBackdropColor(),
  });
}

export function dismissMoteLoading(): Promise<void> {
  return SmartDialog.dismiss({ status: SmartStatus.loading });
}

export type MoteNotifyKind = "success" | "failure" | "warning" | "error" | "alert";

const NOTIFY_TYPE_MAP: Record<MoteNotifyKind, NotifyType> = {
  success: NotifyType.success,
  failure: NotifyType.failure,
  warning: NotifyType.warning,
  error: NotifyType.error,
  alert: NotifyType.alert,
};

export function showMoteNotify(kind: MoteNotifyKind, msg: string): Promise<unknown> {
  return SmartDialog.showNotify({
    notifyType: NOTIFY_TYPE_MAP[kind],
    msg,
  });
}

/**
 * 应用根唯一弹层宿主：
 * - 初始化 fe-smart-dialog 并将其五层基准精确对齐至 MOTE_OVERLAY_RANK.imperativeBase (5300)
 * - 挂载全局防穿透透明护盾 MoteDismissShieldHost
 */
export const MoteOverlayProvider: React.FC<{ readonly children: React.ReactNode }> = ({ children }) => (
  <SmartDialogProvider
    autoTrackHistory={false}
    zIndexBase={MOTE_OVERLAY_RANK.imperativeBase}
    toastBuilder={(message) => <MoteToast message={message} />}
  >
    {children}
    <MoteDismissShieldHost />
    <MoteGlobalTooltipHost />
  </SmartDialogProvider>
);

/**
 * 通知底层命令式路由观察器主路由已切换，驱动 bindPage: true 弹层自动隔离。
 */
export function notifyMoteRouteChange(nextRoute: string, prevRoute?: string): void {
  SmartDialog.observer.didReplace({
    newRoute: nextRoute,
    oldRoute: prevRoute,
  });
}

/**
 * 双向感知当前是否存在任意活跃弹层（声明式 Radix 弹层 + 命令式 fe-smart-dialog 弹层）。
 */
export function checkMoteOverlayExist(tag?: string): boolean {
  if (tag) {
    return SmartDialog.checkExist({ tag });
  }
  return getActiveDeclarativeOverlayCount() > 0 || SmartDialog.checkExist();
}

/* -------------------------------------------------------------------------- */
/* 统一命令式弹窗门面：与 MoteDialogFrame 共享视觉壳、动效、LIFO Escape 栈与焦点锁 */
/* -------------------------------------------------------------------------- */

export interface MoteDialogRenderActions {
  readonly dismiss: <TResult = unknown>(result?: TResult) => Promise<void>;
  readonly nudging: boolean;
}

export interface ShowMoteDialogOptions {
  readonly tag?: string;
  readonly title?: string;
  readonly subtitle?: string;
  readonly icon?: React.ReactNode;
  readonly headerExtra?: React.ReactNode;
  readonly customHeader?: React.ReactNode;
  readonly size?: MoteDialogSize;
  readonly maxWidth?: string;
  readonly fixedHeight?: string;
  readonly maxHeight?: string;
  readonly motion?: MoteOverlayMotion;
  readonly dismissible?: boolean;
  readonly closeOnBackdrop?: boolean;
  readonly closeOnEscape?: boolean;
  readonly permanent?: boolean;
  readonly bindPage?: boolean;
  readonly bare?: boolean;
  readonly testId?: string;
  readonly footer?: React.ReactNode | ((actions: MoteDialogRenderActions) => React.ReactNode);
  readonly render: (actions: MoteDialogRenderActions) => React.ReactNode;
  readonly onDismiss?: () => void;
}

interface ImperativeSlotRecord {
  options: ShowMoteDialogOptions;
  readonly listeners: Set<() => void>;
  nudge: () => void;
  dismiss: <TResult = unknown>(result?: TResult) => Promise<void>;
  unregisterEscape?: () => void;
  readonly openedAt: number;
  readonly permanent: boolean;
}

const imperativeSlots = new Map<string, ImperativeSlotRecord>();
let autoImperativeTagSeed = 1;

const ImperativeDialogGuard: React.FC<{
  readonly slotKey: string;
  readonly ctx: SmartDialogRenderContext;
}> = ({ slotKey, ctx }) => {
  const wrapperRef = useRef<HTMLDivElement | null>(null);
  const nudgeTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const prevActiveRef = useRef<HTMLElement | null>(null);
  const [nudging, setNudging] = useState(false);
  const [, setTick] = useState(0);

  const slot = imperativeSlots.get(slotKey);

  useEffect(() => {
    const currentSlot = imperativeSlots.get(slotKey);
    if (!currentSlot) return;

    const triggerNudge = () => {
      if (nudgeTimerRef.current !== null) clearTimeout(nudgeTimerRef.current);
      setNudging(true);
      nudgeTimerRef.current = setTimeout(() => {
        nudgeTimerRef.current = null;
        setNudging(false);
      }, MOTE_MOTION.nudgeMs);
    };
    currentSlot.nudge = triggerNudge;
    currentSlot.dismiss = async (result) => {
      currentSlot.unregisterEscape?.();
      currentSlot.unregisterEscape = undefined;
      await ctx.dismiss(result);
    };

    const onUpdate = () => setTick((n) => n + 1);
    currentSlot.listeners.add(onUpdate);
    return () => {
      currentSlot.listeners.delete(onUpdate);
      if (nudgeTimerRef.current !== null) {
        clearTimeout(nudgeTimerRef.current);
        nudgeTimerRef.current = null;
      }
    };
  }, [slotKey, ctx.dismiss]);

  // 打开自动聚焦 + 关闭后焦点归位
  useEffect(() => {
    if (typeof document === "undefined") return;
    const active = document.activeElement;
    prevActiveRef.current = active instanceof HTMLElement ? active : null;
    queueMicrotask(() => focusInitialElement(wrapperRef.current));
    return () => {
      const target = prevActiveRef.current;
      prevActiveRef.current = null;
      if (target && target.isConnected) {
        queueMicrotask(() => {
          if (target.isConnected) target.focus({ preventScroll: true });
        });
      }
    };
  }, []);

  // 接入全仓唯一 LIFO Escape 栈（fe-smart-dialog 侧使用 SmartBackType.ignore，防止双套 Esc 冲突）
  useEffect(() => {
    const unregister = registerMoteEscapeLayer(() => {
      const currentSlot = imperativeSlots.get(slotKey);
      if (!currentSlot) return;
      const dismissible = currentSlot.options.dismissible !== false;
      const closeOnEscape = currentSlot.options.closeOnEscape !== false;
      if (dismissible && closeOnEscape) {
        void currentSlot.dismiss();
      } else {
        currentSlot.nudge();
      }
    });
    const slotRef = imperativeSlots.get(slotKey);
    if (slotRef) slotRef.unregisterEscape = unregister;
    return () => {
      unregister();
      const s = imperativeSlots.get(slotKey);
      if (s && s.unregisterEscape === unregister) s.unregisterEscape = undefined;
    };
  }, [slotKey]);

  if (!slot) return null;
  const opts = slot.options;
  const dismissible = opts.dismissible !== false;
  const actions: MoteDialogRenderActions = {
    dismiss: ctx.dismiss,
    nudging,
  };

  const handleClose = () => {
    if (!dismissible) {
      slot.nudge();
      return;
    }
    void ctx.dismiss();
  };

  const resolvedFooter = typeof opts.footer === "function" ? opts.footer(actions) : opts.footer;

  return (
    <div
      ref={wrapperRef}
      tabIndex={-1}
      role="dialog"
      aria-modal="true"
      aria-label={opts.title || "弹窗"}
      className="outline-none"
      onKeyDown={(e) => {
        e.stopPropagation();
        trapFocusOnTabKeyDown(e, wrapperRef.current);
      }}
    >
      {opts.bare ? (
        opts.render(actions)
      ) : (
        <MoteDialogSurface
          title={opts.title ?? ""}
          subtitle={opts.subtitle}
          icon={opts.icon}
          headerExtra={opts.headerExtra}
          customHeader={opts.customHeader}
          size={opts.size ?? "md"}
          maxWidth={opts.maxWidth}
          fixedHeight={opts.fixedHeight}
          maxHeight={opts.maxHeight}
          dismissible={dismissible}
          nudging={nudging}
          footer={resolvedFooter}
          testId={opts.testId}
          onClose={handleClose}
        >
          {opts.render(actions)}
        </MoteDialogSurface>
      )}
    </div>
  );
};

/**
 * 原地热更新已挂载的命令式弹窗（零动画重播、零闪烁），彻底取代全局回调补丁。
 */
export function updateMoteDialog(tag: string, patch: Partial<ShowMoteDialogOptions>): boolean {
  const slot = imperativeSlots.get(tag);
  if (!slot) return false;
  slot.options = { ...slot.options, ...patch };
  for (const listener of slot.listeners) {
    listener();
  }
  return true;
}

export function showMoteDialog<T = unknown>(options: ShowMoteDialogOptions): Promise<T | undefined> {
  const tag = options.tag ?? `mote-imp-${autoImperativeTagSeed++}`;
  const dismissible = options.dismissible !== false;
  const isPermanent = Boolean(options.permanent || !dismissible);

  const existing = imperativeSlots.get(tag);
  if (existing && SmartDialog.checkExist({ tag }) && existing.permanent === isPermanent) {
    existing.options = options;
    for (const listener of existing.listeners) {
      listener();
    }
    return Promise.resolve(undefined);
  }

  if (existing && SmartDialog.checkExist({ tag })) {
    void SmartDialog.dismiss({ tag, force: true });
    imperativeSlots.delete(tag);
  }

  const slot: ImperativeSlotRecord = {
    options,
    listeners: new Set(),
    nudge: () => {},
    dismiss: async (result) => {
      await SmartDialog.dismiss({ tag, result, force: true });
    },
    openedAt: Date.now(),
    permanent: isPermanent,
  };
  imperativeSlots.set(tag, slot);

  return SmartDialog.show<T>({
    tag,
    alignment: Alignment.center,
    animationBuilder: createMoteSmartAnimationBuilder(options.motion ?? "modal"),
    animationTime: MOTE_MOTION.modalEnterMs,
    nonAnimationTypes: [SmartNonAnimationType.continueKeepSingle],
    maskColor: resolveMoteBackdropColor(),
    clickMaskDismiss: false,
    backType: SmartBackType.ignore,
    permanent: isPermanent,
    keepSingle: Boolean(options.tag),
    bindPage: options.bindPage ?? false,
    onMask: () => {
      const current = imperativeSlots.get(tag);
      if (!current) return;
      if (Date.now() - current.openedAt < MOTE_BACKDROP_OPEN_GUARD_MS) return;
      const canDismiss =
        current.options.dismissible !== false && current.options.closeOnBackdrop !== false;
      if (!canDismiss) {
        current.nudge();
        return;
      }
      triggerMoteDismissShield();
      void current.dismiss();
    },
    onDismiss: () => {
      slot.unregisterEscape?.();
      slot.unregisterEscape = undefined;
      const finished = imperativeSlots.get(tag);
      if (finished === slot) {
        imperativeSlots.delete(tag);
      }
      slot.options.onDismiss?.();
    },
    builder: (ctx) => React.createElement(ImperativeDialogGuard, { slotKey: tag, ctx }),
  });
}

export function dismissMoteDialog<T = unknown>(
  tagOrOptions?: string | { readonly tag?: string; readonly result?: T; readonly force?: boolean },
): Promise<void> {
  if (typeof tagOrOptions === "string") {
    return SmartDialog.dismiss({ tag: tagOrOptions, force: true });
  }
  return SmartDialog.dismiss({
    tag: tagOrOptions?.tag,
    result: tagOrOptions?.result,
    force: tagOrOptions?.force,
  });
}

export interface ShowMoteConfirmOptions {
  readonly title: string;
  readonly description: string;
  readonly confirmLabel?: string;
  readonly cancelLabel?: string;
  readonly danger?: boolean;
  readonly tag?: string;
}

/**
 * 供 ViewModel / Service 直接 await 的命令式二次确认弹窗。
 */
export async function showMoteConfirm(options: ShowMoteConfirmOptions): Promise<boolean> {
  const result = await showMoteDialog<boolean>({
    tag: options.tag,
    title: options.title,
    size: "sm",
    footer: ({ dismiss }) => (
      <>
        <MoteButton variant="secondary" onClick={() => void dismiss(false)}>
          {options.cancelLabel ?? "取消"}
        </MoteButton>
        <MoteButton
          variant={options.danger ? "danger" : "primary"}
          onClick={() => void dismiss(true)}
        >
          {options.confirmLabel ?? "确认"}
        </MoteButton>
      </>
    ),
    render: () => (
      <p className="text-[13px] leading-6" style={{ color: "var(--mote-text-secondary)" }}>
        {options.description}
      </p>
    ),
  });
  return result === true;
}
