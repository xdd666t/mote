import {
  registerFeatureManifests,
  unregisterFeatureManifests,
  type FeatureManifest,
} from "@mote/core-navigation";
import { BoundlessWorkshopHost } from "./BoundlessWorkshopHost";
import {
  buildBoundlessFeatureManifest,
  type BoundlessStatusSnapshot,
} from "./fusionBridge";

export const KNOWN_BOUNDLESS_WORKSHOP_IDS: readonly string[] = [
  "vision",
  "doc",
  "media",
  "sysgeek",
  "engines",
];

const activeBoundlessRouteIds = new Set<string>();
const ackedInstallIds = new Set<string>();

/**
 * 将无界模块最新状态快照幂等同步到 Mote 导航注册表：
 * - 未安装：清理任何遗留无界路由及历史固化记录（默认绝不自动占满侧边栏）；
 * - 初次安装或旧版迁入（needsInitialPinReset）：先剥离旧固化再注册节点，确保默认不固定；
 * - 卸载：立即从导航注册表移除，并彻底清理侧栏固定与嗅探规则。
 */
export function syncBoundlessSnapshotToRegistry(
  snapshot: BoundlessStatusSnapshot,
  onAckInitialPins?: (installId: string) => void,
): void {
  const manifest = snapshot.manifest;
  const shouldExpose =
    snapshot.installed &&
    snapshot.running &&
    Boolean(snapshot.endpointUrl) &&
    Boolean(manifest?.workshops?.length);

  if (!snapshot.installed) {
    ackedInstallIds.clear();
    const prevIds = Array.from(new Set([...KNOWN_BOUNDLESS_WORKSHOP_IDS, ...activeBoundlessRouteIds]));
    activeBoundlessRouteIds.clear();
    unregisterFeatureManifests(prevIds, { purgePinned: true });
    return;
  }

  if (!shouldExpose || !manifest) {
    const prevIds = Array.from(activeBoundlessRouteIds);
    activeBoundlessRouteIds.clear();
    if (prevIds.length > 0) {
      unregisterFeatureManifests(prevIds, { purgePinned: false });
    }
    return;
  }

  const enabledSet =
    snapshot.enabledWorkshops.length > 0 ? new Set(snapshot.enabledWorkshops) : null;
  const nextWorkshops = manifest.workshops.filter((ws) => !enabledSet || enabledSet.has(ws.id));
  const nextIds = new Set(nextWorkshops.map((ws) => ws.id));

  if (snapshot.needsInitialPinReset) {
    const resetIds = Array.from(
      new Set([
        ...KNOWN_BOUNDLESS_WORKSHOP_IDS,
        ...manifest.workshops.map((w) => w.id),
        ...activeBoundlessRouteIds,
      ]),
    );
    activeBoundlessRouteIds.clear();
    unregisterFeatureManifests(resetIds, { purgePinned: true });
  } else {
    const removedIds: string[] = [];
    for (const id of activeBoundlessRouteIds) {
      if (!nextIds.has(id)) {
        removedIds.push(id);
        activeBoundlessRouteIds.delete(id);
      }
    }
    if (removedIds.length > 0) {
      unregisterFeatureManifests(removedIds, { purgePinned: true });
    }
  }

  const endpointUrl = snapshot.endpointUrl;
  const sessionToken = snapshot.sessionToken;
  const nativeBackend = snapshot.nativeBackend;
  const version = snapshot.version;

  const featureManifests: FeatureManifest[] = nextWorkshops.map((ws) => {
    activeBoundlessRouteIds.add(ws.id);
    return buildBoundlessFeatureManifest(ws, {
      nativeBackend,
      renderPage: () => (
        <BoundlessWorkshopHost
          workshop={ws}
          endpointUrl={endpointUrl}
          sessionToken={sessionToken}
          nativeBackend={nativeBackend}
          version={version}
        />
      ),
    });
  });

  if (featureManifests.length > 0) {
    registerFeatureManifests(featureManifests);
  }

  if (
    snapshot.needsInitialPinReset &&
    snapshot.installId &&
    onAckInitialPins &&
    !ackedInstallIds.has(snapshot.installId)
  ) {
    ackedInstallIds.add(snapshot.installId);
    onAckInitialPins(snapshot.installId);
  }
}

export function clearBoundlessRegisteredRoutes(purgePinned = false): void {
  ackedInstallIds.clear();
  const prevIds = Array.from(activeBoundlessRouteIds);
  activeBoundlessRouteIds.clear();
  if (prevIds.length > 0) {
    unregisterFeatureManifests(prevIds, { purgePinned });
  }
}
