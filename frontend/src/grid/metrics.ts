import { fontFamily, fontSize, rowHeight } from "./theme";

let cachedCharWidth = 0;
let cachedDPR = 1;

export function initMetrics(ctx: CanvasRenderingContext2D): void {
  ctx.font = `${fontSize}px ${fontFamily}`;
  const m = ctx.measureText("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789");
  cachedCharWidth = m.width / 62;
  cachedDPR = window.devicePixelRatio || 1;
}

export function charWidth(): number {
  return cachedCharWidth;
}

export function dpr(): number {
  return cachedDPR;
}

export function lineHeight(): number {
  return rowHeight;
}

export function colsForWidth(width: number): number {
  return Math.floor(width / cachedCharWidth);
}

export function setupCanvas(
  canvas: HTMLCanvasElement,
  width: number,
  height: number,
): CanvasRenderingContext2D {
  const d = window.devicePixelRatio || 1;
  canvas.width = width * d;
  canvas.height = height * d;
  canvas.style.width = `${width}px`;
  canvas.style.height = `${height}px`;

  const ctx = canvas.getContext("2d")!;
  ctx.scale(d, d);
  ctx.textBaseline = "top";
  ctx.font = `${fontSize}px ${fontFamily}`;

  cachedDPR = d;
  const m = ctx.measureText("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789");
  cachedCharWidth = m.width / 62;

  return ctx;
}
