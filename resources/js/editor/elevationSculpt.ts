import type { LayerPayload, OffsetLayout } from '../types/map'
import type { ChunkStore } from './chunkStore'
import {
  chunkKey,
  hexDisk,
  hexNeighbors,
  offsetToAxial,
  type OffsetCoord,
} from './hexMath'
import { StrokeDiffBuilder, type TouchedChunk } from './history'
import type { EditResult } from './operations'
import type { SelectionMask } from './selection'

export type SculptMode = 'raise' | 'lower' | 'smooth' | 'noise' | 'flatten' | 'ridge' | 'valley'
export type SculptFalloff = 'smooth' | 'linear' | 'flat'

export interface SculptBrushOptions {
  mode: 'raise' | 'lower' | 'smooth' | 'noise' | 'flatten'
  radius: number
  strength: number // meters for raise/lower/noise, blend strength for smooth/flatten
  falloff: SculptFalloff
  targetElevation?: number
  layout: OffsetLayout
  wrapX: boolean
  wrapY: boolean
  mask?: SelectionMask | null
  autoLock?: boolean
  respectLocks?: boolean
  strokeSeed?: number
}

export interface SculptPathOptions {
  mode: 'ridge' | 'valley'
  width: number // hex radius
  amplitude: number // peak height or valley depth in meters
  roughness?: number // 0..1
  profile?: 'v' | 'u'
  wrapX: boolean
  mask?: SelectionMask | null
  autoLock?: boolean
  respectLocks?: boolean
  seed?: number
}

function falloffWeight(dist: number, radius: number, falloff: SculptFalloff): number {
  if (radius <= 0) return 1
  const t = Math.max(0, Math.min(1, dist / (radius + 0.5)))
  if (falloff === 'flat') return 1
  if (falloff === 'linear') return 1 - t
  // Smooth cubic/cosine bell
  return 0.5 * (1 + Math.cos(Math.PI * t))
}

function hashNoise(col: number, row: number, seed: number): number {
  let h = (col * 374761393 + row * 668265263 + seed * 1442695041) | 0
  h = Math.imul(h ^ (h >>> 13), 1274126177)
  h = h ^ (h >>> 16)
  return ((h >>> 0) / 4294967295) * 2 - 1 // [-1, 1]
}

/**
 * Applies a single interactive sculpting brush stamp onto `elevationLayer`,
 * recording before/after values into `builder` for diff-based undo/redo.
 */
export function applySculptBrushStamp(
  store: ChunkStore,
  elevationLayer: LayerPayload,
  centerCol: number,
  centerRow: number,
  opts: SculptBrushOptions,
  builder: StrokeDiffBuilder
): TouchedChunk[] {
  const cols = store.cols
  const rows = store.rows
  const disk = hexDisk(centerCol, centerRow, opts.radius, cols, rows, opts.layout, opts.wrapX, opts.wrapY)
  if (disk.length === 0) return []

  const centerAxial = offsetToAxial(centerCol, centerRow, opts.layout)
  const constrain = Boolean(opts.mask && !opts.mask.isEmpty())
  const seed = opts.strokeSeed ?? 1337

  // Snapshot current elevations for 'smooth' so neighbor reads are synchronous within the stamp.
  const nextValues = new Float32Array(disk.length)
  const applyFlags = new Uint8Array(disk.length)

  for (let i = 0; i < disk.length; i++) {
    const { col, row } = disk[i]
    if (constrain && !opts.mask!.has(col, row)) continue
    if (opts.respectLocks && store.isHexLocked(elevationLayer.id, col, row)) continue

    const a = offsetToAxial(col, row, opts.layout)
    const dq = a.q - centerAxial.q
    const dr = a.r - centerAxial.r
    const dist = (Math.abs(dq) + Math.abs(dr) + Math.abs(dq + dr)) * 0.5
    const w = falloffWeight(dist, opts.radius, opts.falloff)
    if (w <= 0.001) continue

    const cur = store.getValue(elevationLayer.id, col, row)
    let next = cur

    switch (opts.mode) {
      case 'raise':
        next = Math.round(cur + opts.strength * w)
        break
      case 'lower':
        next = Math.round(cur - opts.strength * w)
        break
      case 'noise':
        next = Math.round(cur + hashNoise(col, row, seed) * opts.strength * w)
        break
      case 'flatten': {
        const target = opts.targetElevation ?? cur
        const blend = Math.min(1, (opts.strength / 250) * w)
        next = Math.round(cur + (target - cur) * blend)
        break
      }
      case 'smooth': {
        const neighbors = hexNeighbors(col, row, cols, rows, opts.layout, opts.wrapX, opts.wrapY)
        let sum = cur * 2
        let weight = 2
        for (let k = 0; k < neighbors.length; k++) {
          sum += store.getValue(elevationLayer.id, neighbors[k].col, neighbors[k].row)
          weight += 1
        }
        const avg = sum / weight
        const blend = Math.min(1, Math.max(0.15, (opts.strength / 250) * w))
        next = Math.round(cur + (avg - cur) * blend)
        break
      }
    }

    if (next !== cur) {
      nextValues[i] = next
      applyFlags[i] = 1
    }
  }

  const touched: TouchedChunk[] = []
  const seen = new Set<number>()
  for (let i = 0; i < disk.length; i++) {
    if (applyFlags[i] !== 1) continue
    const { col, row } = disk[i]
    const before = store.getValue(elevationLayer.id, col, row)
    const after = nextValues[i]
    const ch = store.setValue(elevationLayer.id, col, row, after)
    if (ch) {
      builder.record(col, row, before, after)
      if (opts.autoLock) {
        store.setHexLocked(elevationLayer.id, col, row, true)
      }
      const k = chunkKey(ch.cx, ch.cy)
      if (!seen.has(k)) {
        seen.add(k)
        touched.push({ layerId: elevationLayer.id, cx: ch.cx, cy: ch.cy })
      }
    }
  }

  return touched
}

function distPointToSegment(px: number, py: number, ax: number, ay: number, bx: number, by: number): number {
  const vx = bx - ax
  const vy = by - ay
  const wx = px - ax
  const wy = py - ay
  const lenSq = vx * vx + vy * vy
  if (lenSq <= 1e-9) return Math.hypot(px - ax, py - ay)
  let t = (wx * vx + wy * vy) / lenSq
  if (t < 0) t = 0
  else if (t > 1) t = 1
  return Math.hypot(px - (ax + t * vx), py - (ay + t * vy))
}

/**
 * Sculpts a mountain range ('ridge') or carves a valley ('valley') along the segment
 * between `start` and `end`, returning an undoable EditResult.
 */
export function sculptAlongPath(
  store: ChunkStore,
  elevationLayer: LayerPayload,
  start: OffsetCoord,
  end: OffsetCoord,
  opts: SculptPathOptions
): EditResult {
  const t0 = performance.now()
  const cols = store.cols
  const rows = store.rows
  const width = Math.max(1, opts.width)
  const pad = Math.ceil(width * 2.2)
  const roughness = opts.roughness ?? 0.35
  const seed = opts.seed ?? 7331
  const constrain = Boolean(opts.mask && !opts.mask.isEmpty())

  const minRow = Math.max(0, Math.min(start.row, end.row) - pad)
  const maxRow = Math.min(rows - 1, Math.max(start.row, end.row) + pad)
  const minCol = opts.wrapX ? 0 : Math.max(0, Math.min(start.col, end.col) - pad)
  const maxCol = opts.wrapX ? cols - 1 : Math.min(cols - 1, Math.max(start.col, end.col) + pad)

  const builder = new StrokeDiffBuilder(elevationLayer.id, elevationLayer.storage_type, cols)
  const touched: TouchedChunk[] = []
  const seen = new Set<number>()

  for (let row = minRow; row <= maxRow; row++) {
    for (let col = minCol; col <= maxCol; col++) {
      if (constrain && !opts.mask!.has(col, row)) continue
      if (opts.respectLocks && store.isHexLocked(elevationLayer.id, col, row)) continue

      let d = distPointToSegment(col, row, start.col, start.row, end.col, end.row)
      if (opts.wrapX && cols > 0) {
        const dL = distPointToSegment(col - cols, row, start.col, start.row, end.col, end.row)
        const dR = distPointToSegment(col + cols, row, start.col, start.row, end.col, end.row)
        if (dL < d) d = dL
        if (dR < d) d = dR
      }
      if (d >= width * 2.0) continue

      const jitter = hashNoise(col, row, seed) * roughness
      const effDist = Math.max(0, d + jitter * width * 0.25)
      let delta = 0

      if (opts.mode === 'ridge') {
        const u = effDist / width
        if (u >= 1.5) continue
        const falloff = Math.exp(-u * u * 1.85)
        const peakMod = Math.max(0.3, 1 + jitter * 0.4)
        delta = opts.amplitude * falloff * peakMod
      } else {
        const u = effDist / width
        if (u >= 1.0) continue
        const profile = opts.profile === 'u' ? 1 - u * u * u : 1 - u
        delta = -opts.amplitude * profile * (1 + jitter * 0.15)
      }

      if (Math.abs(delta) < 1) continue
      const before = store.getValue(elevationLayer.id, col, row)
      const after = Math.round(before + delta)
      if (after === before) continue

      const ch = store.setValue(elevationLayer.id, col, row, after)
      if (ch) {
        builder.record(col, row, before, after)
        if (opts.autoLock) {
          store.setHexLocked(elevationLayer.id, col, row, true)
        }
        const k = chunkKey(ch.cx, ch.cy)
        if (!seen.has(k)) {
          seen.add(k)
          touched.push({ layerId: elevationLayer.id, cx: ch.cx, cy: ch.cy })
        }
      }
    }
  }

  const label = opts.mode === 'ridge' ? 'Sculpt Mountain Range' : 'Carve Valley'
  const command = builder.build(label)
  return {
    command,
    touchedChunks: touched,
    changedCount: command ? command.diffs[0].indices.length : 0,
    elapsedMs: performance.now() - t0,
  }
}
