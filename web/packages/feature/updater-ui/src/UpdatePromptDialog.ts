import React from "react";
import { dismissMoteDialog, showMoteDialog } from "@mote/core-design-system";
import {
  registerUpdaterPromptPresenter,
  type UpdatePromptCallbacks,
  type UpdatePromptDialogOptions,
  type UpdaterPromptInfo,
} from "@mote/domain";
import { UpdatePromptModalContent } from "./UpdatePromptModal";

export const UPDATER_PROMPT_DIALOG_TAG = "mote-updater-prompt-modal";

export function showUpdatePromptDialog(
  info: UpdaterPromptInfo,
  onInstall: () => void,
  callbacks?: UpdatePromptCallbacks,
  options?: UpdatePromptDialogOptions,
): void {
  const isForce = Boolean(info.forceUpdate);
  const closeDialog = () => {
    if (isForce) return;
    void dismissMoteDialog(UPDATER_PROMPT_DIALOG_TAG);
  };

  // 同 tag 重复调用由 showMoteDialog 原地热更新，零动画重播与闪烁。
  void showMoteDialog({
    tag: UPDATER_PROMPT_DIALOG_TAG,
    title: isForce ? "必须更新 Mote" : "发现 Mote 新版本",
    bare: true,
    dismissible: !isForce,
    closeOnBackdrop: false,
    permanent: isForce,
    bindPage: false,
    onDismiss: () => {
      if (!isForce) {
        callbacks?.onClose?.();
      }
    },
    render: ({ nudging }) =>
      React.createElement(UpdatePromptModalContent, {
        info,
        primaryLabel: options?.primaryLabel ?? "",
        width: options?.width,
        nudging,
        onInstall,
        onClose: closeDialog,
        callbacks,
      }),
  });
}

export function registerDesktopUpdaterPresenter(): void {
  registerUpdaterPromptPresenter(showUpdatePromptDialog);
}
