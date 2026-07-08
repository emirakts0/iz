import { onCleanup } from "solid-js";
import type { FilterState } from "../state/filter";

interface FilterBarProps {
  filter: FilterState;
}

export function FilterBar(props: FilterBarProps) {
  const { filter } = props;

  function onKeyDown(e: KeyboardEvent) {
    if (e.key === "Enter") {
      e.preventDefault();
      filter.applyNow();
    } else if (e.key === "Escape") {
      e.preventDefault();
      filter.clear();
    }
  }

  return (
    <div
      style={{
        display: "flex",
        "flex-direction": "column",
        padding: "6px 12px",
        "border-bottom": "1px solid #d0d0d0",
        background: "#f5f5f5",
      }}
    >
      <div style={{ display: "flex", "align-items": "center", gap: "8px" }}>
        <span style={{ color: "#888888", "font-size": "12px", "flex-shrink": "0" }}>
          Filtre:
        </span>
        <input
          type="text"
          value={filter.draft()}
          onInput={(e) => filter.handleInput(e.currentTarget.value)}
          onKeyDown={onKeyDown}
          placeholder={`kelime  "ifade"  /regex/  -hariç  OR  ( )`}
          style={{
            flex: "1",
            background: "#ffffff",
            border: "1px solid #d0d0d0",
            color: "#222222",
            padding: "4px 8px",
            "font-family": "'Fira Code', 'Cascadia Code', monospace",
            "font-size": "13px",
            "border-radius": "4px",
            outline: "none",
          }}
        />
        {filter.scanning() && (
          <span
            style={{
              color: "#888888",
              "font-size": "12px",
              "flex-shrink": "0",
              "min-width": "max-content",
            }}
          >
            taranıyor {filter.scanProgress() > 0 ? `(%${Math.round(filter.scanProgress() * 100)})` : "..."}
          </span>
        )}
        {filter.draft() && (
          <button
            onClick={() => filter.clear()}
            style={{
              background: "none",
              border: "none",
              color: "#888888",
              cursor: "pointer",
              "font-size": "14px",
              padding: "0 4px",
            }}
            title="Temizle (Esc)"
          >
            &#x2715;
          </button>
        )}
      </div>
      {filter.error() && (
        <div
          style={{
            color: "#666666",
            "font-size": "12px",
            "margin-top": "2px",
            "padding-left": "4px",
          }}
        >
          {filter.error()!.msg}
        </div>
      )}
    </div>
  );
}
