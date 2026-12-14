import type { OffsetLayout, Orientation } from '../types/map'

export const SQRT3 = Math.sqrt(3)
export const CHUNK_SIZE = 64
export const CHUNK_AREA = CHUNK_SIZE * CHUNK_SIZE

export interface AxialCoord {
  q: number
  r: number
}

export interface OffsetCoord {
  col: number
  row: number
}

export interface WorldPoint {
  x: number
  y: number
}

export interface WorldBounds {
  minX: number
  minY: number
  maxX: number
  maxY: number
  width: number
  height: number
}

// Precomputed unit-radius corner offsets for flat-top and pointy-top hexes.
export const FLAT_CORNERS: readonly [number, number][] = Array.from({ length: 6 }, (_, i) => {
  const rad = (Math.PI / 3) * i
  return [Math.cos(rad), Math.sin(rad)] as const
})

export const POINTY_CORNERS: readonly [number, number][] = Array.from({ length: 6 }, (_, i) => {
  const rad = (Math.PI / 3) * i + Math.PI / 6
  return [Math.cos(rad), Math.sin(rad)] as const
})

export function offsetToAxial(col: number, row: number, layout: OffsetLayout): AxialCoord {
  switch (layout) {
    case 'odd-q':
      return { q: col, r: row - ((col - (col & 1)) >> 1) }
    case 'even-q':
      return { q: col, r: row - ((col + (col & 1)) >> 1) }
    case 'odd-r':
      return { q: col - ((row - (row & 1)) >> 1), r: row }
    case 'even-r':
      return { q: col - ((row + (row & 1)) >> 1), r: row }
  }
}

export function axialToOffset(q: number, r: number, layout: OffsetLayout): OffsetCoord {
  switch (layout) {
    case 'odd-q':
      return { col: q, row: r + ((q - (q & 1)) >> 1) }
    case 'even-q':
      return { col: q, row: r + ((q + (q & 1)) >> 1) }
    case 'odd-r':
      return { col: q + ((r - (r & 1)) >> 1), row: r }
    case 'even-r':
      return { col: q + ((r + (r & 1)) >> 1), row: r }
  }
}

// Unit-radius (size = 1) world coordinates for a hex center.
export function offsetToWorld(col: number, row: number, layout: OffsetLayout): WorldPoint {
  switch (layout) {
    case 'odd-q':
      return { x: 1.5 * col, y: SQRT3 * (row + 0.5 * (col & 1)) }
    case 'even-q':
      return { x: 1.5 * col, y: SQRT3 * (row + 0.5 * ((col + 1) & 1)) }
    case 'odd-r':
      return { x: SQRT3 * (col + 0.5 * (row & 1)), y: 1.5 * row }
    case 'even-r':
      return { x: SQRT3 * (col + 0.5 * ((row + 1) & 1)), y: 1.5 * row }
  }
}

export function cubeRound(fq: number, fr: number): AxialCoord {
  const fs = -fq - fr
  let q = Math.round(fq)
  let r = Math.round(fr)
  const s = Math.round(fs)

  const qDiff = Math.abs(q - fq)
  const rDiff = Math.abs(r - fr)
  const sDiff = Math.abs(s - fs)

  if (qDiff > rDiff && qDiff > sDiff) {
    q = -r - s
  } else if (rDiff > sDiff) {
    r = -q - s
  }
  return { q, r }
}

// Converts unit-radius world coordinates back to the exact containing offset hex.
export function worldToOffset(wx: number, wy: number, layout: OffsetLayout): OffsetCoord {
  const isFlat = layout === 'odd-q' || layout === 'even-q'
  if (isFlat) {
    // Adjust even-q vertical shift so axial math aligns with offsetToWorld.
    const yAdj = layout === 'even-q' ? wy - SQRT3 * 0.5 : wy
    const fq = (2 / 3) * wx
    const fr = (-1 / 3) * wx + (SQRT3 / 3) * yAdj
    const axial = cubeRound(fq, fr)
    return axialToOffset(axial.q, axial.r, layout)
  }

  const xAdj = layout === 'even-r' ? wx - SQRT3 * 0.5 : wx
  const fq = (SQRT3 / 3) * xAdj - (1 / 3) * wy
  const fr = (2 / 3) * wy
  const axial = cubeRound(fq, fr)
  return axialToOffset(axial.q, axial.r, layout)
}

export function mapWorldBounds(cols: number, rows: number, orientation: Orientation): WorldBounds {
  if (orientation === 'flat') {
    const minX = -1
    const minY = -SQRT3 / 2
    const maxX = 1.5 * (cols - 1) + 1
    const maxY = SQRT3 * (rows - 0.5) + SQRT3 / 2
    return { minX, minY, maxX, maxY, width: maxX - minX, height: maxY - minY }
  }

  const minX = -SQRT3 / 2
  const minY = -1
  const maxX = SQRT3 * (cols - 0.5) + SQRT3 / 2
  const maxY = 1.5 * (rows - 1) + 1
  return { minX, minY, maxX, maxY, width: maxX - minX, height: maxY - minY }
}

export function visibleOffsetRange(
  worldMinX: number,
  worldMinY: number,
  worldMaxX: number,
  worldMaxY: number,
  cols: number,
  rows: number,
  orientation: Orientation
): { col0: number; col1: number; row0: number; row1: number } {
  if (orientation === 'flat') {
    const col0 = Math.max(0, Math.floor((worldMinX - 1) / 1.5) - 1)
    const col1 = Math.min(cols - 1, Math.ceil((worldMaxX + 1) / 1.5) + 1)
    const row0 = Math.max(0, Math.floor((worldMinY - SQRT3) / SQRT3) - 1)
    const row1 = Math.min(rows - 1, Math.ceil((worldMaxY + SQRT3) / SQRT3) + 1)
    return { col0, col1, row0, row1 }
  }

  const col0 = Math.max(0, Math.floor((worldMinX - SQRT3) / SQRT3) - 1)
  const col1 = Math.min(cols - 1, Math.ceil((worldMaxX + SQRT3) / SQRT3) + 1)
  const row0 = Math.max(0, Math.floor((worldMinY - 1) / 1.5) - 1)
  const row1 = Math.min(rows - 1, Math.ceil((worldMaxY + 1) / 1.5) + 1)
  return { col0, col1, row0, row1 }
}

export function chunkKey(cx: number, cy: number): number {
  return cy * 65536 + cx
}

export function decodeChunkKey(key: number): { cx: number; cy: number } {
  const cy = Math.floor(key / 65536)
  const cx = key - cy * 65536
  return { cx, cy }
}

export function axialDistance(a: AxialCoord, b: AxialCoord): number {
  const dq = a.q - b.q
  const dr = a.r - b.r
  return (Math.abs(dq) + Math.abs(dq + dr) + Math.abs(dr)) / 2
}

/**
 * Interpolates a continuous axial hex line from a to b (inclusive) using cube rounding,
 * ensuring fast brush/pencil drags never skip hexes between pointer events.
 */
export function hexLine(a: AxialCoord, b: AxialCoord): AxialCoord[] {
  const n = axialDistance(a, b)
  if (n === 0) return [a]
  const out: AxialCoord[] = []
  const invN = 1 / n
  for (let i = 0; i <= n; i++) {
    const t = i * invN
    // Tiny nudge avoids exact half-way ambiguity on hex edges.
    const fq = a.q + (b.q - a.q) * t + 1e-6
    const fr = a.r + (b.r - a.r) * t + 1e-6
    out.push(cubeRound(fq, fr))
  }
  return out
}

/**
 * Returns all valid map hexes within cube distance <= radius of (centerCol, centerRow),
 * respecting map dimensions and optional X/Y wrapping.
 * radius = 0 yields the single center hex; radius = 1 yields 7 hexes; radius = 2 yields 19, etc.
 */
export function hexDisk(
  centerCol: number,
  centerRow: number,
  radius: number,
  cols: number,
  rows: number,
  layout: OffsetLayout,
  wrapX: boolean,
  wrapY: boolean
): OffsetCoord[] {
  if (radius <= 0) {
    if (centerCol < 0 || centerCol >= cols || centerRow < 0 || centerRow >= rows) {
      return []
    }
    return [{ col: centerCol, row: centerRow }]
  }

  const center = offsetToAxial(centerCol, centerRow, layout)
  const out: OffsetCoord[] = []

  for (let dq = -radius; dq <= radius; dq++) {
    const drMin = Math.max(-radius, -dq - radius)
    const drMax = Math.min(radius, -dq + radius)
    for (let dr = drMin; dr <= drMax; dr++) {
      let { col, row } = axialToOffset(center.q + dq, center.r + dr, layout)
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
      out.push({ col, row })
    }
  }
  return out
}

const AXIAL_DIRS: readonly [number, number][] = [
  [1, 0],
  [1, -1],
  [0, -1],
  [-1, 0],
  [-1, 1],
  [0, 1],
]

/**
 * Returns the valid offset neighbors (up to 6) of (col, row), respecting map bounds and X/Y wrapping.
 */
export function hexNeighbors(
  col: number,
  row: number,
  cols: number,
  rows: number,
  layout: OffsetLayout,
  wrapX: boolean,
  wrapY: boolean
): OffsetCoord[] {
  const { q, r } = offsetToAxial(col, row, layout)
  const out: OffsetCoord[] = []
  for (let i = 0; i < 6; i++) {
    let { col: nc, row: nr } = axialToOffset(q + AXIAL_DIRS[i][0], r + AXIAL_DIRS[i][1], layout)
    if (wrapX) {
      nc = ((nc % cols) + cols) % cols
    } else if (nc < 0 || nc >= cols) {
      continue
    }
    if (wrapY) {
      nr = ((nr % rows) + rows) % rows
    } else if (nr < 0 || nr >= rows) {
      continue
    }
    out.push({ col: nc, row: nr })
  }
  return out
}

/**
 * Returns all map hexes inside the offset bounding rectangle between (aCol, aRow) and (bCol, bRow).
 */
export function hexRect(
  aCol: number,
  aRow: number,
  bCol: number,
  bRow: number,
  cols: number,
  rows: number,
  outlineOnly = false
): OffsetCoord[] {
  const minCol = Math.max(0, Math.min(aCol, bCol))
  const maxCol = Math.min(cols - 1, Math.max(aCol, bCol))
  const minRow = Math.max(0, Math.min(aRow, bRow))
  const maxRow = Math.min(rows - 1, Math.max(aRow, bRow))
  if (minCol > maxCol || minRow > maxRow) return []

  const out: OffsetCoord[] = []
  for (let row = minRow; row <= maxRow; row++) {
    for (let col = minCol; col <= maxCol; col++) {
      if (outlineOnly && row > minRow && row < maxRow && col > minCol && col < maxCol) {
        continue
      }
      out.push({ col, row })
    }
  }
  return out
}

/**
 * Ray-casting point-in-polygon test in 2D world space.
 */
export function pointInPolygon(x: number, y: number, polygon: readonly WorldPoint[]): boolean {
  const n = polygon.length
  if (n < 3) return false
  let inside = false
  for (let i = 0, j = n - 1; i < n; j = i++) {
    const xi = polygon[i].x
    const yi = polygon[i].y
    const xj = polygon[j].x
    const yj = polygon[j].y
    if (yi > y !== yj > y && x < ((xj - xi) * (y - yi)) / (yj - yi) + xi) {
      inside = !inside
    }
  }
  return inside
}
