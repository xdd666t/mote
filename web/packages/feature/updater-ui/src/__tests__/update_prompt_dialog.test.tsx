import { afterEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { dismissMoteDialog, MoteOverlayProvider } from "@mote/core-design-system";
import { showUpdatePromptDialog, UPDATER_PROMPT_DIALOG_TAG } from "../UpdatePromptDialog";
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

describe("showUpdatePromptDialog (Unified Imperative Facade)", () => {
  afterEach(async () => {
    await dismissMoteDialog({ tag: UPDATER_PROMPT_DIALOG_TAG, force: true });
  });

  it("updates in-place without remounting and closes cleanly on Escape when not forced", async () => {
    const onClose = vi.fn();
    render(
      <MoteOverlayProvider>
        <div>root</div>
      </MoteOverlayProvider>,
    );

    act(() => {
      showUpdatePromptDialog(
        {
          currentVersion: "0.1.0",
          latestVersion: "0.1.5",
          phase: "Downloading",
          progressPercent: 40,
          message: "正在下载更新...",
        },
        vi.fn(),
        { onClose },
      );
    });

    await waitFor(() => {
      expect(screen.getByTestId("mote-updater-modal")).toBeTruthy();
      expect(screen.getByText("40%")).toBeTruthy();
    });

    // 同 tag 原地更新为 Ready，不重播入场动画
    act(() => {
      showUpdatePromptDialog(
        {
          currentVersion: "0.1.0",
          latestVersion: "0.1.5",
          phase: "Ready",
          readyToInstall: true,
          progressPercent: 100,
        },
        vi.fn(),
        { onClose },
      );
    });

    await waitFor(() => {
      expect(screen.getByTestId("updater-phase-ready")).toBeTruthy();
    });

    fireEvent.keyDown(window, { key: "Escape" });
    await waitFor(() => {
      expect(onClose).toHaveBeenCalledTimes(1);
    });
  });

  it("blocks Escape and triggers nudge in forceUpdate mode", async () => {
    const onClose = vi.fn();
    render(
      <MoteOverlayProvider>
        <div>root</div>
      </MoteOverlayProvider>,
    );

    act(() => {
      showUpdatePromptDialog(
        {
          currentVersion: "0.1.0",
          latestVersion: "0.2.0",
          phase: "Ready",
          readyToInstall: true,
          forceUpdate: true,
        },
        vi.fn(),
        { onClose },
      );
    });

    await waitFor(() => {
      expect(screen.getByTestId("mote-updater-modal")).toBeTruthy();
    });

    fireEvent.keyDown(window, { key: "Escape" });
    expect(onClose).not.toHaveBeenCalled();
    expect(screen.getByTestId("mote-updater-modal").getAttribute("data-nudging")).toBe("true");
  });
});
