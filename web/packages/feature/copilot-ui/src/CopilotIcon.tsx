import React from "react";

const COPILOT_PATH =
  "M12 3C7.2 3 3.6 5.6 2.4 9.2L1.2 12.2C.9 13 1.4 13.8 2.2 13.9L3.6 14.1C4.4 17.5 7.7 20 12 20C16.3 20 19.6 17.5 20.4 14.1L21.8 13.9C22.6 13.8 23.1 13 22.8 12.2L21.6 9.2C20.4 5.6 16.8 3 12 3ZM7.6 10.2C9.2 10.2 10.5 11.4 10.5 13C10.5 14.6 9.2 15.8 7.6 15.8C6 15.8 4.8 14.6 4.8 13C4.8 11.4 6 10.2 7.6 10.2ZM16.4 10.2C18 10.2 19.2 11.4 19.2 13C19.2 14.6 18 15.8 16.4 15.8C14.8 15.8 13.5 14.6 13.5 13C13.5 11.4 14.8 10.2 16.4 10.2ZM7.6 11.8C7 11.8 6.5 12.3 6.5 13C6.5 13.7 7 14.2 7.6 14.2C8.2 14.2 8.7 13.7 8.7 13C8.7 12.3 8.2 11.8 7.6 11.8ZM16.4 11.8C15.8 11.8 15.3 12.3 15.3 13C15.3 13.7 15.8 14.2 16.4 14.2C17 14.2 17.5 13.7 17.5 13C17.5 12.3 17 11.8 16.4 11.8Z";

export const CopilotIcon: React.FC<{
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
    clipRule="evenodd"
    aria-hidden="true"
    className={className}
    style={style}
  >
    <path d={COPILOT_PATH} />
  </svg>
);
