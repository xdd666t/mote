import { create } from 'zustand';
import { createPreferencesSlice } from './preferences-slice';
import { createQueueSlice } from './queue-slice';
import type { PictureStoreState } from './store-types';
import { createWorkspaceSlice } from './workspace-slice';

export const usePictureStore = create<PictureStoreState>()((...args) => ({
  ...createQueueSlice(...args),
  ...createWorkspaceSlice(...args),
  ...createPreferencesSlice(...args),
}));

export {
  flushPendingRemovedAsset,
  hasPendingRemovedAsset,
  UNDO_REMOVE_TTL_MS,
} from './undo-remove-slot';
export type {
  ImportBatchResult,
  PictureStoreState,
  PushToastOptions,
  QueueSortBy,
  RejectedImportItem,
  ReplaceAssetSourceInput,
  SidebarSubPage,
} from './store-types';
