import React from "react";
import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { MoteErrorBoundary } from "../MoteErrorBoundary";

const ThrowingChild: React.FC<{ shouldThrow: boolean }> = ({ shouldThrow }) => {
  if (shouldThrow) {
    throw new Error("Simulated render crash");
  }
  return <div data-testid="healthy-child">OK</div>;
};

describe("MoteErrorBoundary", () => {
  it("isolates render errors and recovers on fallback action or resetKey change", () => {
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    const onFallback = vi.fn();

    const { rerender } = render(
      <MoteErrorBoundary
        resetKey="tab-a"
        title="测试模块异常"
        fallbackActionLabel="返回首页"
        onFallbackAction={onFallback}
      >
        <ThrowingChild shouldThrow />
      </MoteErrorBoundary>,
    );

    expect(screen.getByTestId("mote-error-boundary-fallback")).toBeTruthy();
    expect(screen.getByText("测试模块异常")).toBeTruthy();
    expect(screen.getByText("Simulated render crash")).toBeTruthy();

    fireEvent.click(screen.getByText("返回首页"));
    expect(onFallback).toHaveBeenCalledTimes(1);

    // resetKey 变更后自动恢复正常渲染
    rerender(
      <MoteErrorBoundary
        resetKey="tab-b"
        title="测试模块异常"
        fallbackActionLabel="返回首页"
        onFallbackAction={onFallback}
      >
        <ThrowingChild shouldThrow={false} />
      </MoteErrorBoundary>,
    );

    expect(screen.getByTestId("healthy-child")).toBeTruthy();
    expect(screen.queryByTestId("mote-error-boundary-fallback")).toBeNull();
    errorSpy.mockRestore();
  });
});
