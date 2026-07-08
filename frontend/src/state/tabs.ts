import { createSignal, type Accessor, type Setter } from "solid-js";
import { Events } from "@wailsio/runtime";
import { createSession, type SessionState } from "./session";
import { createFollow, type FollowMachine } from "./follow";
import { createFilter, type FilterState } from "./filter";
import type { ViewInfo } from "../core/rpc";
import type { ViewUpdatePayload, SourceStatsPayload } from "../core/events";
import { onSourceError } from "../core/events";
import { disposeView, closeSource } from "../core/rpc";

export interface TabEntry {
  id: string;
  title: string;
  session: SessionState;
  follow: FollowMachine;
  isLive: [Accessor<boolean>, Setter<boolean>];
  isFiltered: [Accessor<boolean>, Setter<boolean>];
  displayTotal: [Accessor<number>, Setter<number>];
  scanning: [Accessor<boolean>, Setter<boolean>];
  scanProgress: [Accessor<number>, Setter<number>];
  stats: [Accessor<SourceStatsPayload | null>, Setter<SourceStatsPayload | null>];
  rotated: [Accessor<boolean>, Setter<boolean>];
  filter: FilterState;
  showSearch: [Accessor<boolean>, Setter<boolean>];
  searchMatchRow: [Accessor<number>, Setter<number>];
  jumpToRow: [Accessor<number>, Setter<number>];
  detailRow: [Accessor<number>, Setter<number>];
  unsubError: (() => void) | null;
  disposed: boolean;
}

function createTab(
  id: string,
  title: string,
  setError: Setter<string | null>,
  onViewSwitched: (tab: TabEntry, oldViewId: string) => void,
): TabEntry {
  const session = createSession();
  const follow = createFollow();
  const isLive = createSignal(true);
  const isFiltered = createSignal(false);
  const displayTotal = createSignal(0);
  const scanning = createSignal(false);
  const scanProgress = createSignal(0);
  const stats = createSignal<SourceStatsPayload | null>(null);
  const rotated = createSignal(false);
  const showSearch = createSignal(false);
  const searchMatchRow = createSignal(-1);
  const jumpToRow = createSignal(-1);
  const detailRow = createSignal(-1);

  const filter = createFilter(
    () => session.sourceId(),
    () => session.viewId(),
  );

  const unsubError = onSourceError(setError);

  const entry: TabEntry = {
    id,
    title,
    session,
    follow,
    isLive,
    isFiltered,
    displayTotal,
    scanning,
    scanProgress,
    stats,
    rotated,
    filter,
    showSearch,
    searchMatchRow,
    jumpToRow,
    detailRow,
    unsubError,
    disposed: false,
  };

  filter.onViewCreated((info: ViewInfo) => {
    if (!info.v) return;
    const oldViewId = session.viewId();
    const isPassthrough = info.v.startsWith("src:");
    isFiltered[1](!isPassthrough);
    scanning[1](info.sc);
    scanProgress[1](info.p ?? 0);
    displayTotal[1](info.n);
    if (isPassthrough) {
      session.setTotalRows(info.n);
    }
    session.setViewId(info.v);
    onViewSwitched(entry, oldViewId);
  });

  return entry;
}

export interface TabManager {
  tabs: Accessor<TabEntry[]>;
  activeIdx: Accessor<number>;
  activeTab: Accessor<TabEntry | null>;
  setActiveIdx: Setter<number>;
  addTab: (id: string, title: string, info: ViewInfo, setError: Setter<string | null>) => number;
  closeTab: (idx: number) => void;
  findBySourceId: (sourceId: string) => number;
  closeAll: () => void;
}

export function createTabManager(
  onViewUpdateCb: (tab: TabEntry, n: number, g: number, sc: boolean, p: number, rg?: number) => void,
  onViewSwitched: (tab: TabEntry, oldViewId: string) => void,
): TabManager {
  const [tabs, setTabs] = createSignal<TabEntry[]>([]);
  const [activeIdx, setActiveIdx] = createSignal(-1);

  const activeTab = () => {
    const t = tabs();
    const idx = activeIdx();
    return (idx >= 0 && idx < t.length) ? t[idx] : null;
  };

  const unsubView = Events.On("view:update", (event: unknown) => {
    const data = (event as { data?: ViewUpdatePayload }).data;
    if (!data) return;
    const all = tabs();
    for (const tab of all) {
      if (tab.disposed) continue;
      if (tab.session.viewId() !== data.v) continue;
      onViewUpdateCb(tab, data.n, data.g, data.sc ?? false, data.p ?? 0, data.rg);
      return;
    }
  });

  const unsubStats = Events.On("source:stats", (event: unknown) => {
    const data = (event as { data?: SourceStatsPayload }).data;
    if (!data) return;
    const all = tabs();
    for (const tab of all) {
      if (tab.disposed) continue;
      if (tab.session.sourceId() === data.src) {
        tab.stats[1](data);
        return;
      }
    }
  });

  const unsubRotate = Events.On("source:rotated", (event: unknown) => {
    const data = (event as { data?: { src: string } }).data;
    if (!data) return;
    const all = tabs();
    for (const tab of all) {
      if (tab.disposed) continue;
      if (tab.session.sourceId() === data.src) {
        tab.rotated[1](true);
        setTimeout(() => {
          const current = tabs();
          const entry = current.find(t => !t.disposed && t.session.sourceId() === data.src);
          if (entry) entry.rotated[1](false);
        }, 5000);
        return;
      }
    }
  });

  function addTab(id: string, title: string, info: ViewInfo, setError: Setter<string | null>): number {
    const existing = tabs().findIndex(t => !t.disposed && t.session.sourceId() === id);
    if (existing >= 0) {
      setActiveIdx(existing);
      return existing;
    }

    const tab = createTab(id, title, setError, onViewSwitched);
    tab.session.setViewId(info.v);
    tab.session.setTotalRows(info.n);
    tab.session.setGen(info.g);
    tab.session.setSourceId(info.v.startsWith("src:") ? info.v.slice(4) : info.v);
    tab.session.setSourcePath(title);
    tab.displayTotal[1](info.n);
    tab.scanning[1](false);
    tab.scanProgress[1](0);

    setTabs([...tabs(), tab]);
    const idx = tabs().length - 1;
    setActiveIdx(idx);
    return idx;
  }

  function closeTab(idx: number) {
    const t = tabs();
    if (idx < 0 || idx >= t.length) return;
    const tab = t[idx];
    if (!tab || tab.disposed) return;
    tab.disposed = true;
    tab.unsubError?.();
    const srcId = tab.session.sourceId();
    const viewId = tab.session.viewId();
    if (viewId) {
      disposeView(viewId).catch(() => {});
    }
    if (srcId) {
      closeSource(srcId).catch(() => {});
    }
    tab.session.setViewId("");
    tab.session.setTotalRows(0);

    const newTabs = t.filter((_, i) => i !== idx);
    setTabs(newTabs);
    const curr = activeIdx();
    if (curr >= newTabs.length) {
      setActiveIdx(newTabs.length - 1);
    }
  }

  function findBySourceId(sourceId: string): number {
    return tabs().findIndex(t => !t.disposed && t.session.sourceId() === sourceId);
  }

  function closeAll() {
    for (const tab of tabs()) {
      if (!tab.disposed) {
        tab.disposed = true;
        tab.unsubError?.();
        if (tab.session.viewId()) disposeView(tab.session.viewId()).catch(() => {});
        if (tab.session.sourceId()) closeSource(tab.session.sourceId()).catch(() => {});
      }
    }
    setTabs([]);
    setActiveIdx(-1);
    unsubView();
    unsubStats();
    unsubRotate();
  }

  return { tabs, activeIdx, activeTab: activeTab as Accessor<TabEntry | null>, setActiveIdx, addTab, closeTab, findBySourceId, closeAll };
}
