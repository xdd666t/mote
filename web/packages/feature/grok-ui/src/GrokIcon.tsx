import React from "react";

export const GrokIcon: React.FC<{ readonly size?: number; readonly className?: string }> = ({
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
    <path
      d="M12 2.5C6.8 2.5 2.5 6.8 2.5 12C2.5 17.2 6.8 21.5 12 21.5C17.2 21.5 21.5 17.2 21.5 12C21.5 10.6 21.2 9.3 20.6 8.1L18.4 10.3C18.6 10.8 18.8 11.4 18.8 12C18.8 15.8 15.8 18.8 12 18.8C8.2 18.8 5.2 15.8 5.2 12C5.2 8.2 8.2 5.2 12 5.2C13.7 5.2 15.2 5.8 16.4 6.8L18.3 4.9C16.6 3.4 14.4 2.5 12 2.5ZM18.9 3.6L9.1 13.4L10.8 15.1L20.6 5.3L18.9 3.6Z"
      fill="currentColor"
    />
  </svg>
);
