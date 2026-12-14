import type { StorageType } from '../types/map'
import { allocateDenseArray, type ChunkStore, type DenseArray } from './chunkStore'
import { chunkKey } from './hexMath'

export interface LayerDiff {
  layerId: number
  storageType: StorageType
  indices: Uint32Array // flat hex indices: row * cols + col
  before: DenseArray
  after: DenseArray
}

export interface HistoryCommand {
  label: string
  diffs: LayerDiff[]
}

export interface TouchedChunk {
  layerId: number
  cx: number
  cy: number
}

/**
 * Accumulates interactive edits (e.g. brush or pencil strokes) on a single dense layer
 * and compacts them into a minimal TypedArray diff on stroke end.
 */
export class StrokeDiffBuilder {
  private readonly layerId: number
  private readonly storageType: StorageType
  private readonly cols: number
  private readonly beforeByIndex = new Map<number, number>()
  private readonly afterByIndex = new Map<number, number>()

  constructor(layerId: number, storageType: StorageType, cols: number) {
    this.layerId = layerId
    this.storageType = storageType
    this.cols = cols
  }

  record(col: number, row: number, beforeVal: number, afterVal: number): void {
    const idx = row * this.cols + col
    if (!this.beforeByIndex.has(idx)) {
      this.beforeByIndex.set(idx, beforeVal)
    }
    this.afterByIndex.set(idx, afterVal)
  }

  size(): number {
    return this.beforeByIndex.size
  }

  build(label: string): HistoryCommand | null {
    if (this.beforeByIndex.size === 0) return null

    // Count net changed hexes (dropping hexes painted back to their original value).
    let changed = 0
    for (const [idx, bVal] of this.beforeByIndex.entries()) {
      if (this.afterByIndex.get(idx) !== bVal) {
        changed++
      }
    }
    if (changed === 0) return null

    const indices = new Uint32Array(changed)
    const before = allocateDenseArray(this.storageType, changed)
    const after = allocateDenseArray(this.storageType, changed)

    let i = 0
    for (const [idx, bVal] of this.beforeByIndex.entries()) {
      const aVal = this.afterByIndex.get(idx)!
      if (aVal !== bVal) {
        indices[i] = idx
        before[i] = bVal
        after[i] = aVal
        i++
      }
    }

    return {
      label,
      diffs: [
        {
          layerId: this.layerId,
          storageType: this.storageType,
          indices,
          before,
          after,
        },
      ],
    }
  }
}

export class HistoryStack {
  private readonly undoStack: HistoryCommand[] = []
  private readonly redoStack: HistoryCommand[] = []
  private readonly maxDepth: number

  constructor(maxDepth = 100) {
    this.maxDepth = maxDepth
  }

  push(cmd: HistoryCommand): void {
    if (cmd.diffs.length === 0) return
    this.undoStack.push(cmd)
    if (this.undoStack.length > this.maxDepth) {
      this.undoStack.shift()
    }
    this.redoStack.length = 0
  }

  canUndo(): boolean {
    return this.undoStack.length > 0
  }

  canRedo(): boolean {
    return this.redoStack.length > 0
  }

  undoLabel(): string | null {
    return this.undoStack.length > 0 ? this.undoStack[this.undoStack.length - 1].label : null
  }

  redoLabel(): string | null {
    return this.redoStack.length > 0 ? this.redoStack[this.redoStack.length - 1].label : null
  }

  undoCount(): number {
    return this.undoStack.length
  }

  redoCount(): number {
    return this.redoStack.length
  }

  clear(): void {
    this.undoStack.length = 0
    this.redoStack.length = 0
  }

  undo(store: ChunkStore): { command: HistoryCommand; touchedChunks: TouchedChunk[] } | null {
    const cmd = this.undoStack.pop()
    if (!cmd) return null
    const touchedChunks = applyCommand(store, cmd, 'undo')
    this.redoStack.push(cmd)
    return { command: cmd, touchedChunks }
  }

  redo(store: ChunkStore): { command: HistoryCommand; touchedChunks: TouchedChunk[] } | null {
    const cmd = this.redoStack.pop()
    if (!cmd) return null
    const touchedChunks = applyCommand(store, cmd, 'redo')
    this.undoStack.push(cmd)
    return { command: cmd, touchedChunks }
  }
}

function applyCommand(store: ChunkStore, cmd: HistoryCommand, direction: 'undo' | 'redo'): TouchedChunk[] {
  const cols = store.cols
  const touched: TouchedChunk[] = []
  const seen = new Set<number>()

  for (let d = 0; d < cmd.diffs.length; d++) {
    const diff = cmd.diffs[d]
    const values = direction === 'undo' ? diff.before : diff.after
    const indices = diff.indices
    const layerId = diff.layerId

    let cachedKey = -1
    let cachedArr = null as DenseArray | null

    for (let i = 0; i < indices.length; i++) {
      const flat = indices[i]
      const row = Math.floor(flat / cols)
      const col = flat - row * cols
      const cx = col >> 6
      const cy = row >> 6
      const key = chunkKey(cx, cy)

      if (key !== cachedKey) {
        cachedArr = store.ensureChunk(layerId, cx, cy)
        cachedKey = key
        if (cachedArr) {
          store.markChunkDirty(layerId, cx, cy)
          const seenKey = layerId * 4294967296 + key
          if (!seen.has(seenKey)) {
            seen.add(seenKey)
            touched.push({ layerId, cx, cy })
          }
        }
      }

      if (cachedArr) {
        cachedArr[((row & 63) << 6) | (col & 63)] = values[i]
      }
    }
  }

  return touched
}
