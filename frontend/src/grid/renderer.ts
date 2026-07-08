import type { Row } from "../core/rpc";
import type { RowCache } from "../core/rowcache";
import { darkTheme, levelColors, levelIndicatorColors, ruleStylePalette, lineNumWidth, gutterWidth, fontSize } from "./theme";
import { charWidth, lineHeight, dpr } from "./metrics";
import { visibleRange, clampScroll, scrollbarMetrics } from "./viewport";
import { SelectionManager, cellFromPoint } from "./selection";
import type { NormalizedRange } from "./selection";
import type { SGRSpan } from "../core/rpc";
import type { Highlighter, MatchSpan } from "./matchhl";

export interface RendererOptions {
  canvas: HTMLCanvasElement;
  rowCache: RowCache;
  viewId: () => string;
  totalRows: () => number;
  onScrollChange?: (scrollTop: number, maxScrollTop: number) => void;
  onCopy?: () => void;
  onRowDoubleClick?: (row: number) => void;
  bookmarkCheck?: (row: number) => boolean;
  highlight?: () => Highlighter | null;
}

export class Renderer {
  private canvas: HTMLCanvasElement;
  private ctx: CanvasRenderingContext2D;
  private rowCache: RowCache;
  private viewId: () => string;
  private totalRows: () => number;
  private onScrollChange?: (scrollTop: number, maxScrollTop: number) => void;
  private onCopy?: () => void;
  private onRowDoubleClick?: (row: number) => void;

  private scrollTop = 0;
  private width = 0;
  private height = 0;
  private dirty = true;
  private rafId = 0;
  private scrollbarDragging = false;
  private dragStartY = 0;
  private dragStartScroll = 0;
  private theme = darkTheme;
  private bookmarkCheck?: (row: number) => boolean;
  private highlight?: () => Highlighter | null;

  sel = new SelectionManager();
  searchMatchRow: number | null = null;

  constructor(opts: RendererOptions) {
    this.canvas = opts.canvas;
    this.rowCache = opts.rowCache;
    this.viewId = opts.viewId;
    this.totalRows = opts.totalRows;
    this.onScrollChange = opts.onScrollChange;
    this.onCopy = opts.onCopy;
    this.onRowDoubleClick = opts.onRowDoubleClick;
    this.bookmarkCheck = opts.bookmarkCheck;
    this.highlight = opts.highlight;

    const ctx = this.canvas.getContext("2d")!;
    this.ctx = ctx;
  }

  init(width: number, height: number): void {
    this.width = width;
    this.height = height;
    const d = dpr();
    this.canvas.width = width * d;
    this.canvas.height = height * d;
    this.canvas.style.width = `${width}px`;
    this.canvas.style.height = `${height}px`;
    this.ctx.setTransform(d, 0, 0, d, 0, 0);
    this.ctx.textBaseline = "top";
    this.ctx.font = `${fontSize}px monospace`;
    this.dirty = true;
    this.scheduleDraw();
  }

  setScrollTop(value: number): void {
    const max = clampScroll(value, this.totalRows(), this.height);
    if (this.scrollTop !== max) {
      this.scrollTop = max;
      this.dirty = true;
      if (this.onScrollChange) {
        const maxScroll = Math.max(0, this.totalRows() * lineHeight() - this.height);
        this.onScrollChange(max, maxScroll);
      }
    }
  }

  getScrollTop(): number {
    return this.scrollTop;
  }

  markDirty(): void {
    this.dirty = true;
    this.scheduleDraw();
  }

  private scheduleDraw(): void {
    if (this.rafId) return;
    this.rafId = requestAnimationFrame(() => {
      this.rafId = 0;
      this.draw();
    });
  }

  private draw(): void {
    if (!this.dirty) {
      this.scheduleDraw();
      return;
    }
    this.dirty = false;

    const ctx = this.ctx;
    const w = this.width;
    const h = this.height;
    const viewId = this.viewId();
    const totalRows = this.totalRows();

    ctx.fillStyle = darkTheme.bg;
    ctx.fillRect(0, 0, w, h);

    if (!viewId || totalRows === 0) {
      this.drawScrollbar(totalRows);
      this.scheduleDraw();
      return;
    }

    const { first, last } = visibleRange({
      scrollTop: this.scrollTop,
      totalRows,
      viewHeight: h,
    });

    const lh = lineHeight();
    const offsetY = -(this.scrollTop - first * lh);
    const textX = lineNumWidth + gutterWidth;

    for (let row = first; row <= last; row++) {
      const y = offsetY + (row - first) * lh;
      if (y + lh < 0 || y > h) continue;

      const cached = this.rowCache.get(viewId, row);
      this.drawRow(ctx, row, cached, y, w, lh);
    }

    const selRange = this.sel.getRange();
    if (selRange) {
      this.drawSelection(ctx, selRange, first, last, w, offsetY, lh);
    }

    if (this.searchMatchRow !== null && this.searchMatchRow >= first && this.searchMatchRow <= last) {
      const sy = offsetY + (this.searchMatchRow - first) * lh;
      if (sy + lh >= 0 && sy <= h) {
        ctx.strokeStyle = "#888888";
        ctx.lineWidth = 1;
        ctx.strokeRect(textX + 1, sy, w - textX - 16, lh);
        ctx.lineWidth = 1;
      }
    }

    this.ensureRange(viewId, first, last);

    this.drawScrollbar(totalRows);
    this.scheduleDraw();
  }

  private ensureRange(viewId: string, first: number, last: number): void {
    this.rowCache.ensure(viewId, first, last, this.totalRows());
  }

  private drawRow(
    ctx: CanvasRenderingContext2D,
    row: number,
    data: Row | undefined,
    y: number,
    w: number,
    lh: number,
  ): void {
    const lw = lineNumWidth;
    const gutterW = gutterWidth;

    const style = data?.s ?? 0;
    const styleBg = style > 0 && style < ruleStylePalette.length ? ruleStylePalette[style] : null;

    if (styleBg) {
      ctx.fillStyle = styleBg;
      ctx.fillRect(0, y, w, lh);
    }

    ctx.fillStyle = darkTheme.lineNumBg;
    ctx.fillRect(0, y, lw, lh);

    if (this.bookmarkCheck?.(row)) {
      ctx.fillStyle = "#888888";
      ctx.fillText("●", 6, y + 2);
    }

    ctx.fillStyle = darkTheme.lineNum;
    ctx.textAlign = "right";
    ctx.fillText(`${row + 1}`, lw - gutterW, y);

    ctx.fillStyle = darkTheme.text;
    ctx.textAlign = "left";
    const textX = lw + gutterW;

    if (!data) {
      const sw = Math.max(100, (w - textX - 20) * 0.6);
      ctx.fillStyle = darkTheme.skeleton;
      ctx.fillRect(textX, y + lh * 0.3, sw, lh * 0.4);
      return;
    }

    const level = data.l ?? 0;
    if (level > 0) {
      const indicatorColor = levelIndicatorColors[level] ?? "transparent";
      ctx.fillStyle = indicatorColor;
      ctx.fillRect(textX, y, 3, lh);
    }

    const levelColor = levelColors[level] ?? darkTheme.text;
    ctx.fillStyle = levelColor;

    const maxChars = Math.floor((w - textX) / charWidth());
    const fullText = data.t.replace(/\r$/, "");
    const cleanText = fullText.length > maxChars ? fullText.slice(0, maxChars) : fullText;

    this.drawMatchHighlight(ctx, data, fullText, cleanText.length, textX, y, lh);

    const sgr = (data as any).sgr as SGRSpan[] | undefined;
    if (sgr && sgr.length > 0) {
      ctx.fillStyle = levelColor;
      this.drawSGRText(ctx, cleanText, sgr, textX, y, lh, levelColor, level);
    } else {
      ctx.fillStyle = levelColor;
      ctx.fillText(cleanText, textX, y);
    }
  }

  private drawMatchHighlight(
    ctx: CanvasRenderingContext2D,
    data: Row,
    fullText: string,
    visibleChars: number,
    textX: number,
    y: number,
    lh: number,
  ): void {
    const hl = this.highlight?.();
    if (!hl) return;

    // Spans are cached on the Row object; rows are replaced on refetch,
    // so only a filter change invalidates the cache.
    const holder = data as Row & { _hlKey?: string; _hl?: MatchSpan[] };
    if (holder._hlKey !== hl.key) {
      holder._hl = hl.spans(fullText);
      holder._hlKey = hl.key;
    }
    const spans = holder._hl;
    if (!spans || spans.length === 0) return;

    const cw = charWidth();
    ctx.fillStyle = this.theme.matchHighlight;
    for (const s of spans) {
      if (s.start >= visibleChars) break;
      const end = Math.min(s.end, visibleChars);
      ctx.fillRect(textX + s.start * cw, y, (end - s.start) * cw, lh);
    }
  }

  private drawSelection(
    ctx: CanvasRenderingContext2D,
    range: NormalizedRange,
    firstVisible: number,
    lastVisible: number,
    w: number,
    offsetY: number,
    lh: number,
  ): void {
    ctx.fillStyle = darkTheme.selection;
    const textX = lineNumWidth + gutterWidth;
    const cw = charWidth();

    for (let row = firstVisible; row <= lastVisible; row++) {
      if (row < range.firstRow || row > range.lastRow) continue;
      const y = offsetY + (row - firstVisible) * lh;
      if (y + lh < 0 || y > this.height) continue;

      if (range.firstRow === range.lastRow) {
        const fc = Math.min(range.firstCol, range.lastCol);
        const lc = Math.max(range.firstCol, range.lastCol);
        ctx.fillRect(textX + fc * cw, y, (lc - fc) * cw, lh);
      } else if (row === range.firstRow) {
        ctx.fillRect(textX + range.firstCol * cw, y, w - textX - range.firstCol * cw, lh);
      } else if (row === range.lastRow) {
        ctx.fillRect(textX, y, Math.min(range.lastCol * cw, w - textX), lh);
      } else {
        ctx.fillRect(textX, y, w - textX, lh);
      }
    }
  }

  getCopyText(): string {
    return this.sel.getCopyText(this.rowCache, this.viewId());
  }

  copySelection(): boolean {
    const text = this.getCopyText();
    if (!text) return false;
    navigator.clipboard.writeText(text).catch(() => {});
    this.sel.clear();
    this.markDirty();
    if (this.onCopy) this.onCopy();
    return true;
  }

  handleMouseDown(canvasX: number, canvasY: number, shiftKey: boolean): void {
    if (this.scrollbarDragging) return;
    const pos = cellFromPoint(canvasX, canvasY);
    this.sel.startDrag(pos);
  }

  handleMouseMove(canvasX: number, canvasY: number): void {
    if (!this.sel.selecting) return;
    const pos = cellFromPoint(canvasX, canvasY);
    this.sel.continueDrag(pos);
    this.markDirty();
  }

  handleMouseUp(): void {
    if (!this.sel.selecting) return;
    this.sel.endDrag();
    this.markDirty();
    if (this.sel.hasSelection()) {
      this.copySelection();
    }
  }

  handleCanvasClick(canvasX: number, canvasY: number): void {
    const pos = cellFromPoint(canvasX, canvasY);
    if (canvasX < lineNumWidth) {
      this.sel.selectRow(pos.row);
      this.markDirty();
      if (this.onCopy) this.onCopy();
    } else {
      this.sel.clear();
      this.markDirty();
    }
  }

  handleDoubleClick(canvasX: number, canvasY: number): void {
    const pos = cellFromPoint(canvasX, canvasY);
    this.sel.clear();
    this.sel.selectRow(pos.row);
    this.markDirty();
    if (this.onRowDoubleClick) {
      this.onRowDoubleClick(pos.row);
    }
  }

  hasSelection(): boolean {
    return this.sel.hasSelection();
  }

  private drawSGRText(
    ctx: CanvasRenderingContext2D,
    text: string,
    spans: SGRSpan[],
    x: number,
    y: number,
    lh: number,
    defaultColor: string,
    _level: number,
  ): void {
    const sorted = [...spans].sort((a, b) => a.st - b.st);
    const cw = charWidth();
    let pos = 0;

    for (const span of sorted) {
      if (span.st > pos) {
        ctx.fillStyle = defaultColor;
        ctx.fillText(text.slice(pos, Math.min(span.st, text.length)), x + pos * cw, y);
        pos = span.st;
      }
      if (pos >= text.length) break;

      const end = Math.min(span.en, text.length);
      if (end <= pos) continue;

      ctx.fillStyle = span.fg || defaultColor;
      const bold = span.b;
      if (bold) {
        ctx.font = `bold ${fontSize}px monospace`;
      }
      ctx.fillText(text.slice(pos, end), x + pos * cw, y);
      if (bold) {
        ctx.font = `${fontSize}px monospace`;
      }

      if (span.u) {
        ctx.strokeStyle = span.fg || defaultColor;
        ctx.lineWidth = 1;
        const uy = y + lh - 2;
        ctx.beginPath();
        ctx.moveTo(x + pos * cw, uy);
        ctx.lineTo(x + end * cw, uy);
        ctx.stroke();
      }

      pos = end;
    }

    if (pos < text.length) {
      ctx.fillStyle = defaultColor;
      ctx.fillText(text.slice(pos), x + pos * cw, y);
    }
  }

  private drawScrollbar(totalRows: number): void {
    const w = this.width;
    const h = this.height;
    const trackW = 10;
    const x = w - trackW - 2;

    const { thumbHeight } = scrollbarMetrics(totalRows, h);
    const maxScroll = Math.max(0, totalRows * lineHeight() - h);
    const scrollRatio = maxScroll > 0 ? this.scrollTop / maxScroll : 0;
    const thumbY = (h - thumbHeight) * scrollRatio;

    this.ctx.globalAlpha = 0.4;
    this.ctx.fillStyle = this.theme.scrollbar;
    this.ctx.fillRect(x, thumbY, trackW, thumbHeight);
    this.ctx.globalAlpha = 1;
  }

  handleWheel(deltaY: number): void {
    const lh = lineHeight();
    const maxStep = 5 * lh;
    const clamped = Math.max(-maxStep, Math.min(maxStep, deltaY * lh));
    this.setScrollTop(this.scrollTop + clamped);
    this.markDirty();
  }

  handleKeyDown(e: KeyboardEvent): boolean {
    const lh = lineHeight();
    const vh = this.height;
    let handled = true;

    switch (e.key) {
      case "ArrowDown":
        this.setScrollTop(this.scrollTop + lh);
        break;
      case "ArrowUp":
        this.setScrollTop(this.scrollTop - lh);
        break;
      case "PageDown":
        this.setScrollTop(this.scrollTop + vh);
        break;
      case "PageUp":
        this.setScrollTop(this.scrollTop - vh);
        break;
      case "Home":
        this.setScrollTop(0);
        break;
      case "End":
        this.setScrollTop(this.totalRows() * lh);
        break;
      default:
        handled = false;
    }

    if (handled) {
      this.markDirty();
    }
    return handled;
  }

  handleScrollbarClick(clientY: number, canvasTop: number): void {
    const totalRows = this.totalRows();
    const h = this.height;
    const maxScroll = Math.max(0, totalRows * lineHeight() - h);
    const ratio = (clientY - canvasTop) / h;
    this.setScrollTop(ratio * maxScroll);
    this.markDirty();
  }

  handleScrollbarDragStart(clientY: number, canvasTop: number): void {
    this.scrollbarDragging = true;
    this.dragStartY = clientY;
    this.dragStartScroll = this.scrollTop;
  }

  handleScrollbarDragMove(clientY: number): void {
    if (!this.scrollbarDragging) return;
    const totalRows = this.totalRows();
    const h = this.height;
    const maxScroll = Math.max(0, totalRows * lineHeight() - h);
    const delta = clientY - this.dragStartY;
    const ratio = delta / h;
    this.setScrollTop(this.dragStartScroll + ratio * maxScroll);
    this.markDirty();
  }

  handleScrollbarDragEnd(): void {
    this.scrollbarDragging = false;
  }

  goToEnd(): void {
    this.setScrollTop(this.totalRows() * lineHeight());
    this.markDirty();
  }

  scrollToRow(row: number): void {
    const lh = lineHeight();
    const centered = Math.max(0, row * lh - this.height / 3);
    this.setScrollTop(centered);
    this.markDirty();
  }

  destroy(): void {
    if (this.rafId) {
      cancelAnimationFrame(this.rafId);
      this.rafId = 0;
    }
  }
}
