import { createSignal, createResource } from "solid-js";
import { getFullLine } from "../core/rpc";
import { levelColors } from "../grid/theme";

const PANEL_HEIGHT = 220;

function formatTimestamp(tsMs: number): string {
  if (tsMs === 0) return "-";
  const d = new Date(tsMs);
  return d.toISOString().replace("T", " ").replace("Z", "");
}

function tryPrettyJSON(text: string): string {
  try {
    return JSON.stringify(JSON.parse(text), null, 2);
  } catch {
    return text;
  }
}

const levelNames: Record<number, string> = {
  0: "NONE", 1: "TRACE", 2: "DEBUG", 3: "INFO", 4: "WARN", 5: "ERROR", 6: "FATAL",
};

interface DetailPaneProps {
  viewId: string;
  lineRow: number;
  onClose: () => void;
  onGotoLine?: (row: number) => void;
}

export function DetailPane(props: DetailPaneProps) {
  const [lineData] = createResource(
    () => ({ viewId: props.viewId, lineRow: props.lineRow }),
    async ({ viewId, lineRow }) => {
      if (!viewId || lineRow < 0) return null;
      return getFullLine(viewId, lineRow);
    },
  );

  const data = () => lineData();
  const levelName = () => levelNames[data()?.l ?? 0] ?? "NONE";
  const ts = () => data()?.ts ?? 0;
  const formatName = () => (data()?.fmt ?? 0) === 1 ? "JSON" : "Düz Metin";
  const displayText = () => {
    const text = data()?.t ?? "";
    if (data()?.fmt === 1) return tryPrettyJSON(text);
    return text;
  };

  return (
    <div
      style={{
        height: `${PANEL_HEIGHT}px`,
        display: "flex",
        "flex-direction": "column",
        background: "#fafafa",
        "border-top": "1px solid #d0d0d0",
        "flex-shrink": 0,
        overflow: "hidden",
      }}
    >
      <div
        style={{
          display: "flex",
          "align-items": "center",
          "justify-content": "space-between",
          padding: "4px 12px",
          "border-bottom": "1px solid #e0e0e0",
          "flex-shrink": 0,
        }}
      >
        <span style={{ color: "#888888", "font-size": "13px", "font-family": "monospace" }}>
          #{props.lineRow + 1} · seviye:{" "}
          <span style={{ color: levelColors[data()?.l ?? 0] ?? "#222222" }}>
            {levelName()}
          </span>
          {" · "}
          {ts() > 0 && <span style={{ color: "#999999" }}>{formatTimestamp(ts())}{" · "}</span>}
          {formatName()}
          {data()?.tr && <span style={{ color: "#666666" }}> · kırpılmamış</span>}
        </span>
        <button
          onClick={props.onClose}
          style={{
            background: "none",
            border: "none",
            color: "#888888",
            cursor: "pointer",
            "font-size": "16px",
            padding: "2px 6px",
          }}
        >
          ✕
        </button>
      </div>

      <div
        style={{
          flex: 1,
          overflow: "auto",
          padding: "8px 12px",
          "font-size": "13px",
          "font-family": "'Cascadia Code', 'Fira Code', 'JetBrains Mono', monospace",
          "line-height": "1.4",
          "white-space": "pre",
          color: "#222222",
        }}
      >
        {lineData.loading ? (
          <span style={{ color: "#888888" }}>Yükleniyor...</span>
        ) : lineData.error ? (
          <span style={{ color: "#666666" }}>Yüklenemedi</span>
        ) : (
          displayText()
        )}
      </div>
    </div>
  );
}
