import React from "react";
import { AlertTriangle, RotateCcw } from "lucide-react";
import { isDynamicImportError } from "./chunkLoadRecovery";
import { MoteButton } from "./controls";

export interface MoteErrorBoundaryProps {
  readonly title?: string;
  readonly description?: string;
  readonly resetKey?: string | number;
  readonly fallbackActionLabel?: string;
  readonly onFallbackAction?: () => void;
  readonly onReloadWindow?: () => void;
  readonly children: React.ReactNode;
}

interface MoteErrorBoundaryState {
  readonly error: Error | null;
}

/**
 * 统一 React 渲染异常隔离边界：
 * 单个页面或子面板发生运行时异常时就地降级并提供一键恢复，严禁击穿导致整窗白屏锁死。
 */
export class MoteErrorBoundary extends React.Component<
  MoteErrorBoundaryProps,
  MoteErrorBoundaryState
> {
  override state: MoteErrorBoundaryState = { error: null };

  static getDerivedStateFromError(error: Error): MoteErrorBoundaryState {
    return { error };
  }

  override componentDidCatch(error: Error, info: React.ErrorInfo): void {
    console.error("[MoteErrorBoundary]", error, info.componentStack);
  }

  override componentDidUpdate(prevProps: MoteErrorBoundaryProps): void {
    if (this.state.error && prevProps.resetKey !== this.props.resetKey) {
      this.setState({ error: null });
    }
  }

  private readonly handleRetry = () => {
    if (isDynamicImportError(this.state.error)) {
      if (this.props.onReloadWindow) {
        this.props.onReloadWindow();
        return;
      }
      if (typeof window !== "undefined") {
        window.location.reload();
        return;
      }
    }
    this.setState({ error: null });
  };

  private readonly handleFallback = () => {
    this.setState({ error: null });
    this.props.onFallbackAction?.();
  };

  override render(): React.ReactNode {
    const { error } = this.state;
    if (!error) {
      return this.props.children;
    }

    const isChunkError = isDynamicImportError(error);
    const title = this.props.title ?? "当前页面渲染异常";
    const description = isChunkError
      ? "页面静态资源版本已变更或加载中断，重新加载窗口即可恢复。"
      : (this.props.description ?? "组件渲染时遇到意外错误，已自动隔离以防整窗白屏。");
    const retryLabel = isChunkError ? "重新加载窗口" : "重试加载";

    return (
      <div
        role="alert"
        data-testid="mote-error-boundary-fallback"
        className="flex h-full min-h-[260px] w-full items-center justify-center p-6"
      >
        <div
          className="flex w-full max-w-md flex-col gap-3 rounded-[14px] p-5"
          style={{
            backgroundColor: "var(--mote-surface)",
            border: "1px solid var(--mote-border)",
          }}
        >
          <div className="flex items-start gap-3">
            <span
              className="mt-0.5 inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-[10px]"
              style={{
                backgroundColor: "var(--mote-danger-soft)",
                color: "var(--mote-danger)",
              }}
            >
              <AlertTriangle size={16} />
            </span>
            <div className="min-w-0 flex-1">
              <div
                className="text-sm font-semibold"
                style={{ color: "var(--mote-text-primary)" }}
              >
                {title}
              </div>
              <p
                className="mt-1 text-xs leading-5"
                style={{ color: "var(--mote-text-secondary)" }}
              >
                {description}
              </p>
            </div>
          </div>

          {error.message && (
            <div
              className="max-h-24 overflow-auto rounded-[9px] px-3 py-2 font-mono text-[11px] break-all select-text"
              style={{
                backgroundColor: "var(--mote-surface-subtle)",
                color: "var(--mote-text-tertiary)",
                border: "1px solid var(--mote-border)",
              }}
            >
              {error.message}
            </div>
          )}

          <div className="flex items-center justify-end gap-2 pt-1">
            {this.props.fallbackActionLabel && this.props.onFallbackAction && (
              <MoteButton size="sm" variant="secondary" onClick={this.handleFallback}>
                {this.props.fallbackActionLabel}
              </MoteButton>
            )}
            <MoteButton
              size="sm"
              variant="primary"
              icon={<RotateCcw size={12} />}
              onClick={this.handleRetry}
            >
              {retryLabel}
            </MoteButton>
          </div>
        </div>
      </div>
    );
  }
}
