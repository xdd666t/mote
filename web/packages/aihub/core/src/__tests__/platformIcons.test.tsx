import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render } from "@testing-library/react";
import { PlatformList, PlatformLogoIcon } from "../index";

afterEach(cleanup);

describe("PlatformLogoIcon official brand SVGs", () => {
  it("renders distinct official filled brand SVGs for all 7 platforms", () => {
    const seenPaths = new Set<string>();

    for (const platform of PlatformList) {
      const { container, unmount } = render(<PlatformLogoIcon platform={platform} size={18} />);
      const svg = container.querySelector("svg");
      expect(svg).not.toBeNull();
      expect(svg?.getAttribute("data-platform-icon")).toBe(platform);
      expect(svg?.getAttribute("fill")).toBe("currentColor");
      expect(svg?.getAttribute("fill-rule")).toBe("evenodd");
      expect(svg?.getAttribute("width")).toBe("18");
      expect(svg?.getAttribute("height")).toBe("18");

      const paths = Array.from(container.querySelectorAll("path"));
      expect(paths.length).toBeGreaterThanOrEqual(1);
      const signature = paths.map((p) => p.getAttribute("d") ?? "").join("|");
      expect(signature.length).toBeGreaterThan(40);
      expect(seenPaths.has(signature)).toBe(false);
      seenPaths.add(signature);

      unmount();
    }

    expect(seenPaths.size).toBe(7);
  });
});
