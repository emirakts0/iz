import { createSignal } from "solid-js";
import { createStore } from "solid-js/store";
import { onRuleHit } from "../core/events";

export interface RuleDraft {
  id: string;
  filter: string;
  style: number;
  notify: boolean;
  enabled: boolean;
}

const PALETTE_SLOTS = 15;

function ruleId(): string {
  return Math.random().toString(36).slice(2, 10);
}

export function RulesPanel(props: { sourceId: string; setRules: (sourceId: string, rules: RuleDraft[]) => Promise<void>; onClose: () => void }) {
  const [rules, setRules] = createStore<RuleDraft[]>([
    { id: ruleId(), filter: "ERROR", style: 1, notify: true, enabled: true },
  ]);
  const [error, setError] = createSignal<string>("");
  const [loading, setLoading] = createSignal(false);
  const [hitCounts, setHitCounts] = createStore<Record<string, number>>({});
  const [lastHitRow, setLastHitRow] = createStore<Record<string, number>>({});

  onRuleHit((payload) => {
    setHitCounts(payload.rule, (count) => (count || 0) + payload.count);
    setLastHitRow(payload.rule, payload.lr);
  });

  const apply = async () => {
    setLoading(true);
    setError("");
    try {
      await props.setRules(props.sourceId, rules);
    } catch (e) {
      setError(String(e));
    } finally {
      setLoading(false);
    }
  };

  const addRule = () => {
    const newRule: RuleDraft = {
      id: ruleId(),
      filter: "",
      style: rules.length > 0 ? (rules.length % PALETTE_SLOTS) + 1 : 1,
      notify: false,
      enabled: true,
    };
    setRules([...rules, newRule]);
  };

  const removeRule = (idx: number) => {
    setRules(rules.filter((_, i) => i !== idx));
  };

  const moveUp = (idx: number) => {
    if (idx === 0) return;
    const updated = rules.slice() as RuleDraft[];
    const tmp = updated[idx - 1]!;
    updated[idx - 1] = updated[idx]!;
    updated[idx] = tmp;
    setRules(updated);
  };

  const moveDown = (idx: number) => {
    if (idx === rules.length - 1) return;
    const updated = rules.slice() as RuleDraft[];
    const tmp = updated[idx]!;
    updated[idx] = updated[idx + 1]!;
    updated[idx + 1] = tmp;
    setRules(updated);
  };

  const inputStyle = {
    background: "#ffffff",
    border: "1px solid #d0d0d0",
    color: "#222222",
    padding: "4px 8px",
    "border-radius": "4px",
    "font-size": "13px",
    "font-family": "monospace",
    width: "100%",
    "box-sizing": "border-box" as const,
  };

  const btnStyle = {
    background: "#555555",
    border: "none",
    color: "#fff",
    padding: "6px 12px",
    "border-radius": "4px",
    cursor: "pointer",
    "font-size": "12px",
    "font-weight": "bold" as const,
  };

  const smallBtnStyle = {
    background: "#e0e0e0",
    border: "none",
    color: "#666666",
    padding: "2px 6px",
    "border-radius": "3px",
    cursor: "pointer",
    "font-size": "11px",
  };

  return (
    <div style={{
      position: "absolute",
      top: "50px",
      right: "10px",
      width: "360px",
      "max-height": "calc(100vh - 100px)",
      "overflow-y": "auto",
      background: "#ffffff",
      border: "1px solid #d0d0d0",
      "border-radius": "8px",
      padding: "12px",
      "z-index": "100",
      "box-shadow": "0 4px 20px rgba(0,0,0,0.15)",
    }}>
      <div style={{ display: "flex", "justify-content": "space-between", "align-items": "center", "margin-bottom": "12px" }}>
        <span style={{ "font-size": "14px", "font-weight": "bold", color: "#222222" }}>Kurallar</span>
        <button onClick={props.onClose} style={{ background: "none", border: "none", color: "#888888", cursor: "pointer", "font-size": "16px" }}>✕</button>
      </div>

      {rules.map((rule, i) => (
        <div style={{
          padding: "8px",
          "margin-bottom": "6px",
          background: "#f8f8f8",
          "border-radius": "4px",
          border: "1px solid #e0e0e0",
        }}>
          <div style={{ display: "flex", "align-items": "center", gap: "4px", "margin-bottom": "4px" }}>
            <button onClick={() => moveUp(i)} style={smallBtnStyle} disabled={i === 0}>▲</button>
            <button onClick={() => moveDown(i)} style={smallBtnStyle} disabled={i === rules.length - 1}>▼</button>
            <input
              type="text"
              value={rule.filter}
              onInput={(e) => setRules(i, "filter", e.currentTarget.value)}
              placeholder="hata /regex/ level>=warn"
              style={inputStyle}
            />
            <button
              onClick={() => setRules(i, "enabled", !rule.enabled)}
              style={{
                ...smallBtnStyle,
                color: rule.enabled ? "#555555" : "#cccccc",
                "min-width": "24px",
              }}
              title={rule.enabled ? "Devre dışı bırak" : "Etkinleştir"}
            >
              {rule.enabled ? "✓" : "✗"}
            </button>
            <button onClick={() => removeRule(i)} style={{ ...smallBtnStyle, color: "#666666" }}>✕</button>
          </div>
          <div style={{ display: "flex", gap: "8px", "align-items": "center" }}>
            <select
              value={rule.style}
              onChange={(e) => setRules(i, "style", parseInt(e.currentTarget.value))}
              style={{ ...inputStyle, width: "60px", "font-size": "11px" }}
            >
              <option value={0}>renk yok</option>
              {Array.from({ length: PALETTE_SLOTS }, (_, ci) => (
                <option value={ci + 1}>Palet {ci + 1}</option>
              ))}
            </select>
            <label style={{ color: "#888888", "font-size": "12px", display: "flex", "align-items": "center", gap: "4px", cursor: "pointer" }}>
              <input
                type="checkbox"
                checked={rule.notify}
                onChange={(e) => setRules(i, "notify", e.currentTarget.checked)}
              />
              Bildir
            </label>
            {(hitCounts[rule.id] ?? 0) > 0 && (
              <span style={{ color: "#555555", "font-size": "11px" }}>
                {hitCounts[rule.id]} eşleşme
                {lastHitRow[rule.id] != null && (
                  <span style={{ color: "#888888" }}> · son #{lastHitRow[rule.id]}</span>
                )}
              </span>
            )}
          </div>
        </div>
      ))}

      <div style={{ display: "flex", gap: "8px", "margin-top": "8px" }}>
        <button onClick={addRule} style={{ ...btnStyle, background: "#888888" }}>+ Kural Ekle</button>
        <button onClick={apply} disabled={loading()} style={btnStyle}>
          {loading() ? "Uygulanıyor..." : "Uygula"}
        </button>
      </div>

      {error() && (
        <div style={{ color: "#666666", "font-size": "12px", "margin-top": "8px" }}>
          {error()}
        </div>
      )}
    </div>
  );
}
