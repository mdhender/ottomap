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

export interface CanonicalEdge {
  q: number
  r: number
  dir: number // 0, 1, or 2
}

export interface CanonicalVertex {
  q: number
  r: number
  corner: number // 0 or 1 (matches hexg wire slot: local corner 4 or 5)
}

export interface EdgePick extends CanonicalEdge {
  a: WorldPoint
  b: WorldPoint
  distance: number
}

export interface VertexPick extends CanonicalVertex {
  pos: WorldPoint
  distance: number
}

function compareAxial(a: AxialCoord, b: AxialCoord): number {
  if (a.r !== b.r) return a.r < b.r ? -1 : 1
  if (a.q !== b.q) return a.q < b.q ? -1 : 1
  return 0
}

export function axialNeighbor(q: number, r: number, dir: number): AxialCoord {
  const d = ((dir % 6) + 6) % 6
  return { q: q + AXIAL_DIRS[d][0], r: r + AXIAL_DIRS[d][1] }
}

/**
 * Canonicalizes any hex edge (q, r, dir 0..5) to its unique canonical owner with dir in 0..2.
 * Matches github.com/maloquacious/hexg's Hex.Edge(dir) exactly.
 */
export function canonicalEdge(q: number, r: number, dir: number): CanonicalEdge {
  const d = ((dir % 6) + 6) % 6
  if (d >= 3) {
    const n = axialNeighbor(q, r, d)
    return { q: n.q, r: n.r, dir: d - 3 }
  }
  return { q, r, dir: d }
}

export function edgeBetweenAxial(a: AxialCoord, b: AxialCoord): CanonicalEdge | null {
  const dq = b.q - a.q
  const dr = b.r - a.r
  for (let d = 0; d < 6; d++) {
    if (AXIAL_DIRS[d][0] === dq && AXIAL_DIRS[d][1] === dr) {
      return canonicalEdge(a.q, a.r, d)
    }
  }
  return null
}

/**
 * Returns the 2 axial hexes incident to a canonical edge (owner and neighbor across dir).
 */
export function edgeIncidentHexes(edge: CanonicalEdge): [AxialCoord, AxialCoord] {
  return [
    { q: edge.q, r: edge.r },
    axialNeighbor(edge.q, edge.r, edge.dir),
  ]
}

// Maps direction 0..5 to the pair of corner indices in FLAT_CORNERS / POINTY_CORNERS.
const FLAT_DIR_CORNERS: readonly [number, number][] = [
  [0, 1], // dir 0 (+1, 0): SE
  [5, 0], // dir 1 (+1, -1): NE
  [4, 5], // dir 2 (0, -1): N
  [3, 4], // dir 3 (-1, 0): NW
  [2, 3], // dir 4 (-1, +1): SW
  [1, 2], // dir 5 (0, +1): S
]

const POINTY_DIR_CORNERS: readonly [number, number][] = [
  [5, 0], // dir 0 (+1, 0): E
  [4, 5], // dir 1 (+1, -1): NE
  [3, 4], // dir 2 (0, -1): NW
  [2, 3], // dir 3 (-1, 0): W
  [1, 2], // dir 4 (-1, +1): SW
  [0, 1], // dir 5 (0, +1): SE
]

export function axialToWorld(q: number, r: number, layout: OffsetLayout): WorldPoint {
  const { col, row } = axialToOffset(q, r, layout)
  return offsetToWorld(col, row, layout)
}

/**
 * Returns the world-space endpoints [a, b] of edge (q, r, dir) for the given offset layout.
 */
export function edgeWorldEndpoints(
  q: number,
  r: number,
  dir: number,
  layout: OffsetLayout
): [WorldPoint, WorldPoint] {
  const center = axialToWorld(q, r, layout)
  const isFlat = layout === 'odd-q' || layout === 'even-q'
  const corners = isFlat ? FLAT_CORNERS : POINTY_CORNERS
  const d = ((dir % 6) + 6) % 6
  const [c0, c1] = isFlat ? FLAT_DIR_CORNERS[d] : POINTY_DIR_CORNERS[d]
  return [
    { x: center.x + corners[c0][0], y: center.y + corners[c0][1] },
    { x: center.x + corners[c1][0], y: center.y + corners[c1][1] },
  ]
}

/**
 * Canonicalizes the vertex shared by (q, r), neighbor(localCorner), and neighbor(localCorner + 1)
 * into canonical (q, r, slot 0..1) matching github.com/maloquacious/hexg's Hex.Vertex.
 */
export function canonicalVertex(q: number, r: number, localCorner: number): CanonicalVertex {
  const c = ((localCorner % 6) + 6) % 6
  const h0: AxialCoord = { q, r }
  const h1 = axialNeighbor(q, r, c)
  const h2 = axialNeighbor(q, r, (c + 1) % 6)
  const hexes = [h0, h1, h2]
  let owner = h0
  for (let i = 1; i < 3; i++) {
    if (compareAxial(hexes[i], owner) < 0) {
      owner = hexes[i]
    }
  }
  const n0 = axialNeighbor(owner.q, owner.r, 0)
  const hasN0 = hexes.some((h) => h.q === n0.q && h.r === n0.r)
  return { q: owner.q, r: owner.r, corner: hasN0 ? 1 : 0 }
}

/**
 * Returns the 3 axial hexes incident to a canonical vertex (slot 0 = local corner 4, slot 1 = local corner 5).
 */
export function vertexIncidentHexes(v: CanonicalVertex): [AxialCoord, AxialCoord, AxialCoord] {
  const localCorner = v.corner + 4
  return [
    { q: v.q, r: v.r },
    axialNeighbor(v.q, v.r, localCorner),
    axialNeighbor(v.q, v.r, (localCorner + 1) % 6),
  ]
}

/**
 * Returns the world-space position of canonical vertex (q, r, slot 0..1).
 */
export function vertexWorldPosition(
  q: number,
  r: number,
  cornerSlot: number,
  layout: OffsetLayout
): WorldPoint {
  const center = axialToWorld(q, r, layout)
  const isFlat = layout === 'odd-q' || layout === 'even-q'
  const corners = isFlat ? FLAT_CORNERS : POINTY_CORNERS
  // Slot 0 = local corner 4 (between dir 4 & dir 5); Slot 1 = local corner 5 (between dir 5 & dir 0).
  const cornerIdx = isFlat ? (cornerSlot === 0 ? 2 : 1) : cornerSlot === 0 ? 1 : 0
  return {
    x: center.x + corners[cornerIdx][0],
    y: center.y + corners[cornerIdx][1],
  }
}

function distToSegment(px: number, py: number, ax: number, ay: number, bx: number, by: number): number {
  const dx = bx - ax
  const dy = by - ay
  const lenSq = dx * dx + dy * dy
  if (lenSq === 0) return Math.hypot(px - ax, py - ay)
  const t = Math.max(0, Math.min(1, ((px - ax) * dx + (py - ay) * dy) / lenSq))
  return Math.hypot(px - (ax + t * dx), py - (ay + t * dy))
}

/**
 * Picks the canonical edge nearest to world coordinate (wx, wy).
 */
export function pickNearestEdge(
  wx: number,
  wy: number,
  layout: OffsetLayout,
  cols: number,
  rows: number
): EdgePick | null {
  const { col, row } = worldToOffset(wx, wy, layout)
  if (col < 0 || col >= cols || row < 0 || row >= rows) return null
  const { q, r } = offsetToAxial(col, row, layout)

  let best: EdgePick | null = null
  for (let d = 0; d < 6; d++) {
    const [a, b] = edgeWorldEndpoints(q, r, d, layout)
    const dist = distToSegment(wx, wy, a.x, a.y, b.x, b.y)
    if (!best || dist < best.distance) {
      const ce = canonicalEdge(q, r, d)
      const [ca, cb] = edgeWorldEndpoints(ce.q, ce.r, ce.dir, layout)
      best = { q: ce.q, r: ce.r, dir: ce.dir, a: ca, b: cb, distance: dist }
    }
  }
  return best
}

/**
 * Picks the canonical vertex nearest to world coordinate (wx, wy).
 */
export function pickNearestVertex(
  wx: number,
  wy: number,
  layout: OffsetLayout,
  cols: number,
  rows: number
): VertexPick | null {
  const { col, row } = worldToOffset(wx, wy, layout)
  if (col < 0 || col >= cols || row < 0 || row >= rows) return null
  const { q, r } = offsetToAxial(col, row, layout)

  let best: VertexPick | null = null
  for (let c = 0; c < 6; c++) {
    const cv = canonicalVertex(q, r, c)
    const pos = vertexWorldPosition(cv.q, cv.r, cv.corner, layout)
    const dist = Math.hypot(wx - pos.x, wy - pos.y)
    if (!best || dist < best.distance) {
      best = { q: cv.q, r: cv.r, corner: cv.corner, pos, distance: dist }
    }
  }
  return best
}

/**
 * Converts a world point inside hex (col, row) to normalized [-1, 1] offsets within the hex.
 */
export function worldToHexOffset(
  wx: number,
  wy: number,
  col: number,
  row: number,
  layout: OffsetLayout
): { offset_x: number; offset_y: number } {
  const center = offsetToWorld(col, row, layout)
  return {
    offset_x: Math.max(-1, Math.min(1, wx - center.x)),
    offset_y: Math.max(-1, Math.min(1, wy - center.y)),
  }
}

/**
 * Converts axial (q, r) + normalized [-1, 1] offsets to world coordinates.
 */
export function hexOffsetToWorld(
  q: number,
  r: number,
  offsetX: number,
  offsetY: number,
  layout: OffsetLayout
): WorldPoint {
  const center = axialToWorld(q, r, layout)
  return { x: center.x + offsetX, y: center.y + offsetY }
}
