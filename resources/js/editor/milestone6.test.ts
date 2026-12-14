import { describe, expect, it } from 'vite-plus/test'
import type { OffsetLayout } from '../types/map'
import {
  axialNeighbor,
  axialToWorld,
  canonicalEdge,
  canonicalVertex,
  edgeBetweenAxial,
  edgeIncidentHexes,
  edgeWorldEndpoints,
  hexOffsetToWorld,
  pickNearestEdge,
  pickNearestVertex,
  vertexIncidentHexes,
  vertexWorldPosition,
  worldToHexOffset,
} from './hexMath'

const LAYOUTS: OffsetLayout[] = ['odd-q', 'even-q', 'odd-r', 'even-r']

describe('hexMath Milestone 6 canonical edges & vertices', () => {
  it('canonicalizes every shared edge identically from both adjacent hexes', () => {
    for (let dir = 0; dir < 6; dir++) {
      const a = { q: 5, r: 4 }
      const b = axialNeighbor(a.q, a.r, dir)
      const opp = (dir + 3) % 6

      const fromA = canonicalEdge(a.q, a.r, dir)
      const fromB = canonicalEdge(b.q, b.r, opp)
      const between = edgeBetweenAxial(a, b)

      expect(fromA).toEqual(fromB)
      expect(between).toEqual(fromA)
      expect(fromA.dir).toBeGreaterThanOrEqual(0)
      expect(fromA.dir).toBeLessThanOrEqual(2)

      const [h0, h1] = edgeIncidentHexes(fromA)
      const pair = [
        `${h0.q},${h0.r}`,
        `${h1.q},${h1.r}`,
      ].sort()
      expect(pair).toEqual([`${a.q},${a.r}`, `${b.q},${b.r}`].sort())
    }
  })

  it('produces identical world endpoints from both sides of a shared edge across all layouts', () => {
    for (const layout of LAYOUTS) {
      for (let dir = 0; dir < 6; dir++) {
        const a = { q: 4, r: 3 }
        const b = axialNeighbor(a.q, a.r, dir)
        const opp = (dir + 3) % 6

        const [a0, a1] = edgeWorldEndpoints(a.q, a.r, dir, layout)
        const [b0, b1] = edgeWorldEndpoints(b.q, b.r, opp, layout)

        // Endpoints match (possibly in reversed order).
        const sameOrder =
          Math.hypot(a0.x - b0.x, a0.y - b0.y) < 1e-6 &&
          Math.hypot(a1.x - b1.x, a1.y - b1.y) < 1e-6
        const revOrder =
          Math.hypot(a0.x - b1.x, a0.y - b1.y) < 1e-6 &&
          Math.hypot(a1.x - b0.x, a1.y - b0.y) < 1e-6
        expect(sameOrder || revOrder).toBe(true)
      }
    }
  })

  it('canonicalizes every vertex identically from all three incident hexes and matches centroid', () => {
    for (const layout of LAYOUTS) {
      const h = { q: 5, r: 5 }
      for (let c = 0; c < 6; c++) {
        const cv = canonicalVertex(h.q, h.r, c)
        expect(cv.corner === 0 || cv.corner === 1).toBe(true)

        const pos = vertexWorldPosition(cv.q, cv.r, cv.corner, layout)
        const [i0, i1, i2] = vertexIncidentHexes(cv)
        const p0 = axialToWorld(i0.q, i0.r, layout)
        const p1 = axialToWorld(i1.q, i1.r, layout)
        const p2 = axialToWorld(i2.q, i2.r, layout)

        // World position of a planar vertex is the exact centroid of its 3 incident hexes.
        const cx = (p0.x + p1.x + p2.x) / 3
        const cy = (p0.y + p1.y + p2.y) / 3
        expect(Math.hypot(pos.x - cx, pos.y - cy)).toBeLessThan(1e-6)
      }
    }
  })

  it('picks nearest canonical edge and vertex accurately', () => {
    const layout: OffsetLayout = 'odd-q'
    const [a, b] = edgeWorldEndpoints(5, 4, 0, layout)
    const midX = (a.x + b.x) / 2
    const midY = (a.y + b.y) / 2

    const pickedEdge = pickNearestEdge(midX, midY, layout, 20, 20)
    expect(pickedEdge).not.toBeNull()
    expect(pickedEdge!.q).toBe(5)
    expect(pickedEdge!.r).toBe(4)
    expect(pickedEdge!.dir).toBe(0)
    expect(pickedEdge!.distance).toBeLessThan(1e-5)

    const cv = canonicalVertex(5, 4, 0)
    const vPos = vertexWorldPosition(cv.q, cv.r, cv.corner, layout)
    const pickedVertex = pickNearestVertex(vPos.x - 0.01, vPos.y - 0.01, layout, 20, 20)
    expect(pickedVertex).not.toBeNull()
    expect(pickedVertex!.q).toBe(cv.q)
    expect(pickedVertex!.r).toBe(cv.r)
    expect(pickedVertex!.corner).toBe(cv.corner)
  })

  it('round-trips worldToHexOffset and hexOffsetToWorld', () => {
    const layout: OffsetLayout = 'odd-q'
    const pt = hexOffsetToWorld(4, 3, 0.25, -0.35, layout)
    const off = worldToHexOffset(pt.x, pt.y, 4, 5, layout) // odd-q: q=4, r=3 -> col=4, row=3+2=5
    expect(off.offset_x).toBeCloseTo(0.25, 6)
    expect(off.offset_y).toBeCloseTo(-0.35, 6)
  })
})
