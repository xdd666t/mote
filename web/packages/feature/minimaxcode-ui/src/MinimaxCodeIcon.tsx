import React from "react";

export const MinimaxCodeIcon: React.FC<{ readonly size?: number; readonly className?: string }> = ({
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
    <path d="M3.5 18V6H6.8L12 13.2L17.2 6H20.5V18H17.6V10.6L12 18L6.4 10.6V18H3.5Z" fill="currentColor" />
  </svg>
);
