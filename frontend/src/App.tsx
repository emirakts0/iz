import { createSignal, createMemo, onCleanup, createEffect, Show, For } from "solid-js";
import { openFile, startStdin, setRules, pickSaveFile as pickSave, exportView } from "./core/rpc";
import { RowCache } from "./core/rowcache";
import { LogGrid } from "./grid/LogGrid";
import type { Renderer } from "./grid/renderer";
import type { ViewInfo } from "./core/rpc";
import { TabBar } from "./features/TabBar";
import { FilterBar } from "./features/FilterBar";
import { StatusBar } from "./features/StatusBar";
import { RulesPanel } from "./features/RulesPanel";
import { SearchBar } from "./features/SearchBar";
import { DetailPane } from "./features/DetailPane";
import { createTabManager, type TabEntry } from "./state/tabs";
import { toggleBookmark, hasBookmark } from "./state/bookmarks";
import { compileHighlighter } from "./grid/matchhl";

function pickSaveFile(): Promise<string> {
  return pickSave();
}

export function App() {
  const [loading, setLoading] = createSignal(false);
  const [error, setError] = createSignal<string | null>(null);
  const [showRules, setShowRules] = createSignal(false);
  const [copyToast, setCopyToast] = createSignal(false);
  const [bookmarkVersion, setBookmarkVersion] = createSignal(0);
  let rendererRef: Renderer | null = null;

  const rowCache = new RowCache({
    onBlockReady: () => {
      rendererRef?.markDirty();
    },
  });

  function handleViewUpdate(tab: TabEntry, n: number, g: number, sc: boolean, p: number, rg?: number) {
    tab.session.setGen(g);
    tab.scanning[1](sc);
    tab.scanProgress[1](p);
    if (rg !== undefined) {
      rowCache.onRulesGen(rg);
    }

    const viewId = tab.session.viewId();
    const oldTotal = tab.displayTotal[0]();
    if (n < oldTotal) {
      rowCache.invalidateView(viewId);
    } else if (n > oldTotal && oldTotal > 0) {
      rowCache.invalidateBlock(viewId, oldTotal);
    }
    tab.displayTotal[1](n);
    if (!tab.isFiltered[0]()) {
      tab.session.setTotalRows(n);
    }
    if (tab.follow.tailEnabled()) {
      tab.follow.onViewUpdate(n);
    }
    rendererRef?.markDirty();
  }

  function handleViewSwitched(tab: TabEntry, oldViewId: string) {
    const newViewId = tab.session.viewId();
    if (oldViewId && oldViewId !== newViewId) {
      rowCache.invalidateView(oldViewId);
    }
    tab.follow.resetNewLineCount();
    tab.searchMatchRow[1](-1);
    if (tab.follow.tailEnabled() && tab.follow.state() === "following") {
      tab.follow.onViewUpdate(tab.displayTotal[0]());
    } else {
      rendererRef?.scrollToRow(0);
    }
    rendererRef?.markDirty();
  }

  const tabs = createTabManager(handleViewUpdate, handleViewSwitched);

  onCleanup(() => {
    tabs.closeAll();
  });

  function handleCopy() {
    setCopyToast(true);
    setTimeout(() => setCopyToast(false), 1500);
  }

  function handleSearchJump(line: number) {
    const tab = tabs.activeTab();
    if (!tab) return;
    tab.searchMatchRow[1](line);
    tab.jumpToRow[1](line);
    setTimeout(() => tab.jumpToRow[1](-1), 50);
  }

  function handleDoubleClickRow(row: number) {
    const tab = tabs.activeTab();
    if (!tab) return;
    // GetFullLine expects a store line ID; in filtered views the visible
    // row index differs from the line ID, so map through the row cache.
    const cached = rowCache.get(tab.session.viewId(), row);
    tab.detailRow[1](cached ? cached.i : row);
  }

  function handleToggleBookmark(row: number) {
    const tab = tabs.activeTab();
    if (!tab) return;
    const srcId = tab.session.sourceId();
    if (!srcId) return;
    toggleBookmark(srcId, row);
    setBookmarkVersion((v) => v + 1);
  }

  async function handleExport() {
    const tab = tabs.activeTab();
    if (!tab) return;
    try {
      const path = await pickSaveFile();
      if (path) {
        await exportView(tab.session.viewId(), path, 0, 999999999);
      }
    } catch (e) {
      console.error("Export failed:", e);
    }
  }

  async function handleFileOpened(path: string) {
    if (loading()) return;

    const existingIdx = tabs.findBySourceId(path);
    if (existingIdx >= 0) {
      tabs.setActiveIdx(existingIdx);
      return;
    }

    setLoading(true);
    setError(null);
    try {
      const info = await openFile(path);
      const title = path.split("/").pop() || path;
      tabs.addTab(info.v.startsWith("src:") ? info.v.slice(4) : info.v, title, info, setError);
      const active = tabs.activeTab();
      if (active && info.v.startsWith("src:")) {
        active.follow.onViewUpdate(info.n);
      }
    } catch (err) {
      setError(String(err));
    } finally {
      setLoading(false);
    }
  }

  async function handleStdin() {
    if (loading()) return;
    setLoading(true);
    setError(null);
    try {
      const info = await startStdin();
      tabs.addTab("stdin", "stdin", info, setError);
      const active = tabs.activeTab();
      if (active) {
        active.follow.onViewUpdate(info.n);
      }
    } catch (err) {
      setError(String(err));
    } finally {
      setLoading(false);
    }
  }

  async function handleRulesClose() {
    setShowRules(false);
  }

  const activeTab = () => tabs.activeTab();
  const tab = activeTab;

  const highlighter = createMemo(() => compileHighlighter(tab()?.filter.applied() ?? ""));

  return (
    <div
      style={{
        display: "flex",
        "flex-direction": "column",
        height: "100vh",
        background: "#ffffff",
        color: "#222222",
        "font-family": "monospace",
      }}
    >
      <TabBar
        tabs={tabs}
        loading={loading()}
        onFileOpened={handleFileOpened}
        onStdin={handleStdin}
      />

      {tab() && (
        <FilterBar filter={tab()!.filter} />
      )}

      <div style={{ display: "flex", "justify-content": "flex-end", padding: "0px 8px 0px 0px" }}>
        {tab()?.session.sourceId() && (
          <button
            onClick={() => setShowRules(!showRules())}
            style={{
              background: showRules() ? "#555555" : "#e8e8e8",
              border: "none",
              color: showRules() ? "#fff" : "#666666",
              padding: "4px 10px",
              "border-radius": "4px",
              cursor: "pointer",
              "font-size": "12px",
              "font-family": "monospace",
            }}
          >
            Kurallar
          </button>
        )}
      </div>

      {showRules() && tab()?.session.sourceId() && (
        <RulesPanel
          sourceId={tab()!.session.sourceId()}
          setRules={setRules}
          onClose={handleRulesClose}
        />
      )}

      {tab()?.showSearch[0]() && tab()?.session.viewId() && (
        <SearchBar
          viewId={() => tab()!.session.viewId()}
          totalRows={() => tab()!.displayTotal[0]()}
          onJumpToLine={handleSearchJump}
          onClose={() => {
            tab()!.showSearch[1](false);
            tab()!.searchMatchRow[1](-1);
          }}
          onCopy={handleCopy}
        />
      )}

      <LogGrid
        rowCache={rowCache}
        viewId={() => tab()?.session.viewId() ?? ""}
        totalRows={() => tab()?.displayTotal[0]() ?? 0}
        onScrollChange={(scrollTop, maxScroll) => {
          tab()?.follow.handleScrollChange(scrollTop, maxScroll);
        }}
        onCopy={handleCopy}
        onRowDoubleClick={handleDoubleClickRow}
        onSearchOpen={() => {
          tab()?.showSearch[1](true);
        }}
        onGotoLine={() => {
          const line = prompt("Satır numarası:");
          if (line !== null) {
            const n = parseInt(line, 10);
            if (!isNaN(n) && n >= 1) {
              handleSearchJump(n - 1);
            }
          }
        }}
        jumpToRow={() => tab()?.jumpToRow[0]() ?? -1}
        searchMatchRow={() => tab()?.searchMatchRow[0]() ?? -1}
        onExport={handleExport}
        onRendererReady={(r) => { rendererRef = r; }}
        goToEndSignal={() => tab()?.follow.scrollTarget() ?? 0}
        highlight={highlighter}
        sourceId={() => tab()?.session.sourceId() ?? ""}
        onToggleBookmark={handleToggleBookmark}
        bookmarkCheck={(row: number) => {
          bookmarkVersion();
          const srcId = tab()?.session.sourceId();
          if (!srcId) return false;
          return hasBookmark(srcId, row);
        }}
      />

      {copyToast() && (
        <div
          style={{
            position: "fixed",
            bottom: "36px",
            left: "50%",
            transform: "translateX(-50%)",
            background: "#555555",
            color: "#fff",
            padding: "4px 16px",
            "border-radius": "4px",
            "font-family": "monospace",
            "font-size": "13px",
            "z-index": 100,
          }}
        >
          Kopyalandı
        </div>
      )}

      {(() => {
        const t = tab();
        if (!t) return null;
        if (t.rotated[0]()) {
          return (
            <div
              style={{
                position: "fixed",
                top: "48px",
                left: "50%",
                transform: "translateX(-50%)",
                background: "#999999",
                color: "#222",
                padding: "4px 16px",
                "border-radius": "4px",
                "font-family": "monospace",
                "font-size": "13px",
                "z-index": 100,
              }}
            >
              Dosya döndü — yeni içerik takip ediliyor
            </div>
          );
        }
        return null;
      })()}

      {(() => {
        const t = tab();
        if (!t) return null;
        const f = t.follow;
        if (f.state() === "paused" && f.newLineCount() > 0) {
          return (
            <div
              style={{
                position: "fixed",
                bottom: "36px",
                left: "50%",
                transform: "translateX(-50%)",
                background: "#555555",
                color: "#fff",
                padding: "4px 16px",
                "border-radius": "4px",
                "font-family": "monospace",
                "font-size": "13px",
                cursor: "pointer",
                "z-index": 100,
              }}
              onClick={() => f.onScrollToEnd()}
            >
              ↓ {f.newLineCount().toLocaleString()} yeni satır
            </div>
          );
        }
        return null;
      })()}

      {error() && (
        <div
          style={{
            position: "fixed",
            bottom: "36px",
            right: "12px",
            background: "#999999",
            color: "#fff",
            padding: "8px 16px",
            "border-radius": "4px",
            "font-family": "monospace",
            "font-size": "13px",
            "z-index": 100,
            cursor: "pointer",
          }}
          onClick={() => setError(null)}
        >
          {error()}
        </div>
      )}

      {(() => {
        const t = tab();
        if (!t) return null;
        if (t.detailRow[0]() >= 0 && t.session.viewId()) {
          return (
            <DetailPane
              viewId={t.session.viewId()}
              lineRow={t.detailRow[0]()}
              onClose={() => t.detailRow[1](-1)}
            />
          );
        }
        return null;
      })()}

      <StatusBar
        totalRows={() => tab()?.displayTotal[0]() ?? 0}
        sourcePath={() => tab()?.session.sourcePath() ?? ""}
        scanning={() => tab()?.scanning[0]() ?? false}
        scanProgress={() => tab()?.scanProgress[0]() ?? 0}
        isFiltered={() => tab()?.isFiltered[0]() ?? false}
        isLive={() => true}
        followState={() => tab()?.follow.state() ?? "off"}
        newLineCount={() => tab()?.follow.newLineCount() ?? 0}
        stats={() => tab()?.stats[0]() ?? null}
        follow={tab()?.follow}
      />
    </div>
  );
}
