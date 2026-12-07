import React from "react";

export const GeminiDesktopIcon: React.FC<{ readonly size?: number; readonly className?: string }> = ({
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
    <path
      d="M12 2.2C12.8 7.5 16.5 11.2 21.8 12C16.5 12.8 12.8 16.5 12 21.8C11.2 16.5 7.5 12.8 2.2 12C7.5 11.2 11.2 7.5 12 2.2Z"
      fill="currentColor"
    />
  </svg>
);
