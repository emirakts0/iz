import { createSignal, onCleanup } from "solid-js";
import { searchNext, searchPrev } from "../core/rpc";

interface SearchBarProps {
  viewId: () => string;
  totalRows: () => number;
  onJumpToLine: (line: number) => void;
  onClose: () => void;
  onCopy?: () => void;
}

export function SearchBar(props: SearchBarProps) {
  const [query, setQuery] = createSignal("");
  const [matchIndex, setMatchIndex] = createSignal(0);
  const [matchTotal, setMatchTotal] = createSignal(0);
  const [lastFrom, setLastFrom] = createSignal(0);
  const [notFound, setNotFound] = createSignal(false);
  let inputRef!: HTMLInputElement;

  async function doSearch(direction: "next" | "prev") {
    const q = query().trim();
    if (!q) return;

    const viewId = props.viewId();
    if (!viewId) return;

    const from = direction === "next" ? lastFrom() : lastFrom();
    const fn = direction === "next" ? searchNext : searchPrev;

    try {
      const result = await fn(viewId, from, q);
      if (result.f) {
        setLastFrom(result.l + (direction === "next" ? 1 : -1));
        setMatchIndex((prev) => {
          if (result.w) {
            setMatchTotal((t) => t + 1);
            return 1;
          }
          const next = direction === "next" ? prev + 1 : prev - 1;
          if (next > matchTotal()) setMatchTotal((t) => t + 1);
          return Math.max(1, next);
        });
        setNotFound(false);
        props.onJumpToLine(result.r);
      } else {
        setNotFound(true);
      }
    } catch {
      setNotFound(true);
    }
  }

  function doSearchNext() {
    doSearch("next");
  }

  function doSearchPrev() {
    doSearch("prev");
  }

  function onInput(e: Event) {
    const val = (e.target as HTMLInputElement).value;
    setQuery(val);
    setLastFrom(0);
    setMatchIndex(0);
    setMatchTotal(0);
    setNotFound(false);

    if (val.trim()) {
      doSearchNext();
    }
  }

  function onKeyDown(e: KeyboardEvent) {
    if (e.key === "Enter") {
      e.preventDefault();
      if (e.shiftKey) {
        doSearchPrev();
      } else {
        doSearchNext();
      }
    } else if (e.key === "Escape") {
      e.preventDefault();
      props.onClose();
    } else if (e.key === "F3") {
      e.preventDefault();
      if (e.shiftKey) {
        doSearchPrev();
      } else {
        doSearchNext();
      }
    }
  }

  onCleanup(() => {});

  return (
    <div
      style={{
        height: "32px",
        display: "flex",
        "align-items": "center",
        padding: "0 12px",
        background: "#f5f5f5",
        "border-bottom": "1px solid #d0d0d0",
        "flex-shrink": 0,
        gap: "6px",
      }}
    >
      <input
        ref={inputRef}
        type="text"
        value={query()}
        onInput={onInput}
        onKeyDown={onKeyDown}
        placeholder="Ara..."
        style={{
          flex: 1,
          background: "#ffffff",
          border: "1px solid #d0d0d0",
          color: "#222222",
          padding: "4px 8px",
          "border-radius": "4px",
          "font-size": "13px",
          "font-family": "monospace",
          outline: "none",
        }}
      />

      {matchTotal() > 0 && (
        <span
          style={{
            color: "#888888",
            "font-size": "12px",
            "font-family": "monospace",
            "white-space": "nowrap",
          }}
        >
          {matchIndex()}/{matchTotal()}
        </span>
      )}

      {notFound() && (
        <span
          style={{
            color: "#666666",
            "font-size": "12px",
            "font-family": "monospace",
            "white-space": "nowrap",
          }}
        >
          bulunamadı
        </span>
      )}

      <button
        onClick={doSearchPrev}
        title="Önceki (Shift+Enter)"
        style={btnStyle}
      >
        ▲
      </button>
      <button
        onClick={doSearchNext}
        title="Sonraki (Enter)"
        style={btnStyle}
      >
        ▼
      </button>
      <button
        onClick={props.onClose}
        title="Kapat (Esc)"
        style={{ ...btnStyle, "font-size": "16px" }}
      >
        ✕
      </button>
    </div>
  );
}

const btnStyle: Record<string, string> = {
  background: "#e0e0e0",
  border: "none",
  color: "#666666",
  padding: "2px 8px",
  "border-radius": "3px",
  cursor: "pointer",
  "font-size": "11px",
  "font-family": "monospace",
};
