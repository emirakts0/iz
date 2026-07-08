import { Events } from "@wailsio/runtime";
import type { Accessor, Setter } from "solid-js";

export interface ViewUpdatePayload {
  v: string;
  n: number;
  g: number;
  rg?: number;
  sc?: boolean;
  p?: number;
}

export interface SourceErrorPayload {
  src: string;
  msg: string;
}

export interface SourceStatsPayload {
  src: string;
  lps: number;
  bytes: number;
}

export function onSourceError(
  setError: Setter<string | null>,
): () => void {
  return Events.On("source:error", (event: unknown) => {
    const data = (event as { data?: SourceErrorPayload }).data;
    if (!data) return;
    setError(data.msg);
  });
}

export interface RuleHitPayload {
  rule: string;
  src: string;
  count: number;
  lr: number;
}

let ruleHitCallbacks: ((payload: RuleHitPayload) => void)[] = [];
let ruleHitSubscribed = false;

export function onRuleHit(cb: (payload: RuleHitPayload) => void): void {
  ruleHitCallbacks.push(cb);
  if (!ruleHitSubscribed) {
    ruleHitSubscribed = true;
    Events.On("rule:hit", (event: unknown) => {
      const data = (event as { data?: RuleHitPayload }).data;
      if (!data) return;
      const payload = { ...data };
      for (const cb of ruleHitCallbacks) {
        cb(payload);
      }
    });
  }
}

