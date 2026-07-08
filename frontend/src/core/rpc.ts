import { API } from "../../bindings/iz/internal/ipc/index.js";
import type { ViewInfo, RowBatch } from "../../bindings/iz/internal/ipc/models.js";

export type { ViewInfo, RowBatch };
export type { Row } from "../../bindings/iz/internal/ipc/models.js";
export type { SGRSpan } from "../../bindings/iz/internal/parse/models.js";

export async function openFile(path: string): Promise<ViewInfo> {
  return API.OpenFile(path);
}

export async function startTail(path: string): Promise<ViewInfo> {
  return API.StartTail(path);
}

export async function startStdin(): Promise<ViewInfo> {
  return API.StartStdin();
}

export async function getRows(
  viewID: string,
  start: number,
  count: number,
): Promise<RowBatch> {
  return API.GetRows(viewID, start, count);
}

export async function closeSource(sourceID: string): Promise<void> {
  return API.CloseSource(sourceID);
}

export async function pickFile(): Promise<string> {
  return API.PickFile();
}

export async function setRules(sourceID: string, rules: { id: string; filter: string; style: number; notify: boolean; enabled: boolean }[]): Promise<void> {
  return API.SetRules(sourceID, rules);
}

export async function createView(
  sourceID: string,
  filter: string,
): Promise<ViewInfo> {
  return API.CreateView(sourceID, filter);
}

export async function disposeView(viewID: string): Promise<void> {
  return API.DisposeView(viewID);
}

export async function searchNext(
  viewID: string,
  fromLine: number,
  filter: string,
): Promise<{ f: boolean; l: number; r: number; w: boolean }> {
  return API.SearchNext(viewID, fromLine, filter);
}

export async function searchPrev(
  viewID: string,
  fromLine: number,
  filter: string,
): Promise<{ f: boolean; l: number; r: number; w: boolean }> {
  return API.SearchPrev(viewID, fromLine, filter);
}

export async function getFullLine(
  viewID: string,
  lineID: number,
): Promise<{ i: number; t: string; l: number; ts?: number; s?: number; fmt: number; tr: boolean }> {
  return API.GetFullLine(viewID, lineID);
}

export async function exportView(
  viewID: string,
  path: string,
  fromLine: number,
  toLine: number,
): Promise<void> {
  return API.ExportView(viewID, path, fromLine, toLine);
}

export async function pickSaveFile(): Promise<string> {
  return API.PickSaveFile();
}

