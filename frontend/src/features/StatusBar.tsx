import type { Accessor } from "solid-js";
import type { SourceStatsPayload } from "../core/events";
import type { FollowState, FollowMachine } from "../state/follow";

interface StatusBarProps {
  totalRows: Accessor<number>;
  sourcePath: Accessor<string>;
  scanning?: Accessor<boolean>;
  scanProgress?: Accessor<number>;
  isFiltered?: Accessor<boolean>;
  isLive?: Accessor<boolean>;
  followState?: Accessor<FollowState>;
  newLineCount?: Accessor<number>;
  stats?: Accessor<SourceStatsPayload | null>;
  follow?: FollowMachine;
}

export function StatusBar(props: StatusBarProps) {
  const follow = props.follow?.state() ?? "following";
  const tailOn = props.follow?.tailEnabled() ?? true;

  return (
    <div
      style={{
        height: "28px",
        display: "flex",
        "align-items": "center",
        padding: "0 12px",
        "font-size": "12px",
        background: "#e8e8e8",
        color: "#888888",
        "border-top": "1px solid #d0d0d0",
        gap: "16px",
        "flex-shrink": 0,
        "font-family": "monospace",
      }}
    >
      <span>
        {props.isFiltered?.()
          ? `${props.totalRows().toLocaleString()} eşleşme`
          : `${props.totalRows().toLocaleString()} satır`}
        {props.scanning?.() && (
          <>
            {" "}— taranıyor{props.scanProgress?.() ? ` (%${Math.round(props.scanProgress() * 100)})` : "..."}
          </>
        )}
      </span>
      {props.stats?.() && props.stats()!.lps > 0 && (
        <span>
          {(props.stats()!.lps / 1000).toFixed(1)}k satır/sn
          {props.stats()!.bytes > 0 && ` · ${(props.stats()!.bytes / (1024 * 1024)).toFixed(1)} MB`}
        </span>
      )}
      {props.follow && (
        <button
          onClick={() => props.follow!.toggleTail()}
          title={tailOn ? "Tail: otomatik takibi kapat" : "Tail: otomatik takibi aç"}
          style={{
            background: tailOn ? "#555555" : "#e0e0e0",
            color: tailOn ? "#fff" : "#888888",
            border: "none",
            "border-radius": "3px",
            padding: "1px 8px",
            cursor: "pointer",
            "font-size": "11px",
            "font-family": "monospace",
          }}
        >
          {tailOn ? "Tail AÇIK" : "Tail KAPALI"}
        </button>
      )}
      {tailOn && (
        <span style={{ color: follow === "following" ? "#555555" : "#888888" }}>
          {follow === "following" ? "takipte ▸" : "duraklatıldı"}
        </span>
      )}
      {follow === "paused" && props.newLineCount && props.newLineCount() > 0 && (
        <span style={{ color: "#666666" }}>
          ↓ {props.newLineCount().toLocaleString()} yeni
        </span>
      )}
      <span style={{ flex: 1 }} />
      <span
        style={{
          "max-width": "400px",
          overflow: "hidden",
          "text-overflow": "ellipsis",
          "white-space": "nowrap",
        }}
      >
        {props.sourcePath() || "Dosya açılmadı"}
      </span>
    </div>
  );
}
