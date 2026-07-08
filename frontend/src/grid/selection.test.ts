import { describe, it, expect } from "vitest";
import { SelectionManager, normalizedRange, cellFromPoint, isSelectionComplete } from "./selection";

describe("normalizedRange", () => {
  it("sorts anchor before focus on same row", () => {
    const range = normalizedRange({
      anchor: { row: 5, col: 20 },
      focus: { row: 5, col: 10 },
    });
    expect(range.firstCol).toBe(10);
    expect(range.lastCol).toBe(20);
  });

  it("sorts rows when anchor is below focus", () => {
    const range = normalizedRange({
      anchor: { row: 10, col: 0 },
      focus: { row: 3, col: 5 },
    });
    expect(range.firstRow).toBe(3);
    expect(range.lastRow).toBe(10);
    expect(range.firstCol).toBe(5);
    expect(range.lastCol).toBe(0);
  });

  it("returns same row for single row selection", () => {
    const range = normalizedRange({
      anchor: { row: 7, col: 1 },
      focus: { row: 7, col: 15 },
    });
    expect(range.firstRow).toBe(7);
    expect(range.lastRow).toBe(7);
  });
});

describe("isSelectionComplete", () => {
  it("returns false for point selection", () => {
    expect(
      isSelectionComplete({
        anchor: { row: 1, col: 0 },
        focus: { row: 1, col: 0 },
      }),
    ).toBe(false);
  });

  it("returns true for multi-column selection", () => {
    expect(
      isSelectionComplete({
        anchor: { row: 1, col: 0 },
        focus: { row: 1, col: 5 },
      }),
    ).toBe(true);
  });

  it("returns true for multi-row selection", () => {
    expect(
      isSelectionComplete({
        anchor: { row: 1, col: 0 },
        focus: { row: 3, col: 0 },
      }),
    ).toBe(true);
  });
});

describe("SelectionManager", () => {
  it("starts with no selection", () => {
    const sm = new SelectionManager();
    expect(sm.hasSelection()).toBe(false);
    expect(sm.getRange()).toBeNull();
  });

  it("does not commit point selection", () => {
    const sm = new SelectionManager();
    sm.startDrag({ row: 5, col: 10 });
    sm.continueDrag({ row: 5, col: 10 });
    const result = sm.endDrag();
    expect(result).toBeNull();
  });

  it("commits multi-column drag", () => {
    const sm = new SelectionManager();
    sm.startDrag({ row: 5, col: 0 });
    sm.continueDrag({ row: 5, col: 20 });
    const result = sm.endDrag();
    expect(result).not.toBeNull();
    expect(sm.hasSelection()).toBe(true);
  });

  it("clears selection", () => {
    const sm = new SelectionManager();
    sm.startDrag({ row: 0, col: 0 });
    sm.continueDrag({ row: 0, col: 10 });
    sm.endDrag();
    expect(sm.hasSelection()).toBe(true);
    sm.clear();
    expect(sm.hasSelection()).toBe(false);
  });

  it("selectAll sets full range", () => {
    const sm = new SelectionManager();
    sm.selectAll(100);
    const range = sm.getRange();
    expect(range).not.toBeNull();
    expect(range!.firstRow).toBe(0);
    expect(range!.lastRow).toBe(99);
    expect(range!.firstCol).toBe(0);
    expect(range!.lastCol).toBe(Infinity);
  });

  it("selectRow selects entire row", () => {
    const sm = new SelectionManager();
    sm.selectRow(42);
    const range = sm.getRange();
    expect(range).not.toBeNull();
    expect(range!.firstRow).toBe(42);
    expect(range!.lastRow).toBe(42);
    expect(range!.firstCol).toBe(0);
    expect(range!.lastCol).toBe(Infinity);
  });

  it("getCopyText returns empty for no selection", () => {
    const sm = new SelectionManager();
    expect(sm.getCopyText(null as any, "")).toBe("");
  });
});
