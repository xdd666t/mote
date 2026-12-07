import React from "react";

export const ZedIcon: React.FC<{ readonly size?: number; readonly className?: string }> = ({
  size = 18,
  className,
}) => (
  <svg
    width={size}
    height={size}
    viewBox="0 0 24 24"
    fill="none"
    aria-hidden="true"
    className={className}
  >
    <rect x="2" y="2" width="20" height="20" rx="5.5" fill="currentColor" fillOpacity="0.14" />
    <path d="M5.5 6H18.5V8.6L10.4 16H18.5V18.5H5.5V15.9L13.6 8.5H5.5V6Z" fill="currentColor" />
  </svg>
);
