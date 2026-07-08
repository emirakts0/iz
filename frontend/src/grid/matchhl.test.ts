import { describe, it, expect } from "vitest";
import { compileHighlighter } from "./matchhl";

describe("compileHighlighter", () => {
  it("returns null for empty or whitespace filter", () => {
    expect(compileHighlighter("")).toBeNull();
    expect(compileHighlighter("   ")).toBeNull();
  });

  it("matches bare words case-insensitively", () => {
    const hl = compileHighlighter("error")!;
    expect(hl.spans("An ERROR occurred")).toEqual([{ start: 3, end: 8 }]);
    expect(hl.spans("no match here")).toEqual([]);
  });

  it("finds multiple occurrences of a word", () => {
    const hl = compileHighlighter("ab")!;
    expect(hl.spans("ab cd ab")).toEqual([
      { start: 0, end: 2 },
      { start: 6, end: 8 },
    ]);
  });

  it("highlights every AND term", () => {
    const hl = compileHighlighter("error timeout")!;
    expect(hl.spans("error: timeout")).toEqual([
      { start: 0, end: 5 },
      { start: 7, end: 14 },
    ]);
  });

  it("skips the OR keyword but highlights both operands", () => {
    const hl = compileHighlighter("error OR warn")!;
    expect(hl.spans("warn then error")).toEqual([
      { start: 0, end: 4 },
      { start: 10, end: 15 },
    ]);
  });

  it("ignores negated terms", () => {
    const hl = compileHighlighter("error -debug")!;
    expect(hl.spans("error debug")).toEqual([{ start: 0, end: 5 }]);
  });

  it("ignores negated phrases and regexes", () => {
    const hl = compileHighlighter('error -"debug mode" -/tra.e/')!;
    expect(hl.spans("error debug mode trace")).toEqual([{ start: 0, end: 5 }]);
  });

  it("matches exact phrases case-sensitively", () => {
    const hl = compileHighlighter('"Exact Phrase"')!;
    expect(hl.spans("an Exact Phrase here")).toEqual([{ start: 3, end: 15 }]);
    expect(hl.spans("an exact phrase here")).toEqual([]);
  });

  it("matches regexes", () => {
    const hl = compileHighlighter("/err\\w+/")!;
    expect(hl.spans("an errXYZ here")).toEqual([{ start: 3, end: 9 }]);
  });

  it("survives invalid regexes", () => {
    const hl = compileHighlighter("/[invalid/ error");
    expect(hl).not.toBeNull();
    expect(hl!.spans("some error")).toEqual([{ start: 5, end: 10 }]);
  });

  it("returns null when only negations remain", () => {
    expect(compileHighlighter("-error")).toBeNull();
  });

  it("strips parentheses", () => {
    const hl = compileHighlighter("(error warn)")!;
    expect(hl.spans("error warn")).toEqual([
      { start: 0, end: 5 },
      { start: 6, end: 10 },
    ]);
  });

  it("merges overlapping spans", () => {
    const hl = compileHighlighter("abcd bcde")!;
    expect(hl.spans("abcdef")).toEqual([{ start: 0, end: 5 }]);
  });

  it("caps span count", () => {
    const hl = compileHighlighter("a")!;
    const spans = hl.spans("a".repeat(1000));
    // 1000 adjacent single-char matches merge into one span,
    // but collection stops at the cap before merging
    expect(spans.length).toBeGreaterThan(0);
    expect(spans[spans.length - 1]!.end).toBeLessThanOrEqual(128);
  });

  it("does not loop on zero-length regex matches", () => {
    const hl = compileHighlighter("/x*/")!;
    expect(hl.spans("yyy")).toEqual([]);
  });
});
