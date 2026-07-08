import type { TabManager } from "../state/tabs";
import { pickFile } from "../core/rpc";

interface TabBarProps {
  tabs: TabManager;
  loading: boolean;
  onFileOpened: (path: string) => void;
  onStdin: () => void;
}

export function TabBar(props: TabBarProps) {
  const { tabs, loading } = props;
  const all = () => tabs.tabs();

  async function handleOpenFile() {
    if (loading) return;
    try {
      const path = await pickFile();
      if (path) {
        props.onFileOpened(path);
      }
    } catch (err) {
      console.error("Dosya açılamadı:", err);
    }
  }

  return (
    <div
      style={{
        height: "36px",
        display: "flex",
        "align-items": "center",
        background: "#e8e8e8",
        "border-bottom": "1px solid #d0d0d0",
        "flex-shrink": 0,
        padding: "0 6px",
        gap: "2px",
      }}
    >
      <div style={{ display: "flex", flex: 1, overflow: "hidden", gap: "2px" }}>
        {all().map((tab, idx) => {
          const isActive = tabs.activeIdx() === idx;
          return (
            <div
              onClick={() => tabs.setActiveIdx(idx)}
              style={{
                display: "flex",
                "align-items": "center",
                height: "28px",
                padding: "0 4px 0 12px",
                "border-radius": "4px 4px 0 0",
                background: isActive ? "#ffffff" : "#d8d8d8",
                color: isActive ? "#222222" : "#888888",
                "font-size": "12px",
                "font-family": "monospace",
                cursor: "pointer",
                "max-width": "200px",
                "min-width": "60px",
                "flex-shrink": 0,
              }}
            >
              <span
                style={{
                  overflow: "hidden",
                  "text-overflow": "ellipsis",
                  "white-space": "nowrap",
                }}
              >
                {tab.title}
              </span>
              <button
                onClick={(e) => {
                  e.stopPropagation();
                  tabs.closeTab(idx);
                }}
                style={{
                  background: "none",
                  border: "none",
                  color: "#999999",
                  cursor: "pointer",
                  "font-size": "14px",
                  padding: "0 2px 0 6px",
                  "line-height": "1",
                }}
                title="Kapat"
              >
                ×
              </button>
            </div>
          );
        })}
      </div>

      <div style={{ display: "flex", gap: "4px", "flex-shrink": 0 }}>
        <button
          onClick={handleOpenFile}
          disabled={loading}
          style={{
            padding: "2px 10px",
            background: loading ? "#c0c0c0" : "#555555",
            color: "#fff",
            border: "none",
            "border-radius": "3px",
            cursor: loading ? "default" : "pointer",
            "font-size": "12px",
            "font-family": "monospace",
          }}
          title="Dosya Aç"
        >
          + Dosya
        </button>
        <button
          onClick={props.onStdin}
          disabled={loading}
          style={{
            padding: "2px 10px",
            background: loading ? "#c0c0c0" : "#777777",
            color: "#fff",
            border: "none",
            "border-radius": "3px",
            cursor: loading ? "default" : "pointer",
            "font-size": "12px",
            "font-family": "monospace",
          }}
          title="Stdin"
        >
          Stdin
        </button>
      </div>
    </div>
  );
}
