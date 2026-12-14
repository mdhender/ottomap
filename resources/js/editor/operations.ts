import type { LayerPayload, OffsetLayout, StorageType } from '../types/map'
import { allocateDenseArray, isDenseStorageType, type ChunkStore, type DenseArray } from './chunkStore'
import { CHUNK_SIZE, chunkKey, hexNeighbors, type OffsetCoord } from './hexMath'
import { StrokeDiffBuilder, type HistoryCommand, type TouchedChunk } from './history'
import type { SelectionMask } from './selection'

export interface EditResult {
  command: HistoryCommand | null
  touchedChunks: TouchedChunk[]
  changedCount: number
  elapsedMs: number
}

export interface HexClipboard {
  sourceLayerId: number
  sourceLayerName: string
  storageType: StorageType
  originCol: number
  originRow: number
  dCols: Int32Array
  dRows: Int32Array
  values: DenseArray
  count: number
}

/**
 * Paints an explicit list of hexes (e.g. Line or Rectangle tool) onto a dense layer,
 * returning an undoable HistoryCommand and list of invalidated chunks.
 */
export function paintHexList(
  store: ChunkStore,
  layer: LayerPayload,
  hexes: readonly OffsetCoord[],
  value: number,
  label: string,
  mask?: SelectionMask | null
): EditResult {
  const t0 = performance.now()
  if (!isDenseStorageType(layer.storage_type) || hexes.length === 0) {
    return { command: null, touchedChunks: [], changedCount: 0, elapsedMs: performance.now() - t0 }
  }

  const builder = new StrokeDiffBuilder(layer.id, layer.storage_type, store.cols)
  const touched: TouchedChunk[] = []
  const seenChunks = new Set<number>()
  const constrain = Boolean(mask && !mask.isEmpty())

  for (let i = 0; i < hexes.length; i++) {
    const { col, row } = hexes[i]
    if (col < 0 || col >= store.cols || row < 0 || row >= store.rows) continue
    if (constrain && !mask!.has(col, row)) continue

    const before = store.getValue(layer.id, col, row)
    if (before === value) continue
    const ch = store.setValue(layer.id, col, row, value)
    if (ch) {
      builder.record(col, row, before, value)
      const k = chunkKey(ch.cx, ch.cy)
      if (!seenChunks.has(k)) {
        seenChunks.add(k)
        touched.push({ layerId: layer.id, cx: ch.cx, cy: ch.cy })
      }
    }
  }

  const command = builder.build(label)
  return {
    command,
    touchedChunks: touched,
    changedCount: command ? command.diffs[0].indices.length : 0,
    elapsedMs: performance.now() - t0,
  }
}

/**
 * Contiguous BFS flood fill on a dense layer starting from (startCol, startRow).
 * Respects map wrapping and, when a selection is active containing the start hex, stays inside the selection.
 */
export function floodFill(
  store: ChunkStore,
  layer: LayerPayload,
  startCol: number,
  startRow: number,
  fillValue: number,
  layout: OffsetLayout,
  wrapX: boolean,
  wrapY: boolean,
  mask?: SelectionMask | null
): EditResult {
  const t0 = performance.now()
  if (!isDenseStorageType(layer.storage_type)) {
    return { command: null, touchedChunks: [], changedCount: 0, elapsedMs: performance.now() - t0 }
  }

  const cols = store.cols
  const rows = store.rows
  if (startCol < 0 || startCol >= cols || startRow < 0 || startRow >= rows) {
    return { command: null, touchedChunks: [], changedCount: 0, elapsedMs: performance.now() - t0 }
  }

  const constrain = Boolean(mask && !mask.isEmpty() && mask.has(startCol, startRow))
  const targetVal = store.getValue(layer.id, startCol, startRow)
  if (targetVal === fillValue) {
    return { command: null, touchedChunks: [], changedCount: 0, elapsedMs: performance.now() - t0 }
  }

  const total = cols * rows
  const visited = new Uint8Array(total)
  const queue = new Uint32Array(total)
  let head = 0
  let tail = 0

  const startIdx = startRow * cols + startCol
  visited[startIdx] = 1
  queue[tail++] = startIdx

  while (head < tail) {
    const idx = queue[head++]
    const row = Math.floor(idx / cols)
    const col = idx - row * cols
    const neighbors = hexNeighbors(col, row, cols, rows, layout, wrapX, wrapY)
    for (let i = 0; i < neighbors.length; i++) {
      const n = neighbors[i]
      const nIdx = n.row * cols + n.col
      if (visited[nIdx] === 1) continue
      if (constrain && mask!.bits[nIdx] !== 1) continue
      if (store.getValue(layer.id, n.col, n.row) !== targetVal) continue
      visited[nIdx] = 1
      queue[tail++] = nIdx
    }
  }

  if (tail === 0) {
    return { command: null, touchedChunks: [], changedCount: 0, elapsedMs: performance.now() - t0 }
  }

  const indices = queue.slice(0, tail)
  const before = allocateDenseArray(layer.storage_type, tail, targetVal)
  const after = allocateDenseArray(layer.storage_type, tail, fillValue)

  const touched: TouchedChunk[] = []
  const seenChunks = new Set<number>()

  for (let i = 0; i < tail; i++) {
    const flat = indices[i]
    const row = Math.floor(flat / cols)
    const col = flat - row * cols
    const ch = store.setValue(layer.id, col, row, fillValue)
    if (ch) {
      const k = chunkKey(ch.cx, ch.cy)
      if (!seenChunks.has(k)) {
        seenChunks.add(k)
        touched.push({ layerId: layer.id, cx: ch.cx, cy: ch.cy })
      }
    }
  }

  const command: HistoryCommand = {
    label: `Flood Fill (${tail.toLocaleString()} hexes)`,
    diffs: [
      {
        layerId: layer.id,
        storageType: layer.storage_type,
        indices,
        before,
        after,
      },
    ],
  }

  return {
    command,
    touchedChunks: touched,
    changedCount: tail,
    elapsedMs: performance.now() - t0,
  }
}

/**
 * Bulk-fills every hex in `mask` on `layer` with `fillValue` using chunk-aligned writes.
 * Optimized to run in a few milliseconds even when modifying hundreds of thousands of hexes.
 */
export function fillSelection(
  store: ChunkStore,
  layer: LayerPayload,
  mask: SelectionMask,
  fillValue: number,
  label = 'Fill Selection'
): EditResult {
  const t0 = performance.now()
  if (!isDenseStorageType(layer.storage_type) || mask.isEmpty() || !mask.bounds) {
    return { command: null, touchedChunks: [], changedCount: 0, elapsedMs: performance.now() - t0 }
  }

  const cols = store.cols
  const rows = store.rows
  const bits = mask.bits
  const bounds = mask.bounds
  const maxChanged = mask.count
  const defaultVal = layer.default_value

  const indices = new Uint32Array(maxChanged)
  const before = allocateDenseArray(layer.storage_type, maxChanged)
  const after = allocateDenseArray(layer.storage_type, maxChanged)
  let changed = 0

  const touched: TouchedChunk[] = []

  const cx0 = bounds.minCol >> 6
  const cx1 = bounds.maxCol >> 6
  const cy0 = bounds.minRow >> 6
  const cy1 = bounds.maxRow >> 6

  for (let cy = cy0; cy <= cy1; cy++) {
    const rowBase = cy * CHUNK_SIZE
    const lr0 = Math.max(0, bounds.minRow - rowBase)
    const lr1 = Math.min(CHUNK_SIZE - 1, Math.min(rows - 1, bounds.maxRow) - rowBase)

    for (let cx = cx0; cx <= cx1; cx++) {
      const colBase = cx * CHUNK_SIZE
      const lc0 = Math.max(0, bounds.minCol - colBase)
      const lc1 = Math.min(CHUNK_SIZE - 1, Math.min(cols - 1, bounds.maxCol) - colBase)

      let arr = store.getChunk(layer.id, cx, cy)
      if (!arr && fillValue === defaultVal) {
        // Chunk is already uniform defaultValue and we're filling with defaultValue.
        continue
      }

      let chunkModified = false
      for (let lr = lr0; lr <= lr1; lr++) {
        const mapRow = rowBase + lr
        const rowOff = mapRow * cols + colBase
        const srcRow = lr << 6

        for (let lc = lc0; lc <= lc1; lc++) {
          if (bits[rowOff + lc] !== 1) continue
          const localIdx = srcRow | lc
          const prev = arr ? arr[localIdx] : defaultVal
          if (prev === fillValue) continue

          if (!arr) {
            arr = store.ensureChunk(layer.id, cx, cy) ?? undefined
            if (!arr) continue
          }
          arr[localIdx] = fillValue
          indices[changed] = rowOff + lc
          before[changed] = prev
          after[changed] = fillValue
          changed++
          chunkModified = true
        }
      }

      if (chunkModified) {
        store.markChunkDirty(layer.id, cx, cy)
        touched.push({ layerId: layer.id, cx, cy })
      }
    }
  }

  if (changed === 0) {
    return { command: null, touchedChunks: [], changedCount: 0, elapsedMs: performance.now() - t0 }
  }

  const command: HistoryCommand = {
    label,
    diffs: [
      {
        layerId: layer.id,
        storageType: layer.storage_type,
        indices: changed === maxChanged ? indices : indices.slice(0, changed),
        before: changed === maxChanged ? before : before.slice(0, changed),
        after: changed === maxChanged ? after : after.slice(0, changed),
      },
    ],
  }

  return {
    command,
    touchedChunks: touched,
    changedCount: changed,
    elapsedMs: performance.now() - t0,
  }
}

/**
 * Copies selected hexes (or a single fallback hex) on `layer` into a portable relative clipboard.
 */
export function copyFromSelection(
  store: ChunkStore,
  layer: LayerPayload,
  mask: SelectionMask,
  fallbackHex?: OffsetCoord | null
): HexClipboard | null {
  if (!isDenseStorageType(layer.storage_type)) return null

  if (mask.isEmpty()) {
    if (!fallbackHex) return null
    const values = allocateDenseArray(layer.storage_type, 1)
    values[0] = store.getValue(layer.id, fallbackHex.col, fallbackHex.row)
    return {
      sourceLayerId: layer.id,
      sourceLayerName: layer.name,
      storageType: layer.storage_type,
      originCol: fallbackHex.col,
      originRow: fallbackHex.row,
      dCols: new Int32Array([0]),
      dRows: new Int32Array([0]),
      values,
      count: 1,
    }
  }

  const bounds = mask.bounds
  if (!bounds) return null

  const count = mask.count
  const originCol = bounds.minCol
  const originRow = bounds.minRow
  const dCols = new Int32Array(count)
  const dRows = new Int32Array(count)
  const values = allocateDenseArray(layer.storage_type, count)

  const cols = store.cols
  const bits = mask.bits
  let idx = 0

  for (let row = bounds.minRow; row <= bounds.maxRow; row++) {
    const rowOff = row * cols
    for (let col = bounds.minCol; col <= bounds.maxCol; col++) {
      if (bits[rowOff + col] === 1) {
        dCols[idx] = col - originCol
        dRows[idx] = row - originRow
        values[idx] = store.getValue(layer.id, col, row)
        idx++
      }
    }
  }

  return {
    sourceLayerId: layer.id,
    sourceLayerName: layer.name,
    storageType: layer.storage_type,
    originCol,
    originRow,
    dCols,
    dRows,
    values,
    count: idx,
  }
}

/**
 * Pastes `clipboard` onto `targetLayer` anchored at (anchorCol, anchorRow), respecting map bounds and wrapping.
 * Optionally updates `selectionMask` to highlight the newly pasted footprint.
 */
export function pasteClipboard(
  store: ChunkStore,
  targetLayer: LayerPayload,
  clipboard: HexClipboard,
  anchorCol: number,
  anchorRow: number,
  wrapX: boolean,
  wrapY: boolean,
  selectionMask?: SelectionMask | null
): EditResult {
  const t0 = performance.now()
  if (!isDenseStorageType(targetLayer.storage_type) || clipboard.count === 0) {
    return { command: null, touchedChunks: [], changedCount: 0, elapsedMs: performance.now() - t0 }
  }

  const cols = store.cols
  const rows = store.rows
  const builder = new StrokeDiffBuilder(targetLayer.id, targetLayer.storage_type, cols)
  const touched: TouchedChunk[] = []
  const seenChunks = new Set<number>()
  const pastedHexes: OffsetCoord[] = []

  for (let i = 0; i < clipboard.count; i++) {
    let col = anchorCol + clipboard.dCols[i]
    let row = anchorRow + clipboard.dRows[i]

    if (wrapX) {
      col = ((col % cols) + cols) % cols
    } else if (col < 0 || col >= cols) {
      continue
    }

    if (wrapY) {
      row = ((row % rows) + rows) % rows
    } else if (row < 0 || row >= rows) {
      continue
    }

    pastedHexes.push({ col, row })
    const val = clipboard.values[i]
    const before = store.getValue(targetLayer.id, col, row)
    if (before === val) continue

    const ch = store.setValue(targetLayer.id, col, row, val)
    if (ch) {
      builder.record(col, row, before, val)
      const k = chunkKey(ch.cx, ch.cy)
      if (!seenChunks.has(k)) {
        seenChunks.add(k)
        touched.push({ layerId: targetLayer.id, cx: ch.cx, cy: ch.cy })
      }
    }
  }

  if (selectionMask && pastedHexes.length > 0) {
    selectionMask.applyHexes(pastedHexes, 'replace')
  }

  const command = builder.build(`Paste (${pastedHexes.length.toLocaleString()} hexes)`)
  return {
    command,
    touchedChunks: touched,
    changedCount: command ? command.diffs[0].indices.length : 0,
    elapsedMs: performance.now() - t0,
  }
}
