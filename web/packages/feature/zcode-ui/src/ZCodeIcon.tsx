import React from "react";

export const ZCodeIcon: React.FC<{ readonly size?: number; readonly className?: string }> = ({
  size = 18,
  className,
}) => (
  <svg
    width={size}
    height={size}
    viewBox="0 0 24 24"
    fill="none"
    xmlns="http://www.w3.org/2000/svg"
    className={className}
    aria-hidden="true"
  >
    <path d="M4.5 5.5H19.5V8.6L9.8 15.4H19.5V18.5H4.5V15.4L14.2 8.6H4.5V5.5Z" fill="currentColor" />
  </svg>
);
