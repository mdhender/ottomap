import { describe, expect, it } from 'vite-plus/test'
import type { LayerPayload } from '../types/map'
import { ChunkStore } from './chunkStore'
import { hexNeighbors, hexRect, offsetToWorld, pointInPolygon } from './hexMath'
import { HistoryStack, StrokeDiffBuilder } from './history'
import { copyFromSelection, fillSelection, floodFill, paintHexList, pasteClipboard } from './operations'
import { SelectionMask, computeSelectionStats, selectByAttribute } from './selection'

function makeLayer(overrides: Partial<LayerPayload> & { id: number; slug: string }): LayerPayload {
  return {
    name: overrides.slug,
    kind: 'data',
    storage_type: 'uint16',
    unit: '',
    scale_factor: 1,
    default_value: 0,
    derived_from_json: '',
    is_locked: false,
    sort_order: overrides.id,
    categories: [],
    ...overrides,
  }
}

describe('hexMath Milestone 5 helpers', () => {
  it('computes 6 neighbors and respects wrap_x', () => {
    const clamped = hexNeighbors(0, 0, 10, 10, 'odd-q', false, false)
    expect(clamped.length).toBeLessThan(6)
    expect(clamped.every((h) => h.col >= 0 && h.col < 10 && h.row >= 0 && h.row < 10)).toBe(true)

    const wrapped = hexNeighbors(0, 5, 10, 10, 'odd-q', true, false)
    expect(wrapped.length).toBe(6)
    expect(wrapped.some((h) => h.col === 9)).toBe(true)
  })

  it('generates filled and outline rectangles', () => {
    const filled = hexRect(2, 2, 4, 4, 10, 10, false)
    expect(filled.length).toBe(9)

    const outline = hexRect(2, 2, 4, 4, 10, 10, true)
    expect(outline.length).toBe(8)
    expect(outline.some((h) => h.col === 3 && h.row === 3)).toBe(false)
  })

  it('tests point-in-polygon accurately', () => {
    const square = [
      { x: 0, y: 0 },
      { x: 10, y: 0 },
      { x: 10, y: 10 },
      { x: 0, y: 10 },
    ]
    expect(pointInPolygon(5, 5, square)).toBe(true)
    expect(pointInPolygon(15, 5, square)).toBe(false)
  })
})

describe('HistoryStack & StrokeDiffBuilder', () => {
  it('compacts duplicate stroke touches, drops no-ops, and supports undo/redo', () => {
    const terrain = makeLayer({ id: 1, slug: 'terrain', storage_type: 'uint16', default_value: 0 })
    const store = new ChunkStore(16, 16, [terrain])
    const history = new HistoryStack(10)

    const builder = new StrokeDiffBuilder(terrain.id, terrain.storage_type, store.cols)
    // Paint (1,1) from 0 -> 2 -> 3
    store.setValue(terrain.id, 1, 1, 2)
    builder.record(1, 1, 0, 2)
    store.setValue(terrain.id, 1, 1, 3)
    builder.record(1, 1, 2, 3)

    // Paint (2,2) from 0 -> 5 -> 0 (net no-op)
    store.setValue(terrain.id, 2, 2, 5)
    builder.record(2, 2, 0, 5)
    store.setValue(terrain.id, 2, 2, 0)
    builder.record(2, 2, 5, 0)

    const cmd = builder.build('Brush Stroke')
    expect(cmd).not.toBeNull()
    expect(cmd!.diffs[0].indices.length).toBe(1)
    expect(cmd!.diffs[0].before[0]).toBe(0)
    expect(cmd!.diffs[0].after[0]).toBe(3)

    history.push(cmd!)
    expect(history.canUndo()).toBe(true)
    expect(history.canRedo()).toBe(false)

    const undone = history.undo(store)
    expect(undone).not.toBeNull()
    expect(store.getValue(terrain.id, 1, 1)).toBe(0)
    expect(history.canUndo()).toBe(false)
    expect(history.canRedo()).toBe(true)

    const redone = history.redo(store)
    expect(redone).not.toBeNull()
    expect(store.getValue(terrain.id, 1, 1)).toBe(3)
    expect(history.canUndo()).toBe(true)
    expect(history.canRedo()).toBe(false)
  })
})

describe('SelectionMask & Operations (Flood Fill, Line/Rect, Copy/Cut/Paste)', () => {
  it('supports hex, rect, lasso, contiguous selection, and stats', () => {
    const terrain = makeLayer({ id: 1, slug: 'terrain', storage_type: 'uint16', default_value: 0 })
    const elev = makeLayer({ id: 2, slug: 'elevation', storage_type: 'float32', default_value: 100 })
    const store = new ChunkStore(20, 20, [terrain, elev])
    const mask = new SelectionMask(20, 20)

    // Paint a 3x3 island of terrain=3 and elevation=500
    for (let r = 5; r <= 7; r++) {
      for (let c = 5; c <= 7; c++) {
        store.setValue(terrain.id, c, r, 3)
        store.setValue(elev.id, c, r, 500)
      }
    }

    // Contiguous selection picks all 9 hexes
    const matched = mask.selectContiguous(store, terrain.id, 6, 6, 'odd-q', false, false, 'replace')
    expect(matched).toBe(9)
    expect(mask.count).toBe(9)

    const stats = computeSelectionStats(store, mask, elev.id)
    expect(stats.count).toBe(9)
    expect(stats.avgElevation).toBe(500)

    // Subtract a 1x1 hex
    mask.applyHexes([{ col: 6, row: 6 }], 'subtract')
    expect(mask.count).toBe(8)
    expect(mask.has(6, 6)).toBe(false)

    // Lasso polygon around (0,0)
    const p = offsetToWorld(2, 2, 'odd-q')
    mask.selectPolygon(
      [
        { x: p.x - 1, y: p.y - 1 },
        { x: p.x + 1, y: p.y - 1 },
        { x: p.x + 1, y: p.y + 1 },
        { x: p.x - 1, y: p.y + 1 },
      ],
      'odd-q',
      'flat',
      'replace'
    )
    expect(mask.has(2, 2)).toBe(true)
  })

  it('performs flood fill constrained by selection and supports undo', () => {
    const terrain = makeLayer({ id: 1, slug: 'terrain', storage_type: 'uint16', default_value: 0 })
    const store = new ChunkStore(16, 16, [terrain])
    const history = new HistoryStack()
    const mask = new SelectionMask(16, 16)

    mask.selectRect(2, 2, 4, 4, 'replace') // 9 hexes selected
    const res = floodFill(store, terrain, 3, 3, 7, 'odd-q', false, false, mask)
    expect(res.changedCount).toBe(9)
    expect(store.getValue(terrain.id, 3, 3)).toBe(7)
    expect(store.getValue(terrain.id, 1, 1)).toBe(0)

    history.push(res.command!)
    history.undo(store)
    expect(store.getValue(terrain.id, 3, 3)).toBe(0)
  })

  it('copies and pastes relative hex patterns with undo support', () => {
    const terrain = makeLayer({ id: 1, slug: 'terrain', storage_type: 'uint16', default_value: 0 })
    const store = new ChunkStore(16, 16, [terrain])
    const history = new HistoryStack()
    const mask = new SelectionMask(16, 16)

    paintHexList(
      store,
      terrain,
      [
        { col: 1, row: 1 },
        { col: 2, row: 1 },
      ],
      4,
      'Setup'
    )
    mask.applyHexes(
      [
        { col: 1, row: 1 },
        { col: 2, row: 1 },
      ],
      'replace'
    )

    const clip = copyFromSelection(store, terrain, mask)
    expect(clip).not.toBeNull()
    expect(clip!.count).toBe(2)

    const pasted = pasteClipboard(store, terrain, clip!, 8, 8, false, false, mask)
    expect(pasted.changedCount).toBe(2)
    expect(store.getValue(terrain.id, 8, 8)).toBe(4)
    expect(store.getValue(terrain.id, 9, 8)).toBe(4)
    expect(mask.has(8, 8)).toBe(true)
    expect(mask.has(9, 8)).toBe(true)

    history.push(pasted.command!)
    history.undo(store)
    expect(store.getValue(terrain.id, 8, 8)).toBe(0)
  })
})

describe('Milestone 5 Gate: 1,000,000-hex compound attribute query & bulk edit', () => {
  it('selects and bulk-edits across 1,000 x 1,000 hexes in < 50 ms', () => {
    const terrain = makeLayer({ id: 1, slug: 'terrain', storage_type: 'uint16', default_value: 0 })
    const landCover = makeLayer({ id: 2, slug: 'land_cover', storage_type: 'uint16', default_value: 0 })
    const elevation = makeLayer({ id: 3, slug: 'elevation', storage_type: 'float32', default_value: 100 })

    const store = new ChunkStore(1000, 1000, [terrain, landCover, elevation])
    store.seedSyntheticWorld(terrain, landCover, elevation)
    const mask = new SelectionMask(1000, 1000)
    const history = new HistoryStack()

    // Warm up JIT once on a single-condition query before timing the compound query + bulk edit.
    selectByAttribute(
      store,
      { combinator: 'AND', conditions: [{ layerId: elevation.id, op: 'gt', value: 1000 }] },
      mask,
      'replace'
    )

    const queryRes = selectByAttribute(
      store,
      {
        combinator: 'AND',
        conditions: [
          { layerId: elevation.id, op: 'between', value: 200, valueMax: 800 },
          { layerId: terrain.id, op: 'in', value: 0, values: [0, 1, 2] },
          { layerId: landCover.id, op: 'eq', value: 2 },
        ],
      },
      mask,
      'replace'
    )

    expect(queryRes.matchedCount).toBeGreaterThan(10000)

    const editRes = fillSelection(store, landCover, mask, 1, 'Bulk Woodland Fill')
    expect(editRes.command).not.toBeNull()
    expect(editRes.changedCount).toBe(queryRes.matchedCount)

    const totalMs = queryRes.elapsedMs + editRes.elapsedMs
    console.log(
      `[1M-hex Milestone 5 Gate] Query: ${queryRes.elapsedMs.toFixed(2)} ms (${queryRes.matchedCount.toLocaleString()} hexes), Bulk Edit: ${editRes.elapsedMs.toFixed(2)} ms, Total: ${totalMs.toFixed(2)} ms`
    )
    expect(totalMs).toBeLessThan(50)

    // Verify undo & redo work cleanly on the 1M-hex bulk edit.
    history.push(editRes.command!)
    const undoRes = history.undo(store)
    expect(undoRes).not.toBeNull()
    const redoRes = history.redo(store)
    expect(redoRes).not.toBeNull()
  })
})
