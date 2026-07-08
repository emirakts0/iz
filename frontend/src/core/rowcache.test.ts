import { describe, it, expect, vi, beforeEach } from "vitest";
import { RowCache } from "./rowcache";
import { getRows } from "./rpc";
import type { Row } from "./rpc";

vi.mock("./rpc", () => ({
  getRows: vi.fn(),
}));

const mockGetRows = vi.mocked(getRows);

function makeBatch(start: number, count: number) {
  const rows: Row[] = [];
  for (let i = 0; i < count; i++) {
    rows.push({ i: start + i, t: `line ${start + i}`, l: 0 } as Row);
  }
  return { g: 1, rg: 0, r: rows };
}

function flush(): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, 0));
}

describe("RowCache.ensure", () => {
  let onBlockReady: ReturnType<typeof vi.fn>;
  let cache: RowCache;

  beforeEach(() => {
    vi.clearAllMocks();
    mockGetRows.mockImplementation(async (_viewId, start, count) =>
      makeBatch(start, count),
    );
    onBlockReady = vi.fn();
    cache = new RowCache({ onBlockReady });
  });

  it("fetches the visible block on first ensure (regression: block 0 never fetched)", async () => {
    cache.ensure("v", 0, 50, 100);
    await flush();

    expect(mockGetRows).toHaveBeenCalledWith("v", 0, 256);
    expect(cache.get("v", 0)?.t).toBe("line 0");
    expect(cache.get("v", 42)?.t).toBe("line 42");
    expect(onBlockReady).toHaveBeenCalled();
  });

  it("does not re-fetch a block that is already loading", async () => {
    cache.ensure("v", 0, 50, 100000);
    cache.ensure("v", 0, 50, 100000);
    await flush();

    const calls = mockGetRows.mock.calls.filter(([, start]) => start === 0);
    expect(calls.length).toBe(1);
  });

  it("prefetches neighbor blocks", async () => {
    cache.ensure("v", 300, 350, 100000);
    await flush();

    const starts = mockGetRows.mock.calls.map(([, start]) => start).sort((a, b) => a - b);
    // visible block 1 (256) plus backward block 0 and forward blocks 2,3
    expect(starts).toEqual([0, 256, 512, 768]);
  });

  it("refetches after invalidateBlock (regression: appended tail rows never refetched)", async () => {
    cache.ensure("v", 0, 50, 100);
    await flush();
    expect(cache.get("v", 10)).toBeDefined();

    cache.invalidateBlock("v", 10);
    expect(cache.get("v", 10)).toBeUndefined();

    cache.ensure("v", 0, 50, 200);
    await flush();
    expect(cache.get("v", 10)).toBeDefined();
    const calls = mockGetRows.mock.calls.filter(([, start]) => start === 0);
    expect(calls.length).toBe(2);
  });

  it("invalidateView drops all blocks of a view", async () => {
    cache.ensure("v1", 0, 50, 100);
    cache.ensure("v2", 0, 50, 100);
    await flush();

    cache.invalidateView("v1");
    expect(cache.get("v1", 0)).toBeUndefined();
    expect(cache.get("v2", 0)).toBeDefined();
  });

  it("drops the block on fetch failure so it can be retried", async () => {
    mockGetRows.mockRejectedValueOnce(new Error("boom"));
    cache.ensure("v", 0, 50, 100);
    await flush();
    expect(cache.get("v", 0)).toBeUndefined();

    cache.ensure("v", 0, 50, 100);
    await flush();
    expect(cache.get("v", 0)).toBeDefined();
  });
});
