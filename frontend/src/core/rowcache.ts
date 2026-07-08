import { getRows } from "./rpc";
import type { Row } from "./rpc";

const BLOCK = 256;
const MAX_BLOCKS = 64;

interface Block {
  gen: number;
  rulesGen: number;
  rows: (Row | null)[];
  state: "loading" | "ready";
  firstRow: number;
}

interface PendingRequest {
  viewId: string;
  firstRow: number;
  promise: Promise<Row[]>;
}

export interface CacheCallbacks {
  onBlockReady: (firstRow: number, lastRow: number) => void;
}

export class RowCache {
  private cache = new Map<string, Block>();
  private accessOrder: string[] = [];
  private pending = new Map<string, PendingRequest>();
  private callbacks: CacheCallbacks;

  constructor(callbacks: CacheCallbacks) {
    this.callbacks = callbacks;
  }

  get(viewId: string, row: number): Row | undefined {
    const blockIdx = Math.floor(row / BLOCK);
    const key = `${viewId}:${blockIdx}`;
    const block = this.cache.get(key);
    if (!block || block.state !== "ready") return undefined;

    const localIdx = row - block.firstRow;
    const r = block.rows[localIdx];
    return r ?? undefined;
  }

  ensure(viewId: string, first: number, last: number, totalRows?: number): void {
    const firstBlock = Math.floor(first / BLOCK);
    const lastBlock = Math.floor(last / BLOCK);

    const needed: number[] = [];
    for (let b = firstBlock; b <= lastBlock; b++) {
      const key = `${viewId}:${b}`;
      if (!this.cache.has(key)) {
        needed.push(b);
      }
    }

    const prefetchBlocks = 2;
    for (let b = firstBlock - 1; b >= firstBlock - prefetchBlocks && b >= 0; b--) {
      const key = `${viewId}:${b}`;
      if (!this.cache.has(key)) {
        needed.push(b);
      }
    }
    for (let b = lastBlock + 1; b <= lastBlock + prefetchBlocks; b++) {
      if (totalRows !== undefined && b * BLOCK >= totalRows) break;
      const key = `${viewId}:${b}`;
      if (!this.cache.has(key)) {
        needed.push(b);
      }
    }

    for (const b of needed) {
      const key = `${viewId}:${b}`;
      if (this.pending.has(key)) continue;
      this.fetchBlock(viewId, b, key);
    }
  }

  private fetchBlock(viewId: string, blockIdx: number, key: string): void {
    const firstRow = blockIdx * BLOCK;
    const block: Block = {
      gen: 0,
      rulesGen: 0,
      rows: new Array(BLOCK).fill(null),
      state: "loading",
      firstRow,
    };
    this.setBlock(key, block);

    this.pending.set(key, { viewId, firstRow, promise: Promise.resolve([]) });

    getRows(viewId, firstRow, BLOCK)
      .then((batch) => {
        this.pending.delete(key);
        const loaded = this.fillBlock(viewId, firstRow, batch.r, blockIdx, batch.rg ?? 0);
        if (loaded) {
          this.callbacks.onBlockReady(firstRow, firstRow + BLOCK - 1);
        }
        return batch.r;
      })
      .catch(() => {
        this.pending.delete(key);
        this.cache.delete(key);
        const idx = this.accessOrder.indexOf(key);
        if (idx >= 0) this.accessOrder.splice(idx, 1);
      });
  }

  private fillBlock(
    viewId: string,
    firstRow: number,
    rows: Row[],
    blockIdx: number,
    rulesGen: number,
  ): boolean {
    const key = `${viewId}:${blockIdx}`;
    const block = this.cache.get(key);
    if (!block) return false;

    for (let i = 0; i < rows.length; i++) {
      const row = rows[i]!;
      const localIdx = row.i - firstRow;
      if (localIdx >= 0 && localIdx < BLOCK) {
        block.rows[localIdx] = row;
      }
    }
    block.state = "ready";
    block.rulesGen = rulesGen;

    this.touch(key);
    return true;
  }

  private setBlock(key: string, block: Block): void {
    this.cache.set(key, block);
    this.touch(key);
    this.evict();
  }

  private touch(key: string): void {
    const idx = this.accessOrder.indexOf(key);
    if (idx >= 0) this.accessOrder.splice(idx, 1);
    this.accessOrder.push(key);
  }

  private evict(): void {
    while (this.accessOrder.length > MAX_BLOCKS) {
      const key = this.accessOrder.shift();
      if (key) {
        this.cache.delete(key);
        this.pending.delete(key);
      }
    }
  }

  invalidateBlock(viewId: string, row: number): void {
    const blockIdx = Math.floor(row / BLOCK);
    const key = `${viewId}:${blockIdx}`;
    this.cache.delete(key);
    this.pending.delete(key);
    this.accessOrder = this.accessOrder.filter((k) => k !== key);
  }

  onRulesGen(rulesGen: number): void {
    for (const [key, block] of this.cache) {
      if (block.state === "ready" && block.rulesGen < rulesGen) {
        this.cache.delete(key);
        this.pending.delete(key);
      }
    }
    this.accessOrder = this.accessOrder.filter((k) => this.cache.has(k));
  }

  invalidateView(viewId: string): void {
    const prefix = `${viewId}:`;
    for (const key of [...this.cache.keys()]) {
      if (key.startsWith(prefix)) {
        this.cache.delete(key);
        this.pending.delete(key);
      }
    }
    this.accessOrder = this.accessOrder.filter((k) => !k.startsWith(prefix));
  }
}
