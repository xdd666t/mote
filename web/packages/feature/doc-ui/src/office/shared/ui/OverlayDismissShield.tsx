import React from 'react';
import { createPortal } from 'react-dom';

function absorbPointerEvent(e: React.SyntheticEvent): void {
  e.preventDefault();
  e.stopPropagation();
}

/**
 * Transparent click-through guard mounted briefly (200ms) after an overlay closes
 * so rapid double-clicks on a backdrop cannot trigger underlying canvas controls.
 */
export const OverlayDismissShield: React.FC = () => {
  const shield = (
    <div
      aria-hidden="true"
      data-overlay-close-shield="true"
      onPointerDown={absorbPointerEvent}
      onMouseDown={absorbPointerEvent}
      onClick={absorbPointerEvent}
      className="pointer-events-auto fixed inset-0 z-[5500] bg-transparent"
    />
  );

  if (typeof document === 'undefined') return shield;
  return createPortal(shield, document.body);
};
