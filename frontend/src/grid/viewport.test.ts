import { describe, it, expect } from "vitest";
import { visibleRange, clampScroll, scrollToRow, rowFromScroll } from "./viewport";

describe("viewport", () => {
  it("visibleRange - basic", () => {
    const state = { scrollTop: 0, totalRows: 100, viewHeight: 200 };
    const { first, last } = visibleRange(state);
    expect(first).toBe(0);
    expect(last).toBeGreaterThan(0);
  });

  it("visibleRange - scrolled down", () => {
    const state = { scrollTop: 500, totalRows: 1000, viewHeight: 200 };
    const { first } = visibleRange(state);
    expect(first).toBeGreaterThan(0);
  });

  it("visibleRange - near end", () => {
    const state = { scrollTop: 9900, totalRows: 1000, viewHeight: 200 };
    const { last } = visibleRange(state);
    expect(last).toBeLessThanOrEqual(999);
  });

  it("clampScroll - within range", () => {
    expect(clampScroll(0, 100, 200)).toBe(0);
    expect(clampScroll(1000, 100, 200)).toBeGreaterThan(0);
  });

  it("clampScroll - negative clamp", () => {
    expect(clampScroll(-100, 100, 200)).toBe(0);
  });

  it("scrollToRow", () => {
    const scrollTop = scrollToRow(42);
    expect(scrollTop).toBe(42 * 20);
  });

  it("rowFromScroll", () => {
    expect(rowFromScroll(420)).toBe(21);
  });
});
