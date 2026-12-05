import React from "react";
import {
  Alignment,
  SmartAnimationType,
  SmartBackType,
  SmartDialog,
  SmartNonAnimationType,
} from "fe-smart-dialog/react";
import {
  registerUpdaterPromptPresenter,
  type UpdatePromptCallbacks,
  type UpdatePromptDialogOptions,
  type UpdaterPromptInfo,
} from "@mote/domain";
import { UpdatePromptModalContent, type UpdatePromptLiveUpdate } from "./UpdatePromptModal";

const UPDATER_PROMPT_DIALOG_TAG = "mote-updater-prompt-modal";

let activeLiveUpdater: ((next: UpdatePromptLiveUpdate) => void) | null = null;
let activeIsForce = false;
let activeOnCloseCallback: (() => void) | undefined;

export function showUpdatePromptDialog(
  info: UpdaterPromptInfo,
  onInstall: () => void,
  callbacks?: UpdatePromptCallbacks,
  options?: UpdatePromptDialogOptions,
): void {
  const isForce = Boolean(info.forceUpdate);
  activeOnCloseCallback = callbacks?.onClose;
  const closeDialog = () => {
    if (activeIsForce) return;
    void SmartDialog.dismiss({ tag: UPDATER_PROMPT_DIALOG_TAG });
  };

  // 弹窗已挂载且强制模式未切换时直接原地更新状态，避免重播入场动画造成闪烁。
  if (activeLiveUpdater && activeIsForce === isForce) {
    activeLiveUpdater({
      info,
      primaryLabel: options?.primaryLabel ?? "",
      onInstall,
      onClose: closeDialog,
      callbacks,
    });
    return;
  }

  activeIsForce = isForce;
  void SmartDialog.show({
    tag: UPDATER_PROMPT_DIALOG_TAG,
    alignment: Alignment.center,
    animationType: SmartAnimationType.scale,
    nonAnimationTypes: [SmartNonAnimationType.continueKeepSingle],
    backType: isForce ? SmartBackType.block : SmartBackType.normal,
    onBack: isForce ? () => true : undefined,
    clickMaskDismiss: !isForce,
    permanent: isForce,
    keepSingle: true,
    bindPage: false,
    onDismiss: () => {
      activeLiveUpdater = null;
      if (!activeIsForce) {
        activeOnCloseCallback?.();
      }
    },
    builder: () =>
      React.createElement(UpdatePromptModalContent, {
        info,
        primaryLabel: options?.primaryLabel ?? "",
        width: options?.width,
        onInstall,
        onClose: closeDialog,
        callbacks,
        onRegisterLiveUpdater: (updater) => {
          activeLiveUpdater = updater;
        },
      }),
  });
}

export function registerDesktopUpdaterPresenter(): void {
  registerUpdaterPromptPresenter(showUpdatePromptDialog);
}
