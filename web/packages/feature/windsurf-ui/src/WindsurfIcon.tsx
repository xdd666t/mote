import React from "react";

const WINDSURF_PATH =
  "M3 17.5C6.2 12.2 10.6 7.8 18.8 5.2L21 8.4C14.8 10.3 11.4 13.6 8.8 18.2L3 17.5ZM7.8 20C11.2 15.8 14.9 13 21.5 11.4L20.4 15.2C15.9 16.2 13.4 18 11.5 20.8L7.8 20Z";

export const WindsurfIcon: React.FC<{
  readonly size?: number;
  readonly className?: string;
  readonly style?: React.CSSProperties;
}> = ({ size = 18, className, style }) => (
  <svg
    width={size}
    height={size}
    viewBox="0 0 24 24"
    fill="currentColor"
    fillRule="evenodd"
    aria-hidden="true"
    className={className}
    style={style}
  >
    <path d={WINDSURF_PATH} />
  </svg>
);
