export interface ThemeColors {
  bg: string;
  text: string;
  lineNum: string;
  lineNumBg: string;
  skeleton: string;
  scrollbar: string;
  scrollbarTrack: string;
  scrollbarHover: string;
  selection: string;
  matchHighlight: string;
}

export const darkTheme: ThemeColors = {
  bg: "#ffffff",
  text: "#222222",
  lineNum: "#999999",
  lineNumBg: "#f5f5f5",
  skeleton: "#e8e8e8",
  scrollbar: "#c0c0c0",
  scrollbarTrack: "transparent",
  scrollbarHover: "#a0a0a0",
  selection: "rgba(0, 0, 0, 0.08)",
  matchHighlight: "rgba(255, 213, 79, 0.5)",
};

export const levelColors: Record<number, string> = {
  0: "#222222",
  1: "#999999",
  2: "#777777",
  3: "#555555",
  4: "#333333",
  5: "#222222",
  6: "#111111",
};

export const levelIndicatorColors: Record<number, string> = {
  0: "transparent",
  1: "#999999",
  2: "#777777",
  3: "#555555",
  4: "#333333",
  5: "#222222",
  6: "#111111",
};

export const ruleStylePalette: string[] = [
  "transparent",
  "rgba(0, 0, 0, 0.08)",
  "rgba(0, 0, 0, 0.10)",
  "rgba(0, 0, 0, 0.12)",
  "rgba(0, 0, 0, 0.14)",
  "rgba(0, 0, 0, 0.16)",
  "rgba(0, 0, 0, 0.18)",
  "rgba(0, 0, 0, 0.20)",
  "rgba(0, 0, 0, 0.22)",
  "rgba(0, 0, 0, 0.24)",
  "rgba(0, 0, 0, 0.26)",
  "rgba(0, 0, 0, 0.28)",
  "rgba(0, 0, 0, 0.30)",
  "rgba(0, 0, 0, 0.32)",
  "rgba(0, 0, 0, 0.34)",
  "rgba(0, 0, 0, 0.36)",
];

export const fontFamily = "'Cascadia Code', 'Fira Code', 'JetBrains Mono', 'Consolas', monospace";
export const fontSize = 13;
export const rowHeight = 20;
export const lineNumWidth = 70;
export const gutterWidth = 12;
