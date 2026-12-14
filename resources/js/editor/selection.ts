import type { OffsetLayout, Orientation } from '../types/map'
import type { ChunkStore, DenseArray } from './chunkStore'
import {
  CHUNK_SIZE,
  hexNeighbors,
  offsetToWorld,
  pointInPolygon,
  visibleOffsetRange,
  type OffsetCoord,
  type WorldPoint,
} from './hexMath'

export type SelectionMode = 'replace' | 'add' | 'subtract'

export type AttributeOperator = 'eq' | 'neq' | 'gt' | 'gte' | 'lt' | 'lte' | 'between' | 'in' | 'not_in'

export interface AttributeCondition {
  layerId: number
  op: AttributeOperator
  value: number
  valueMax?: number
  values?: number[]
}

export interface AttributeQuery {
  combinator: 'AND' | 'OR'
  conditions: AttributeCondition[]
}

export interface AttributeQueryResult {
  matchedCount: number
  selectedCount: number
  elapsedMs: number
}

export interface SelectionBounds {
  minCol: number
  maxCol: number
  minRow: number
  maxRow: number
}

/**
 * Dense per-hex selection mask backed by a single Uint8Array (1 byte per hex = 1 MB for 1M hexes).
 * Tracks selection count, bounding box, and a monotonic revision counter for renderer tile caching.
 */
export class SelectionMask {
  readonly cols: number
  readonly rows: number
  readonly bits: Uint8Array
  private _count = 0
  private _revision = 0
  private _bounds: SelectionBounds | null = null

  constructor(cols: number, rows: number) {
    this.cols = cols
    this.rows = rows
    this.bits = new Uint8Array(cols * rows)
  }

  get count(): number {
    return this._count
  }

  get revision(): number {
    return this._revision
  }

  get bounds(): SelectionBounds | null {
    return this._bounds
  }

  isEmpty(): boolean {
    return this._count === 0
  }

  has(col: number, row: number): boolean {
    if (col < 0 || col >= this.cols || row < 0 || row >= this.rows) return false
    return this.bits[row * this.cols + col] === 1
  }

  clear(): boolean {
    if (this._count === 0) return false
    this.bits.fill(0)
    this._count = 0
    this._bounds = null
    this._revision++
    return true
  }

  selectAll(): void {
    this.bits.fill(1)
    this._count = this.bits.length
    this._bounds =
      this.cols > 0 && this.rows > 0
        ? { minCol: 0, maxCol: this.cols - 1, minRow: 0, maxRow: this.rows - 1 }
        : null
    this._revision++
  }

  invert(): void {
    const bits = this.bits
    let count = 0
    for (let i = 0; i < bits.length; i++) {
      const next = bits[i] === 1 ? 0 : 1
      bits[i] = next
      count += next
    }
    this._count = count
    this.recomputeBounds()
    this._revision++
  }

  applyHexes(hexes: readonly OffsetCoord[], mode: SelectionMode): void {
    const bits = this.bits
    const cols = this.cols
    const rows = this.rows

    if (mode === 'replace') {
      bits.fill(0)
      this._count = 0
    }

    const target = mode === 'subtract' ? 0 : 1
    let count = this._count

    for (let i = 0; i < hexes.length; i++) {
      const { col, row } = hexes[i]
      if (col < 0 || col >= cols || row < 0 || row >= rows) continue
      const idx = row * cols + col
      const prev = bits[idx]
      if (prev !== target) {
        bits[idx] = target
        count += target === 1 ? 1 : -1
      }
    }

    this._count = count
    this.recomputeBounds()
    this._revision++
  }

  selectRect(aCol: number, aRow: number, bCol: number, bRow: number, mode: SelectionMode): void {
    const minCol = Math.max(0, Math.min(aCol, bCol))
    const maxCol = Math.min(this.cols - 1, Math.max(aCol, bCol))
    const minRow = Math.max(0, Math.min(aRow, bRow))
    const maxRow = Math.min(this.rows - 1, Math.max(aRow, bRow))

    const bits = this.bits
    const cols = this.cols

    if (mode === 'replace') {
      bits.fill(0)
      this._count = 0
    }

    if (minCol <= maxCol && minRow <= maxRow) {
      const target = mode === 'subtract' ? 0 : 1
      let count = this._count
      for (let row = minRow; row <= maxRow; row++) {
        const rowOff = row * cols
        for (let col = minCol; col <= maxCol; col++) {
          const idx = rowOff + col
          const prev = bits[idx]
          if (prev !== target) {
            bits[idx] = target
            count += target === 1 ? 1 : -1
          }
        }
      }
      this._count = count
    }

    this.recomputeBounds()
    this._revision++
  }

  selectPolygon(
    polygon: readonly WorldPoint[],
    layout: OffsetLayout,
    orientation: Orientation,
    mode: SelectionMode
  ): void {
    if (polygon.length < 3) return

    let minX = Infinity
    let minY = Infinity
    let maxX = -Infinity
    let maxY = -Infinity
    for (let i = 0; i < polygon.length; i++) {
      const p = polygon[i]
      if (p.x < minX) minX = p.x
      if (p.y < minY) minY = p.y
      if (p.x > maxX) maxX = p.x
      if (p.y > maxY) maxY = p.y
    }

    const range = visibleOffsetRange(minX, minY, maxX, maxY, this.cols, this.rows, orientation)
    const bits = this.bits
    const cols = this.cols

    if (mode === 'replace') {
      bits.fill(0)
      this._count = 0
    }

    const target = mode === 'subtract' ? 0 : 1
    let count = this._count

    for (let row = range.row0; row <= range.row1; row++) {
      const rowOff = row * cols
      for (let col = range.col0; col <= range.col1; col++) {
        const w = offsetToWorld(col, row, layout)
        if (pointInPolygon(w.x, w.y, polygon)) {
          const idx = rowOff + col
          const prev = bits[idx]
          if (prev !== target) {
            bits[idx] = target
            count += target === 1 ? 1 : -1
          }
        }
      }
    }

    this._count = count
    this.recomputeBounds()
    this._revision++
  }

  selectContiguous(
    store: ChunkStore,
    layerId: number,
    startCol: number,
    startRow: number,
    layout: OffsetLayout,
    wrapX: boolean,
    wrapY: boolean,
    mode: SelectionMode
  ): number {
    if (startCol < 0 || startCol >= this.cols || startRow < 0 || startRow >= this.rows) return 0

    const cols = this.cols
    const rows = this.rows
    const targetVal = store.getValue(layerId, startCol, startRow)
    const visited = new Uint8Array(cols * rows)
    const queue = new Uint32Array(cols * rows)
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
        if (store.getValue(layerId, n.col, n.row) !== targetVal) continue
        visited[nIdx] = 1
        queue[tail++] = nIdx
      }
    }

    const bits = this.bits
    if (mode === 'replace') {
      bits.fill(0)
      this._count = 0
    }
    const bitVal = mode === 'subtract' ? 0 : 1
    let count = this._count
    for (let i = 0; i < tail; i++) {
      const idx = queue[i]
      const prev = bits[idx]
      if (prev !== bitVal) {
        bits[idx] = bitVal
        count += bitVal === 1 ? 1 : -1
      }
    }

    this._count = count
    this.recomputeBounds()
    this._revision++
    return tail
  }

  /**
   * Updates internal metadata after external direct writes to `this.bits` (e.g. attribute query).
   */
  commitDirectMutation(count: number, bounds: SelectionBounds | null): void {
    this._count = count
    this._bounds = bounds
    this._revision++
  }

  recomputeBounds(): void {
    if (this._count === 0) {
      this._bounds = null
      return
    }
    const cols = this.cols
    const rows = this.rows
    const bits = this.bits
    let minCol = cols
    let maxCol = -1
    let minRow = rows
    let maxRow = -1

    for (let row = 0; row < rows; row++) {
      const rowOff = row * cols
      for (let col = 0; col < cols; col++) {
        if (bits[rowOff + col] === 1) {
          if (col < minCol) minCol = col
          if (col > maxCol) maxCol = col
          if (row < minRow) minRow = row
          if (row > maxRow) maxRow = row
        }
      }
    }

    this._bounds = maxCol >= minCol ? { minCol, maxCol, minRow, maxRow } : null
  }
}

interface CompiledCondition {
  layerId: number
  defaultValue: number
  op: AttributeOperator
  v0: number
  v1: number
  lookup: Uint8Array | null
  valueSet: Set<number> | null
}

function compileCondition(store: ChunkStore, cond: AttributeCondition): CompiledCondition | null {
  const layer = store.getLayer(cond.layerId)
  if (!layer) return null

  let lookup: Uint8Array | null = null
  let valueSet: Set<number> | null = null
  if (cond.op === 'in' || cond.op === 'not_in') {
    const vals = cond.values ?? []
    let maxCode = -1
    let allNonNegSmall = true
    for (let i = 0; i < vals.length; i++) {
      const v = vals[i]
      if (!Number.isInteger(v) || v < 0 || v > 65535) {
        allNonNegSmall = false
        break
      }
      if (v > maxCode) maxCode = v
    }
    if (allNonNegSmall && maxCode >= 0) {
      lookup = new Uint8Array(maxCode + 1)
      for (let i = 0; i < vals.length; i++) {
        lookup[vals[i]] = 1
      }
    } else {
      valueSet = new Set(vals)
    }
  }

  return {
    layerId: cond.layerId,
    defaultValue: layer.default_value,
    op: cond.op,
    v0: cond.value,
    v1: cond.valueMax ?? cond.value,
    lookup,
    valueSet,
  }
}

function evalCondition(c: CompiledCondition, val: number): boolean {
  switch (c.op) {
    case 'eq':
      return val === c.v0
    case 'neq':
      return val !== c.v0
    case 'gt':
      return val > c.v0
    case 'gte':
      return val >= c.v0
    case 'lt':
      return val < c.v0
    case 'lte':
      return val <= c.v0
    case 'between':
      return val >= c.v0 && val <= c.v1
    case 'in':
      if (c.lookup) return val >= 0 && val < c.lookup.length && c.lookup[val] === 1
      return c.valueSet ? c.valueSet.has(val) : false
    case 'not_in':
      if (c.lookup) return val < 0 || val >= c.lookup.length || c.lookup[val] === 0
      return c.valueSet ? !c.valueSet.has(val) : true
  }
}

/**
 * Evaluates a compound attribute query directly over in-memory ChunkStore TypedArrays.
 * Uses chunk-aligned iteration and constant-chunk short-circuiting to run in ~5-15 ms on 1M hexes.
 */
export function selectByAttribute(
  store: ChunkStore,
  query: AttributeQuery,
  mask: SelectionMask,
  mode: SelectionMode = 'replace'
): AttributeQueryResult {
  const t0 = performance.now()
  const compiled: CompiledCondition[] = []
  for (let i = 0; i < query.conditions.length; i++) {
    const c = compileCondition(store, query.conditions[i])
    if (c) compiled.push(c)
  }

  const bits = mask.bits
  const cols = store.cols
  const rows = store.rows

  if (compiled.length === 0) {
    if (mode === 'replace') mask.clear()
    return { matchedCount: 0, selectedCount: mask.count, elapsedMs: performance.now() - t0 }
  }

  if (mode === 'replace') {
    bits.fill(0)
  }

  const isAnd = query.combinator === 'AND'
  const isReplace = mode === 'replace'
  const isAdd = mode === 'add'
  const condCount = compiled.length

  const chunkArrays: (DenseArray | undefined)[] = new Array(condCount)
  const activeConds: CompiledCondition[] = []
  const activeArrays: DenseArray[] = []

  let matchedCount = 0

  for (let cy = 0; cy < store.cyCount; cy++) {
    const rowBase = cy * CHUNK_SIZE
    const rowMax = Math.min(CHUNK_SIZE, rows - rowBase)

    for (let cx = 0; cx < store.cxCount; cx++) {
      const colBase = cx * CHUNK_SIZE
      const colMax = Math.min(CHUNK_SIZE, cols - colBase)

      activeConds.length = 0
      activeArrays.length = 0
      let shortCircuit: boolean | null = null

      for (let k = 0; k < condCount; k++) {
        const cond = compiled[k]
        const arr = store.getChunk(cond.layerId, cx, cy)
        chunkArrays[k] = arr
        if (!arr) {
          const constRes = evalCondition(cond, cond.defaultValue)
          if (isAnd && !constRes) {
            shortCircuit = false
            break
          }
          if (!isAnd && constRes) {
            shortCircuit = true
            break
          }
        } else {
          activeConds.push(cond)
          activeArrays.push(arr)
        }
      }

      if (shortCircuit === false) {
        // Entire chunk fails the query; bits already 0 if replace, untouched if add/subtract.
        continue
      }

      if (shortCircuit === true || activeConds.length === 0) {
        // Every hex in this chunk matches (for AND with all const true, or OR with any const true).
        const matchesAll = shortCircuit === true || isAnd
        if (!matchesAll) continue
        matchedCount += rowMax * colMax
        const bitVal = isReplace || isAdd ? 1 : 0
        for (let lr = 0; lr < rowMax; lr++) {
          const dstRow = (rowBase + lr) * cols + colBase
          bits.fill(bitVal, dstRow, dstRow + colMax)
        }
        continue
      }

      const activeLen = activeConds.length
      if (activeLen === 1) {
        // Fast path for single active array in this chunk.
        const c0 = activeConds[0]
        const a0 = activeArrays[0]
        for (let lr = 0; lr < rowMax; lr++) {
          const srcRow = lr << 6
          const dstRow = (rowBase + lr) * cols + colBase
          for (let lc = 0; lc < colMax; lc++) {
            if (evalCondition(c0, a0[srcRow | lc])) {
              matchedCount++
              if (isReplace || isAdd) bits[dstRow + lc] = 1
              else bits[dstRow + lc] = 0
            }
          }
        }
      } else if (isAnd) {
        for (let lr = 0; lr < rowMax; lr++) {
          const srcRow = lr << 6
          const dstRow = (rowBase + lr) * cols + colBase
          for (let lc = 0; lc < colMax; lc++) {
            const localIdx = srcRow | lc
            let ok = true
            for (let k = 0; k < activeLen; k++) {
              if (!evalCondition(activeConds[k], activeArrays[k][localIdx])) {
                ok = false
                break
              }
            }
            if (ok) {
              matchedCount++
              if (isReplace || isAdd) bits[dstRow + lc] = 1
              else bits[dstRow + lc] = 0
            }
          }
        }
      } else {
        for (let lr = 0; lr < rowMax; lr++) {
          const srcRow = lr << 6
          const dstRow = (rowBase + lr) * cols + colBase
          for (let lc = 0; lc < colMax; lc++) {
            const localIdx = srcRow | lc
            let ok = false
            for (let k = 0; k < activeLen; k++) {
              if (evalCondition(activeConds[k], activeArrays[k][localIdx])) {
                ok = true
                break
              }
            }
            if (ok) {
              matchedCount++
              if (isReplace || isAdd) bits[dstRow + lc] = 1
              else bits[dstRow + lc] = 0
            }
          }
        }
      }
    }
  }

  // Recompute final selected count and bounds in a single linear pass over bits.
  let selectedCount = 0
  let minCol = cols
  let maxCol = -1
  let minRow = rows
  let maxRow = -1

  if (isReplace) {
    selectedCount = matchedCount
  }

  if (!isReplace || matchedCount > 0) {
    for (let row = 0; row < rows; row++) {
      const rowOff = row * cols
      for (let col = 0; col < cols; col++) {
        if (bits[rowOff + col] === 1) {
          if (!isReplace) selectedCount++
          if (col < minCol) minCol = col
          if (col > maxCol) maxCol = col
          if (row < minRow) minRow = row
          if (row > maxRow) maxRow = row
        }
      }
    }
  }

  const bounds = maxCol >= minCol ? { minCol, maxCol, minRow, maxRow } : null
  mask.commitDirectMutation(selectedCount, bounds)

  return {
    matchedCount,
    selectedCount,
    elapsedMs: performance.now() - t0,
  }
}

export interface SelectionSummaryStats {
  count: number
  avgElevation: number | null
  minElevation: number | null
  maxElevation: number | null
}

export function computeSelectionStats(
  store: ChunkStore,
  mask: SelectionMask,
  elevationLayerId?: number
): SelectionSummaryStats {
  const count = mask.count
  if (count === 0 || elevationLayerId === undefined) {
    return { count, avgElevation: null, minElevation: null, maxElevation: null }
  }

  const bounds = mask.bounds
  if (!bounds) {
    return { count, avgElevation: null, minElevation: null, maxElevation: null }
  }

  const bits = mask.bits
  const cols = store.cols
  const elevLayer = store.getLayer(elevationLayerId)
  const defaultElev = elevLayer?.default_value ?? 0

  let sum = 0
  let minE = Infinity
  let maxE = -Infinity
  let seen = 0

  const cx0 = bounds.minCol >> 6
  const cx1 = bounds.maxCol >> 6
  const cy0 = bounds.minRow >> 6
  const cy1 = bounds.maxRow >> 6

  for (let cy = cy0; cy <= cy1; cy++) {
    const rowBase = cy * CHUNK_SIZE
    const lr0 = Math.max(0, bounds.minRow - rowBase)
    const lr1 = Math.min(CHUNK_SIZE - 1, Math.min(store.rows - 1, bounds.maxRow) - rowBase)
    for (let cx = cx0; cx <= cx1; cx++) {
      const colBase = cx * CHUNK_SIZE
      const lc0 = Math.max(0, bounds.minCol - colBase)
      const lc1 = Math.min(CHUNK_SIZE - 1, Math.min(cols - 1, bounds.maxCol) - colBase)
      const arr = store.getChunk(elevationLayerId, cx, cy)

      for (let lr = lr0; lr <= lr1; lr++) {
        const rowOff = (rowBase + lr) * cols + colBase
        const srcRow = lr << 6
        for (let lc = lc0; lc <= lc1; lc++) {
          if (bits[rowOff + lc] === 1) {
            const e = arr ? arr[srcRow | lc] : defaultElev
            sum += e
            if (e < minE) minE = e
            if (e > maxE) maxE = e
            seen++
          }
        }
      }
    }
  }

  if (seen === 0) {
    return { count, avgElevation: null, minElevation: null, maxElevation: null }
  }
  return {
    count,
    avgElevation: sum / seen,
    minElevation: minE,
    maxElevation: maxE,
  }
}
