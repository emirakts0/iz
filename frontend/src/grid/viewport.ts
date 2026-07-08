import { lineHeight } from "./metrics";

export interface ViewportState {
  scrollTop: number;
  totalRows: number;
  viewHeight: number;
}

export function visibleRange(state: ViewportState): { first: number; last: number } {
  const first = Math.floor(state.scrollTop / lineHeight());
  const visibleCount = Math.ceil(state.viewHeight / lineHeight()) + 1;
  const last = Math.min(first + visibleCount, state.totalRows - 1);
  return { first: Math.max(0, first), last: Math.max(0, last) };
}

export function clampScroll(
  scrollTop: number,
  totalRows: number,
  viewHeight: number,
): number {
  const maxScroll = Math.max(0, totalRows * lineHeight() - viewHeight);
  return Math.max(0, Math.min(scrollTop, maxScroll));
}

export function scrollToRow(row: number): number {
  return row * lineHeight();
}

export function rowFromScroll(scrollTop: number): number {
  return Math.floor(scrollTop / lineHeight());
}

export function scrollbarMetrics(
  totalRows: number,
  viewHeight: number,
): { thumbHeight: number; thumbPos: number; trackHeight: number } {
  const totalLogical = totalRows * lineHeight();
  const trackHeight = viewHeight;
  if (totalLogical <= viewHeight) {
    return { thumbHeight: trackHeight, thumbPos: 0, trackHeight };
  }
  const thumbHeight = Math.max(20, (viewHeight / totalLogical) * trackHeight);
  return { thumbHeight, thumbPos: 0, trackHeight };
}
