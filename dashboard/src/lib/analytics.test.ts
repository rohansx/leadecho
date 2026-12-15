import { describe, expect, it } from "vitest";
import { stripSnapshotUrls } from "./analytics";

describe("stripSnapshotUrls", () => {
  it("drops the query string from replay meta frames", () => {
    const frames = [
      { type: 4, data: { href: "https://leadecho.app/invite?token=secret", width: 1, height: 1 } },
      { type: 3, data: { source: 2 } },
      null,
    ];
    stripSnapshotUrls(frames);
    expect(frames[0]).toEqual({ type: 4, data: { href: "https://leadecho.app/invite", width: 1, height: 1 } });
    expect(frames[1]).toEqual({ type: 3, data: { source: 2 } });
  });

  it("ignores non-arrays", () => {
    expect(() => stripSnapshotUrls(undefined)).not.toThrow();
  });
});
