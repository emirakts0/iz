import { onMount, onCleanup, createEffect } from "solid-js";
import type { RowCache } from "../core/rowcache";
import { Renderer, type Renderer as RendererType } from "./renderer";
import { setupCanvas } from "./metrics";
import type { Highlighter } from "./matchhl";

interface LogGridProps {
  rowCache: RowCache;
  viewId: () => string;
  totalRows: () => number;
  sourceId?: () => string;
  onScrollChange?: (scrollTop: number, maxScrollTop: number) => void;
  onCopy?: () => void;
  onRowDoubleClick?: (row: number) => void;
  onSearchOpen?: () => void;
  onGotoLine?: () => void;
  onToggleBookmark?: (row: number) => void;
  onExport?: () => void;
  onRendererReady?: (renderer: RendererType) => void;
  jumpToRow?: () => number;
  searchMatchRow?: () => number;
  goToEndSignal?: () => number;
  bookmarkCheck?: (row: number) => boolean;
  highlight?: () => Highlighter | null;
}

export function LogGrid(props: LogGridProps) {
  let canvasRef!: HTMLCanvasElement;
  let containerRef!: HTMLDivElement;
  let renderer: Renderer | null = null;

  onMount(() => {
    const rect = containerRef.getBoundingClientRect();
    const w = rect.width;
    const h = rect.height;

    setupCanvas(canvasRef, w, h);

    renderer = new Renderer({
      canvas: canvasRef,
      rowCache: props.rowCache,
      viewId: props.viewId,
      totalRows: props.totalRows,
      onScrollChange: props.onScrollChange,
      onCopy: props.onCopy,
      onRowDoubleClick: props.onRowDoubleClick,
      bookmarkCheck: props.bookmarkCheck,
      highlight: props.highlight,
    });
    renderer.init(w, h);

    props.onRendererReady?.(renderer);

    const ro = new ResizeObserver((entries) => {
      for (const entry of entries) {
        const cr = entry.contentRect;
        renderer?.init(cr.width, cr.height);
      }
    });
    ro.observe(containerRef);

    containerRef.addEventListener("wheel", onWheel, { passive: false });
    containerRef.addEventListener("mousedown", onMouseDown);
    containerRef.addEventListener("mousemove", onMouseMove2);
    containerRef.addEventListener("mouseup", onMouseUp2);
    containerRef.addEventListener("click", onClick);
    containerRef.addEventListener("dblclick", onDoubleClick);
    document.addEventListener("mousemove", onMouseMove);
    document.addEventListener("mouseup", onMouseUp);
    containerRef.addEventListener("keydown", onKeyDown);

    onCleanup(() => {
      ro.disconnect();
      containerRef.removeEventListener("wheel", onWheel);
      containerRef.removeEventListener("mousedown", onMouseDown);
      containerRef.removeEventListener("mousemove", onMouseMove2);
      containerRef.removeEventListener("mouseup", onMouseUp2);
      containerRef.removeEventListener("click", onClick);
      containerRef.removeEventListener("dblclick", onDoubleClick);
      document.removeEventListener("mousemove", onMouseMove);
      document.removeEventListener("mouseup", onMouseUp);
      containerRef.removeEventListener("keydown", onKeyDown);
      renderer?.destroy();
    });
  });

  createEffect(() => {
    props.totalRows();
    renderer?.markDirty();
  });

  createEffect(() => {
    props.highlight?.();
    renderer?.markDirty();
  });

  createEffect(() => {
    const row = props.jumpToRow?.();
    if (row !== undefined && row >= 0 && renderer) {
      renderer.scrollToRow(row);
    }
  });

  createEffect(() => {
    const row = props.searchMatchRow?.();
    if (renderer) {
      renderer.searchMatchRow = (row !== undefined && row >= 0) ? row : null;
      renderer.markDirty();
    }
  });

  createEffect(() => {
    props.goToEndSignal?.();
    renderer?.goToEnd();
  });

  function onWheel(e: WheelEvent) {
    e.preventDefault();
    renderer?.handleWheel(e.deltaY);
  }

  function onMouseDown(e: MouseEvent) {
    const rect = containerRef.getBoundingClientRect();
    const x = e.clientX - rect.left;
    const y = e.clientY - rect.top;
    const trackW = 10;
    if (x > rect.width - trackW - 4) {
      renderer?.handleScrollbarDragStart(e.clientY, rect.top);
      return;
    }
    renderer?.handleMouseDown(x, y, e.shiftKey);
  }

  function onMouseMove2(e: MouseEvent) {
    const rect = containerRef.getBoundingClientRect();
    const x = e.clientX - rect.left;
    const y = e.clientY - rect.top;
    renderer?.handleMouseMove(x, y);
  }

  function onMouseUp2() {
    renderer?.handleMouseUp();
  }

  function onClick(e: MouseEvent) {
    const rect = containerRef.getBoundingClientRect();
    const x = e.clientX - rect.left;
    const y = e.clientY - rect.top;
    renderer?.handleCanvasClick(x, y);
  }

  function onDoubleClick(e: MouseEvent) {
    const rect = containerRef.getBoundingClientRect();
    const x = e.clientX - rect.left;
    const y = e.clientY - rect.top;
    renderer?.handleDoubleClick(x, y);
  }

  function onMouseMove(e: MouseEvent) {
    renderer?.handleScrollbarDragMove(e.clientY);
  }

  function onMouseUp() {
    renderer?.handleScrollbarDragEnd();
  }

  function onKeyDown(e: KeyboardEvent) {
    const ctrl = e.ctrlKey || e.metaKey;
    if (ctrl && e.key === "c") {
      renderer?.copySelection();
      e.preventDefault();
      return;
    }
    if (ctrl && e.key === "a") {
      renderer?.sel.selectAll(props.totalRows());
      renderer?.markDirty();
      e.preventDefault();
      return;
    }
    if (ctrl && e.key === "f") {
      e.preventDefault();
      props.onSearchOpen?.();
      return;
    }
    if (ctrl && e.key === "g") {
      e.preventDefault();
      props.onGotoLine?.();
      return;
    }
    if (ctrl && e.key === "d") {
      e.preventDefault();
      const selRange = renderer?.sel.getRange();
      if (selRange) {
        for (let r = selRange.firstRow; r <= selRange.lastRow; r++) {
          props.onToggleBookmark?.(r);
        }
      } else {
        const topRow = Math.floor((renderer?.getScrollTop() ?? 0) / 20);
        props.onToggleBookmark?.(topRow);
      }
      return;
    }
    if (ctrl && e.key === "s") {
      e.preventDefault();
      props.onExport?.();
      return;
    }
    if (e.key === "Escape") {
      renderer?.sel.clear();
      renderer?.markDirty();
    }
    renderer?.handleKeyDown(e);
  }

  return (
    <div
      ref={containerRef}
      class="grid-container"
      style={{
        flex: 1,
        overflow: "hidden",
        outline: "none",
        position: "relative",
      }}
      tabIndex={0}
    >
      <canvas
        ref={canvasRef}
        style={{
          display: "block",
          position: "absolute",
          top: 0,
          left: 0,
        }}
      />
    </div>
  );
}
