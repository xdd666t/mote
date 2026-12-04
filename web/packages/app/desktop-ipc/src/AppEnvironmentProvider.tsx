import React, { createContext, useContext } from "react";
import type { OperationTraceManager } from "@mote/core-persistence";
import type { BackendClient } from "./BackendClient";

export interface AppEnvironment {
  readonly backend: BackendClient;
  readonly traceManager: OperationTraceManager;
}

const AppEnvironmentContext = createContext<AppEnvironment | null>(null);

export const AppEnvironmentProvider: React.FC<{
  readonly value: AppEnvironment;
  readonly children: React.ReactNode;
}> = ({ value, children }) => (
  <AppEnvironmentContext.Provider value={value}>
    {children}
  </AppEnvironmentContext.Provider>
);

export function useAppEnvironment(): AppEnvironment {
  const env = useContext(AppEnvironmentContext);
  if (!env) {
    throw new Error("useAppEnvironment must be used inside AppEnvironmentProvider");
  }
  return env;
}
