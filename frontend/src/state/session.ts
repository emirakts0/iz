import { createSignal } from "solid-js";

export function createSession() {
  const [viewId, setViewId] = createSignal("");
  const [totalRows, setTotalRows] = createSignal(0);
  const [gen, setGen] = createSignal(0);
  const [sourceId, setSourceId] = createSignal("");
  const [sourcePath, setSourcePath] = createSignal("");

  return {
    viewId,
    setViewId,
    totalRows,
    setTotalRows,
    gen,
    setGen,
    sourceId,
    setSourceId,
    sourcePath,
    setSourcePath,
  };
}

export type SessionState = ReturnType<typeof createSession>;
