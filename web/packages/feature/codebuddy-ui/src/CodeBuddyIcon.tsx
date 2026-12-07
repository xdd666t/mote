import React from "react";

export const CodeBuddyIcon: React.FC<{ readonly size?: number; readonly className?: string }> = ({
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
    <path
      d="M8.8 6.2L3 12L8.8 17.8L10.9 15.7L7.2 12L10.9 8.3L8.8 6.2ZM15.2 6.2L13.1 8.3L16.8 12L13.1 15.7L15.2 17.8L21 12L15.2 6.2ZM12 9.4L10.4 12L12 14.6L13.6 12L12 9.4Z"
      fill="currentColor"
    />
  </svg>
);
