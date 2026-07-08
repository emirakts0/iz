const STORAGE_KEY = "iz_bookmarks";

export interface Bookmark {
  id: string;
  sourceId: string;
  line: number;
  note: string;
  createdAt: number;
}

function loadAll(): Bookmark[] {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return [];
    return JSON.parse(raw) as Bookmark[];
  } catch {
    return [];
  }
}

function saveAll(bookmarks: Bookmark[]): void {
  localStorage.setItem(STORAGE_KEY, JSON.stringify(bookmarks));
}

export function getBookmarks(sourceId: string): Bookmark[] {
  return loadAll().filter((b) => b.sourceId === sourceId);
}

export function addBookmark(sourceId: string, line: number, note: string = ""): Bookmark {
  const all = loadAll();
  const existing = all.find((b) => b.sourceId === sourceId && b.line === line);
  if (existing) return existing;

  const bm: Bookmark = {
    id: crypto.randomUUID ? crypto.randomUUID() : Math.random().toString(36).slice(2),
    sourceId,
    line,
    note,
    createdAt: Date.now(),
  };
  all.push(bm);
  saveAll(all);
  return bm;
}

export function removeBookmark(sourceId: string, line: number): void {
  const all = loadAll().filter((b) => !(b.sourceId === sourceId && b.line === line));
  saveAll(all);
}

export function toggleBookmark(sourceId: string, line: number): { added: boolean; bookmark?: Bookmark } {
  const existing = getBookmarks(sourceId).find((b) => b.line === line);
  if (existing) {
    removeBookmark(sourceId, line);
    return { added: false };
  }
  const bm = addBookmark(sourceId, line);
  return { added: true, bookmark: bm };
}

export function hasBookmark(sourceId: string, line: number): boolean {
  return getBookmarks(sourceId).some((b) => b.line === line);
}

export function clearBookmarks(sourceId: string): void {
  const all = loadAll().filter((b) => b.sourceId !== sourceId);
  saveAll(all);
}
