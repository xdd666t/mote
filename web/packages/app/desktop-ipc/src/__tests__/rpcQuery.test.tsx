import React from "react";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  AppEnvironmentProvider,
  useAvailabilityQuery,
  useRpcQuery,
  type AppEnvironment,
} from "../index";

afterEach(() => {
  cleanup();
});

function createMockEnv(
  callImpl: (method: string, params?: unknown) => Promise<unknown>,
) {
  const listeners = new Map<string, Set<(payload: unknown) => void>>();
  const callSpy = vi.fn(callImpl);
  const backend = {
    call: callSpy,
    subscribe: vi.fn((topic: string, fn: (payload: unknown) => void) => {
      if (!listeners.has(topic)) listeners.set(topic, new Set());
      listeners.get(topic)!.add(fn);
      return () => {
        listeners.get(topic)?.delete(fn);
      };
    }),
  };
  const env = {
    backend,
    traceManager: {
      get: () => "",
      set: () => {},
    },
  } as unknown as AppEnvironment;

  const emit = (topic: string, payload: unknown) => {
    listeners.get(topic)?.forEach((fn) => fn(payload));
  };

  return { env, callSpy, emit };
}

describe("TanStack Query RPC bridge in @mote/app-desktop-ipc", () => {
  it("loads typed RPC data via useRpcQuery and reuses cache across sibling consumers", async () => {
    const { env, callSpy } = createMockEnv(async (method) => {
      if (method === "diagnostics.queryLogs") {
        return { entries: [{ id: "1", level: "INFO", scope: "core", message: "boot ok", timestamp: 1 }] };
      }
      return {};
    });

    const Consumer: React.FC<{ id: string }> = ({ id }) => {
      const q = useRpcQuery("diagnostics.queryLogs", { limit: 50 });
      return <div data-testid={id}>{(q.data?.entries?.length ?? 0).toString()}</div>;
    };

    render(
      <AppEnvironmentProvider value={env}>
        <Consumer id="c1" />
        <Consumer id="c2" />
      </AppEnvironmentProvider>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("c1").textContent).toBe("1");
      expect(screen.getByTestId("c2").textContent).toBe("1");
    });
    expect(callSpy).toHaveBeenCalledTimes(1);
  });

  it("fetches availability queries via useAvailabilityQuery", async () => {
    const { env, callSpy } = createMockEnv(async (method) => {
      if (method === "host.windowStatus") {
        return { attached: true, nativeReady: true, appVersion: "0.1.0", platformKey: "windows/amd64", httpBaseUrl: "" };
      }
      return {};
    });

    const AvailabilityProbe: React.FC = () => {
      const q = useAvailabilityQuery("host.windowStatus");
      return <div data-testid="ver">{String((q.data as { appVersion?: string } | undefined)?.appVersion ?? "")}</div>;
    };

    render(
      <AppEnvironmentProvider value={env}>
        <AvailabilityProbe />
      </AppEnvironmentProvider>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("ver").textContent).toBe("0.1.0");
    });
    expect(callSpy).toHaveBeenCalledTimes(1);
  });
});
