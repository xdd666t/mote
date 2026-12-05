import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { UpdatePromptModalContent } from "../UpdatePromptModal";

describe("UpdatePromptModalContent", () => {
  it("renders downloading progress and disables primary button", () => {
    render(
      <UpdatePromptModalContent
        info={{
          currentVersion: "0.1.0",
          latestVersion: "0.1.1",
          phase: "Downloading",
          progressPercent: 64,
          releaseNotes: "- 新增免 Token 更新",
          message: "正在下载更新包...",
        }}
        onInstall={vi.fn()}
        onClose={vi.fn()}
      />,
    );

    expect(screen.getByTestId("updater-progress-bar")).toBeTruthy();
    expect((screen.getByTestId("updater-primary-btn") as HTMLButtonElement).disabled).toBe(true);
    expect(screen.getByText("- 新增免 Token 更新")).toBeTruthy();
  });

  it("triggers install on Ready and supports skip/later when not forced", () => {
    const onInstall = vi.fn();
    const onClose = vi.fn();
    const onSkipVersion = vi.fn();
    render(
      <UpdatePromptModalContent
        info={{
          currentVersion: "0.1.0",
          latestVersion: "0.1.2",
          readyToInstall: true,
          phase: "Ready",
          progressPercent: 100,
          releaseNotes: "- 修复打包细节",
        }}
        onInstall={onInstall}
        onClose={onClose}
        callbacks={{ onSkipVersion }}
      />,
    );

    fireEvent.click(screen.getByTestId("updater-primary-btn"));
    expect(onInstall).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByTestId("updater-skip-btn"));
    expect(onSkipVersion).toHaveBeenCalledWith("0.1.2");
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("hides close/skip/later buttons in forceUpdate mode", () => {
    render(
      <UpdatePromptModalContent
        info={{
          currentVersion: "0.1.0",
          latestVersion: "0.1.3",
          readyToInstall: true,
          forceUpdate: true,
          phase: "Ready",
        }}
        onInstall={vi.fn()}
        onClose={vi.fn()}
      />,
    );

    expect(screen.queryByTestId("updater-close-btn")).toBeNull();
    expect(screen.queryByTestId("updater-skip-btn")).toBeNull();
    expect(screen.queryByTestId("updater-later-btn")).toBeNull();
    expect(screen.getByText("强制更新")).toBeTruthy();
  });
});
