import type { Row } from "../core/rpc";
import type { RowCache } from "../core/rowcache";
import { charWidth, lineHeight } from "./metrics";
import { lineNumWidth, gutterWidth } from "./theme";

export interface CellPosition {
  row: number;
  col: number;
}

export interface Selection {
  anchor: CellPosition;
  focus: CellPosition;
}

export interface NormalizedRange {
  firstRow: number;
  lastRow: number;
  firstCol: number;
  lastCol: number;
}

export function cellFromPoint(canvasX: number, canvasY: number): CellPosition {
  const row = Math.max(0, Math.floor(canvasY / lineHeight()));
  const textX = canvasX - lineNumWidth - gutterWidth;
  const cw = charWidth();
  const col = textX > 0 ? Math.max(0, Math.floor(textX / cw)) : 0;
  return { row, col };
}

export function normalizedRange(sel: Selection): NormalizedRange {
  if (sel.anchor.row < sel.focus.row) {
    return {
      firstRow: sel.anchor.row,
      lastRow: sel.focus.row,
      firstCol: sel.anchor.col,
      lastCol: sel.focus.col,
    };
  }
  if (sel.anchor.row > sel.focus.row) {
    return {
      firstRow: sel.focus.row,
      lastRow: sel.anchor.row,
      firstCol: sel.focus.col,
      lastCol: sel.anchor.col,
    };
  }
  return {
    firstRow: sel.anchor.row,
    lastRow: sel.anchor.row,
    firstCol: Math.min(sel.anchor.col, sel.focus.col),
    lastCol: Math.max(sel.anchor.col, sel.focus.col),
  };
}

export function isSelectionComplete(sel: Selection): boolean {
  const nr = normalizedRange(sel);
  return nr.firstRow !== nr.lastRow || nr.firstCol !== nr.lastCol;
}

export class SelectionManager {
  sel: Selection | null = null;
  selecting = false;

  startDrag(pos: CellPosition): void {
    this.selecting = true;
    this.sel = { anchor: { ...pos }, focus: { ...pos } };
  }

  continueDrag(pos: CellPosition): void {
    if (!this.selecting || !this.sel) return;
    this.sel.focus = { ...pos };
  }

  endDrag(): Selection | null {
    this.selecting = false;
    if (this.sel && isSelectionComplete(this.sel)) {
      return this.sel;
    }
    this.sel = null;
    return null;
  }

  selectRow(row: number): void {
    this.sel = {
      anchor: { row, col: 0 },
      focus: { row, col: Infinity },
    };
  }

  selectAll(totalRows: number): void {
    if (totalRows <= 0) return;
    this.sel = {
      anchor: { row: 0, col: 0 },
      focus: { row: totalRows - 1, col: Infinity },
    };
  }

  clear(): void {
    this.sel = null;
    this.selecting = false;
  }

  hasSelection(): boolean {
    return this.sel !== null && isSelectionComplete(this.sel);
  }

  getRange(): NormalizedRange | null {
    if (!this.sel || !isSelectionComplete(this.sel)) return null;
    return normalizedRange(this.sel);
  }

  getCopyText(rowCache: RowCache, viewId: string): string {
    const range = this.getRange();
    if (!range) return "";

    const lines: string[] = [];
    for (let r = range.firstRow; r <= range.lastRow; r++) {
      const row = rowCache.get(viewId, r);
      if (!row) {
        lines.push("");
        continue;
      }
      const text = row.t.replace(/\r$/, "");
      if (range.firstRow === range.lastRow) {
        const fc = Math.min(range.firstCol, text.length);
        const lc = Math.min(range.lastCol, text.length);
        lines.push(fc < lc ? text.slice(fc, lc) : text.slice(fc));
      } else if (r === range.firstRow) {
        lines.push(range.firstCol < text.length ? text.slice(range.firstCol) : "");
      } else if (r === range.lastRow) {
        lines.push(range.lastCol > 0 ? text.slice(0, Math.min(range.lastCol, text.length)) : "");
      } else {
        lines.push(text);
      }
    }
    return lines.join("\n");
  }
}
