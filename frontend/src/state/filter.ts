import { createSignal } from "solid-js";
import { createView, disposeView } from "../core/rpc";
import type { ViewInfo } from "../core/rpc";

export interface FilterState {
  draft: () => string;
  setDraft: (value: string) => void;
  error: () => { msg: string; pos: number } | null;
  scanning: () => boolean;
  scanProgress: () => number;
  /** The filter string of the currently active view ("" when passthrough). */
  applied: () => string;
  applyNow: () => void;
  clear: () => void;
  handleInput: (value: string) => void;
  onViewCreated: (callback: (info: ViewInfo) => void) => void;
}

export function createFilter(
  sourceID: () => string,
  getCurrentViewId: () => string,
): FilterState {
  const [draft, setDraft] = createSignal("");
  const [error, setError] = createSignal<{ msg: string; pos: number } | null>(null);
  const [scanning, setScanning] = createSignal(false);
  const [scanProgress, setScanProgress] = createSignal(0);
  const [applied, setApplied] = createSignal("");

  let requestSeq = 0;
  let debounceTimer: ReturnType<typeof setTimeout> | null = null;
  let viewCreatedCallbacks: ((info: ViewInfo) => void)[] = [];

  function applyFilter(filterText: string) {
    if (debounceTimer) {
      clearTimeout(debounceTimer);
      debounceTimer = null;
    }

    const sid = sourceID();
    if (!sid) return;

    const seq = ++requestSeq;
    const trimmed = filterText.trim();

    createView(sid, trimmed)
      .then((info) => {
        if (seq !== requestSeq) return;

        setError(null);
        setScanning(info.sc);
        setScanProgress(info.p ?? 0);

        const prevViewId = getCurrentViewId();
        if (prevViewId && prevViewId !== info.v) {
          disposeView(prevViewId);
        }
        setApplied(trimmed);

        for (const cb of viewCreatedCallbacks) {
          cb(info);
        }
      })
      .catch((err: unknown) => {
        if (seq !== requestSeq) return;

        const msg = String(err);
        const pipeIdx = msg.indexOf("|");
        if (pipeIdx >= 0) {
          const errorMsg = msg.substring(pipeIdx + 1, msg.lastIndexOf("|"));
          const posStr = msg.substring(msg.lastIndexOf("|") + 1);
          const pos = parseInt(posStr, 10);
          setError({ msg: errorMsg, pos: isNaN(pos) ? -1 : pos });
        } else {
          setError({ msg, pos: -1 });
        }
      });
  }

  function handleInput(value: string) {
    setDraft(value);
    setError(null);

    if (debounceTimer) {
      clearTimeout(debounceTimer);
    }
    debounceTimer = setTimeout(() => {
      debounceTimer = null;
      applyFilter(value);
    }, 150);
  }

  function applyNow() {
    const currentDraft = draft();
    if (currentDraft.trim() === "") {
      applyFilter("");
    } else {
      applyFilter(currentDraft);
    }
  }

  function clear() {
    setDraft("");
    applyFilter("");
  }

  return {
    draft,
    setDraft,
    error,
    scanning,
    scanProgress,
    applied,
    applyNow,
    clear,
    handleInput,
    onViewCreated(callback) {
      viewCreatedCallbacks.push(callback);
    },
  };
}
