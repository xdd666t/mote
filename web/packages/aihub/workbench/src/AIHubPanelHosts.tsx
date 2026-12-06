import React from "react";
import { AutomationPanel } from "@mote/aihub-automation";
import { InstancesPanel } from "@mote/aihub-instances";
import { AIHubStoreContext } from "@mote/aihub-core";
import { DefaultAIHubSettings, type AIPlatformId } from "@mote/aihub-core";

export const AIHubInstancesHost: React.FC<{
  readonly platform: AIPlatformId;
}> = ({ platform }) => {
  const store = AIHubStoreContext.useStoreApi();
  const { snap, busyInstanceId, batchBusy } = AIHubStoreContext.useShallowSelector((s) => ({
    snap: s.snapshot,
    busyInstanceId: s.busyInstanceId,
    batchBusy: s.batchBusy,
  }));
  if (!snap) return null;
  const privacy = snap.settings.privacyMode;

  return (
    <InstancesPanel
      platform={platform}
      instances={snap.instances ?? []}
      proxyProfiles={snap.proxyProfiles}
      fingerprintProfiles={snap.fingerprintProfiles}
      platformDefaultProxy={snap.platformDefaultProxies?.[platform]}
      codexAccounts={snap.codexAccounts}
      antigravityAccounts={snap.antigravityAccounts}
      workBuddyAccounts={snap.workBuddyAccounts}
      traeAccounts={snap.traeAccounts}
      qoderAccounts={snap.qoderAccounts}
      kiroAccounts={snap.kiroAccounts}
      cursorAccounts={snap.cursorAccounts}
      privacyMode={privacy}
      busyInstanceId={busyInstanceId}
      batchBusy={batchBusy}
      onUpsertInstance={(form) => store.getState().upsertInstance(form)}
      onDeleteInstance={(id) => store.getState().deleteInstance(id)}
      onStartInstance={(id) => store.getState().startInstance(id)}
      onStopInstance={(id, force) => store.getState().stopInstance(id, force)}
      onStopAll={(p, force) => store.getState().stopAllInstances(p, force)}
      onPreflightInstance={(id, probe) => store.getState().preflightInstance(id, probe)}
      onCloneInstance={(id, n) => store.getState().cloneInstance(id, n)}
      onResetInstanceProfile={(id, keep) => store.getState().resetInstanceProfile(id, keep)}
      onFocusInstanceWindow={(id) => store.getState().focusInstanceWindow(id)}
      onBootstrapQoderInstance={(id) => store.getState().bootstrapQoderInstance(id)}
      onUpsertProxyProfile={(inP) => store.getState().upsertProxyProfile(inP)}
      onDeleteProxyProfile={(id) => store.getState().deleteProxyProfile(id)}
      onProbeProxyProfile={(id) => store.getState().probeProxyProfile(id)}
      onProbeAllProxies={() => store.getState().probeAllProxies()}
      onProbeProxyBinding={(p, acc, cfg) => store.getState().probeProxyBinding(p, acc, cfg)}
      onSetPlatformDefaultProxy={(p, cfg) => store.getState().setPlatformDefaultProxy(p, cfg)}
      onUpsertFingerprintProfile={(inF) => store.getState().upsertFingerprintProfile(inF)}
      onGenerateFingerprintProfile={(n, h) => store.getState().generateFingerprintProfile(n, h)}
      onCaptureHostFingerprint={(p, n) => store.getState().captureHostFingerprint(p, n)}
      onDeleteFingerprintProfile={(id) => store.getState().deleteFingerprintProfile(id)}
      onOpenDir={(path) => void store.getState().openPath(path)}
      onPickDirectory={(t) => store.getState().pickDirectory(t)}
      onCopyText={(t, lbl) => void store.getState().copyText(t, lbl)}
    />
  );
};

export const AIHubAutomationHost: React.FC<{
  readonly platform: AIPlatformId;
}> = ({ platform }) => {
  const store = AIHubStoreContext.useStoreApi();
  const { snap, busyWakeupId } = AIHubStoreContext.useShallowSelector((s) => ({
    snap: s.snapshot,
    busyWakeupId: s.busyWakeupId,
  }));
  if (!snap) return null;
  const settings = snap.settings ?? DefaultAIHubSettings;

  return (
    <AutomationPanel
      platform={platform}
      settings={settings}
      groups={snap.groups ?? []}
      codexAccounts={snap.codexAccounts}
      antigravityAccounts={snap.antigravityAccounts}
      wakeupTasks={snap.wakeupTasks ?? []}
      privacyMode={settings.privacyMode}
      busyWakeupId={busyWakeupId}
      onSaveSettings={(patch) => store.getState().updateSettings(patch)}
      onUpsertWakeupTask={(form) => store.getState().upsertWakeupTask(form)}
      onDeleteWakeupTask={(id) => store.getState().deleteWakeupTask(id)}
      onRunWakeupTaskNow={(id) => store.getState().runWakeupTaskNow(id)}
      onListWakeupHistory={(p) => store.getState().listWakeupHistory(p)}
      onOpenSettings={() => store.getState().setSettingsDialogOpen(true)}
    />
  );
};
