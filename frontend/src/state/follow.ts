import { createSignal } from "solid-js";

export type FollowState = "following" | "paused" | "off";

export interface FollowMachine {
  state: () => FollowState;
  newLineCount: () => number;
  tailEnabled: () => boolean;
  toggleTail: () => void;
  onScrollUp: () => void;
  onScrollToEnd: () => void;
  onViewUpdate: (total: number) => void;
  handleScrollChange: (scrollTop: number, maxScrollTop: number) => void;
  scrollTarget: () => number;
  resetNewLineCount: () => void;
}

export function createFollow(): FollowMachine {
  const [tailEnabled, setTailEnabled] = createSignal(true);
  const [state, setState] = createSignal<FollowState>("following");
  const [newLineCount, setNewLineCount] = createSignal(0);
  const [scrollTarget, setScrollTarget] = createSignal(0);

  let pausedAtTotal = 0;
  let lastTotal = 0;

  function toggleTail() {
    const wasEnabled = tailEnabled();
    if (wasEnabled) {
      setTailEnabled(false);
      setState("off");
      setNewLineCount(0);
    } else {
      setTailEnabled(true);
      setState("following");
      setNewLineCount(0);
    }
  }

  function onScrollUp() {
    if (!tailEnabled()) return;
    const current = state();
    if (current === "following") {
      pausedAtTotal = lastTotal;
      setState("paused");
    }
  }

  function onScrollToEnd() {
    if (!tailEnabled()) return;
    setState("following");
    setNewLineCount(0);
  }

  function onViewUpdate(total: number) {
    lastTotal = total;
    if (!tailEnabled()) return;
    const current = state();
    if (current === "following") {
      setScrollTarget((c) => c + 1);
      setNewLineCount(0);
    } else {
      const diff = total - pausedAtTotal;
      if (diff > 0) {
        setNewLineCount(diff);
      }
    }
  }

  function handleScrollChange(scrollTop: number, maxScrollTop: number) {
    if (!tailEnabled() || state() === "paused") return;

    const threshold = 2;
    if (scrollTop < maxScrollTop - threshold) {
      onScrollUp();
    }
  }

  function resetNewLineCount() {
    setNewLineCount(0);
  }

  return {
    state,
    newLineCount,
    tailEnabled,
    toggleTail,
    onScrollUp,
    onScrollToEnd,
    onViewUpdate,
    handleScrollChange,
    scrollTarget,
    resetNewLineCount,
  };
}
