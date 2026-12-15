import { describe, expect, it } from 'vitest'
import type { LayerPayload } from '../types/map'
import { ChunkStore, LOCK_MASK_BYTES } from './chunkStore'
import { applySculptBrushStamp, sculptAlongPath } from './elevationSculpt'
import { HistoryStack, StrokeDiffBuilder } from './history'

function makeElevationLayer(): LayerPayload {
  return {
    id: 1,
    slug: 'elevation',
    name: 'Elevation',
    kind: 'data',
    storage_type: 'float32',
    unit: 'm',
    scale_factor: 1,
    default_value: 100,
    derived_from_json: '[]',
    is_locked: false,
    sort_order: 0,
    categories: [],
  }
}

describe('Milestone 8: Per-Hex Lock Bitmasks & Elevation Sculpting', () => {
  it('encodes and clears 512-byte lock masks in binary chunk frames', () => {
    const elev = makeElevationLayer()
    const store = new ChunkStore(64, 64, [elev])

    expect(store.isHexLocked(elev.id, 10, 12)).toBe(false)
    store.setHexLocked(elev.id, 10, 12, true)
    expect(store.isHexLocked(elev.id, 10, 12)).toBe(true)
    expect(store.lockedHexCount(elev.id)).toBe(1)

    const encoded = store.encodeDirtyLayerFrame(elev.id)
    expect(encoded).not.toBeNull()
    const view = new DataView(encoded!.frame)
    // count(4) + cx(2) + cy(2) + enc(1) + dataLen(4) + data(16384) + lockLen(4)
    const dataLen = view.getUint32(9, true)
    expect(dataLen).toBe(4096 * 4)
    const lockLen = view.getUint32(13 + dataLen, true)
    expect(lockLen).toBe(LOCK_MASK_BYTES)

    // Unlocking all clears lock count and emits lockLen = 0.
    const unlocked = store.unlockAllOnLayer(elev.id)
    expect(unlocked.changed).toBe(1)
    expect(store.lockedHexCount(elev.id)).toBe(0)

    const encodedCleared = store.encodeDirtyLayerFrame(elev.id)
    expect(encodedCleared).not.toBeNull()
    const view2 = new DataView(encodedCleared!.frame)
    const dataLen2 = view2.getUint32(9, true)
    const lockLen2 = view2.getUint32(13 + dataLen2, true)
    expect(lockLen2).toBe(0)
  })

  it('sculpts elevation (raise, lower, smooth) with undo/redo and respects per-hex locks', () => {
    const elev = makeElevationLayer()
    const store = new ChunkStore(32, 32, [elev])
    const history = new HistoryStack()

    // Lock (10, 10) at 900m before sculpting.
    store.setValue(elev.id, 10, 10, 900)
    store.setHexLocked(elev.id, 10, 10, true)

    const builder = new StrokeDiffBuilder(elev.id, elev.storage_type, store.cols)
    applySculptBrushStamp(
      store,
      elev,
      10,
      10,
      {
        mode: 'raise',
        radius: 2,
        strength: 200,
        falloff: 'smooth',
        layout: 'odd-q',
        wrapX: false,
        wrapY: false,
        respectLocks: true,
      },
      builder
    )
    const cmd = builder.build('Sculpt (raise)')
    expect(cmd).not.toBeNull()
    history.push(cmd!)

    // Locked center stays at 900m; unlocked neighbor (11, 10) rose above 100m.
    expect(store.getValue(elev.id, 10, 10)).toBe(900)
    expect(store.getValue(elev.id, 11, 10)).toBeGreaterThan(150)

    // Undo restores unlocked neighbor to 100m while keeping locked hex at 900m.
    history.undo(store)
    expect(store.getValue(elev.id, 11, 10)).toBe(100)
    expect(store.getValue(elev.id, 10, 10)).toBe(900)

    // Redo reapplies the raise stroke.
    history.redo(store)
    expect(store.getValue(elev.id, 11, 10)).toBeGreaterThan(150)
  })

  it('sculpts mountain ridges and carves valleys along a drag path while respecting locks', () => {
    const elev = makeElevationLayer()
    const store = new ChunkStore(32, 32, [elev])

    // Lock (8, 8) at 100m.
    store.setHexLocked(elev.id, 8, 8, true)

    const ridgeRes = sculptAlongPath(store, elev, { col: 4, row: 8 }, { col: 14, row: 8 }, {
      mode: 'ridge',
      width: 4,
      amplitude: 1200,
      roughness: 0.2,
      wrapX: false,
      respectLocks: true,
      seed: 42,
    })
    expect(ridgeRes.command).not.toBeNull()
    expect(store.getValue(elev.id, 8, 8)).toBe(100) // locked
    const peakBeforeCarve = store.getValue(elev.id, 10, 8)
    expect(peakBeforeCarve).toBeGreaterThan(900)

    const valleyRes = sculptAlongPath(store, elev, { col: 4, row: 8 }, { col: 14, row: 8 }, {
      mode: 'valley',
      width: 3,
      amplitude: 500,
      roughness: 0.1,
      profile: 'v',
      wrapX: false,
      respectLocks: true,
      seed: 42,
    })
    expect(valleyRes.command).not.toBeNull()
    expect(store.getValue(elev.id, 8, 8)).toBe(100) // still locked
    expect(store.getValue(elev.id, 10, 8)).toBeLessThan(peakBeforeCarve - 300)
  })
})
