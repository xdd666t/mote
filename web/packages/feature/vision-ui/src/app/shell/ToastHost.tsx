import React from 'react';
import { usePictureStore } from '../store/usePictureStore';
import { ToastViewport } from '../../shared/ui';

export const ToastHost: React.FC = () => {
  const toasts = usePictureStore((s) => s.toasts);
  const dismissToast = usePictureStore((s) => s.dismissToast);
  return <ToastViewport toasts={toasts} onDismiss={dismissToast} />;
};
