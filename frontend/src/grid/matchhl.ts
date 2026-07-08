// Filter match highlighting. Pure TS, framework-independent.
//
// Compiles the active filter string into a highlighter that finds the
// character spans matched by the filter's positive leaves (bare words,
// "exact phrases", /regexes/). Negations (-term), OR keywords and
// parentheses contribute nothing to highlight. Matching mirrors the
// backend parser: bare words are case-insensitive, phrases are
// case-sensitive, regexes use their own flags.

export interface MatchSpan {
  start: number;
  end: number;
}

export interface Highlighter {
  /** Identity of the compiled filter — used for span caching per row. */
  key: string;
  spans(text: string): MatchSpan[];
}

const MAX_SPANS = 128;

interface Needle {
  text: string;
  caseSensitive: boolean;
}

export function compileHighlighter(filter: string): Highlighter | null {
  const trimmed = filter.trim();
  if (!trimmed) return null;

  const needles: Needle[] = [];
  const regexes: RegExp[] = [];

  let i = 0;
  const n = trimmed.length;
  while (i < n) {
    const c = trimmed[i]!;
    if (c === " " || c === "\t" || c === "(" || c === ")") {
      i++;
      continue;
    }
    if (c === "-") {
      // negation: skip the whole term (word, phrase or regex)
      i++;
      i = skipTerm(trimmed, i);
      continue;
    }
    if (c === '"') {
      const end = trimmed.indexOf('"', i + 1);
      if (end < 0) break;
      const phrase = trimmed.slice(i + 1, end);
      if (phrase) needles.push({ text: phrase, caseSensitive: true });
      i = end + 1;
      continue;
    }
    if (c === "/") {
      const end = trimmed.indexOf("/", i + 1);
      if (end < 0) break;
      const src = trimmed.slice(i + 1, end);
      if (src) {
        try {
          regexes.push(new RegExp(src, "g"));
        } catch {
          // invalid in JS (or RE2-only syntax): skip highlighting for it
        }
      }
      i = end + 1;
      continue;
    }
    const end = wordEnd(trimmed, i);
    const word = trimmed.slice(i, end);
    if (word && word !== "OR") {
      needles.push({ text: word.toLowerCase(), caseSensitive: false });
    }
    i = end;
  }

  if (needles.length === 0 && regexes.length === 0) return null;

  const hasCI = needles.some((nd) => !nd.caseSensitive);

  return {
    key: trimmed,
    spans(text: string): MatchSpan[] {
      const spans: MatchSpan[] = [];
      const lower = hasCI ? text.toLowerCase() : "";

      for (const nd of needles) {
        const haystack = nd.caseSensitive ? text : lower;
        let from = 0;
        while (spans.length < MAX_SPANS) {
          const at = haystack.indexOf(nd.text, from);
          if (at < 0) break;
          spans.push({ start: at, end: at + nd.text.length });
          from = at + nd.text.length;
        }
      }

      for (const re of regexes) {
        re.lastIndex = 0;
        let m: RegExpExecArray | null;
        while (spans.length < MAX_SPANS && (m = re.exec(text)) !== null) {
          if (m[0].length === 0) {
            re.lastIndex++;
            continue;
          }
          spans.push({ start: m.index, end: m.index + m[0].length });
        }
      }

      return mergeSpans(spans);
    },
  };
}

function skipTerm(s: string, i: number): number {
  if (i >= s.length) return i;
  const c = s[i]!;
  if (c === '"') {
    const end = s.indexOf('"', i + 1);
    return end < 0 ? s.length : end + 1;
  }
  if (c === "/") {
    const end = s.indexOf("/", i + 1);
    return end < 0 ? s.length : end + 1;
  }
  return wordEnd(s, i);
}

function wordEnd(s: string, i: number): number {
  while (i < s.length) {
    const c = s[i]!;
    if (c === " " || c === "\t" || c === "(" || c === ")") break;
    i++;
  }
  return i;
}

function mergeSpans(spans: MatchSpan[]): MatchSpan[] {
  if (spans.length <= 1) return spans;
  spans.sort((a, b) => a.start - b.start || a.end - b.end);
  const merged: MatchSpan[] = [spans[0]!];
  for (let i = 1; i < spans.length; i++) {
    const s = spans[i]!;
    const last = merged[merged.length - 1]!;
    if (s.start <= last.end) {
      if (s.end > last.end) last.end = s.end;
    } else {
      merged.push(s);
    }
  }
  return merged;
}
