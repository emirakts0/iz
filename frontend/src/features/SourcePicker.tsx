import { pickFile } from "../core/rpc";

interface SourcePickerProps {
  onFileOpened: (path: string) => void;
  onStdin: () => void;
  loading: boolean;
}

export function SourcePicker(props: SourcePickerProps) {
  async function handleOpen() {
    if (props.loading) return;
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
        height: "40px",
        display: "flex",
        "align-items": "center",
        padding: "0 12px",
        background: "#e8e8e8",
        "border-bottom": "1px solid #d0d0d0",
        "flex-shrink": 0,
        gap: "8px",
      }}
    >
      <button
        onClick={handleOpen}
        disabled={props.loading}
        style={{
          padding: "4px 16px",
          background: props.loading ? "#c0c0c0" : "#555555",
          color: "#fff",
          border: "none",
          "border-radius": "4px",
          cursor: props.loading ? "default" : "pointer",
          "font-size": "13px",
          "font-family": "monospace",
        }}
      >
        {props.loading ? "Açılıyor..." : "Dosya Aç"}
      </button>
      <button
        onClick={props.onStdin}
        disabled={props.loading}
        style={{
          padding: "4px 16px",
          background: props.loading ? "#c0c0c0" : "#777777",
          color: "#fff",
          border: "none",
          "border-radius": "4px",
          cursor: props.loading ? "default" : "pointer",
          "font-size": "13px",
          "font-family": "monospace",
        }}
      >
        Stdin
      </button>
    </div>
  );
}
