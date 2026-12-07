import React from "react";

export const T3CodeIcon: React.FC<{ readonly size?: number; readonly className?: string }> = ({
  size = 18,
  className,
}) => (
  <svg
    width={size}
    height={size}
    viewBox="0 0 24 24"
    fill="none"
    className={className}
    aria-hidden="true"
  >
    <rect x="2" y="2" width="20" height="20" rx="5.5" fill="currentColor" fillOpacity="0.14" />
    <path
      d="M4.2 6.8H12.8V9.2H9.8V17.4H7.2V9.2H4.2V6.8ZM13.8 7.3H19.4V9.5H16.8L19.6 11.7V13.3C19.6 16.0 17.8 17.7 15.0 17.7C13.5 17.7 12.4 17.2 11.7 16.4L13.2 14.7C13.7 15.1 14.3 15.5 15.0 15.5C16.2 15.5 17.0 14.8 17.0 13.7C17.0 12.6 16.2 12.1 14.8 12.1H14.0V10.3L16.3 9.2H13.8V7.3Z"
      fill="currentColor"
    />
  </svg>
);
