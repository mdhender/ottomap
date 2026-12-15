import type { LayerPayload, StorageType } from '../types/map'
import { CHUNK_AREA, CHUNK_SIZE, chunkKey, decodeChunkKey } from './hexMath'

export type DenseArray = Float32Array | Int16Array | Uint16Array | Uint32Array | Uint8Array

export const LOCK_MASK_BYTES = CHUNK_AREA >> 3 // 512 bytes for 4096 hexes

export function isDenseStorageType(storageType: StorageType): boolean {
  return (
    storageType === 'float32' ||
    storageType === 'int16' ||
    storageType === 'uint16' ||
    storageType === 'uint32' ||
    storageType === 'uint8'
  )
}

export function allocateDenseArray(storageType: StorageType, length: number, defaultValue = 0): DenseArray {
  let arr: DenseArray
  switch (storageType) {
    case 'float32':
      arr = new Float32Array(length)
      break
    case 'int16':
      arr = new Int16Array(length)
      break
    case 'uint32':
      arr = new Uint32Array(length)
      break
    case 'uint8':
      arr = new Uint8Array(length)
      break
    case 'uint16':
    default:
      arr = new Uint16Array(length)
      break
  }
  if (defaultValue !== 0) {
    arr.fill(defaultValue)
  }
  return arr
}

function allocateArray(storageType: StorageType, defaultValue: number): DenseArray {
  return allocateDenseArray(storageType, CHUNK_AREA, defaultValue)
}

function arrayFromBytes(storageType: StorageType, bytes: Uint8Array): DenseArray {
  // Copy into an aligned ArrayBuffer so TypedArray constructors never throw on unaligned offsets.
  const aligned = new ArrayBuffer(bytes.byteLength)
  new Uint8Array(aligned).set(bytes)
  switch (storageType) {
    case 'float32':
      return new Float32Array(aligned)
    case 'int16':
      return new Int16Array(aligned)
    case 'uint32':
      return new Uint32Array(aligned)
    case 'uint8':
      return new Uint8Array(aligned)
    case 'uint16':
    default:
      return new Uint16Array(aligned)
  }
}

export class ChunkStore {
  readonly cols: number
  readonly rows: number
  readonly cxCount: number
  readonly cyCount: number
  private readonly layersById = new Map<number, LayerPayload>()
  private readonly chunksByLayer = new Map<number, Map<number, DenseArray>>()
  private readonly lockMasksByLayer = new Map<number, Map<number, Uint8Array>>()
  private readonly dirtyByLayer = new Map<number, Set<number>>()

  constructor(cols: number, rows: number, layers: LayerPayload[]) {
    this.cols = cols
    this.rows = rows
    this.cxCount = Math.ceil(cols / CHUNK_SIZE)
    this.cyCount = Math.ceil(rows / CHUNK_SIZE)
    for (const l of layers) {
      this.layersById.set(l.id, l)
      this.chunksByLayer.set(l.id, new Map())
      this.lockMasksByLayer.set(l.id, new Map())
      this.dirtyByLayer.set(l.id, new Set())
    }
  }

  registerLayer(layer: LayerPayload): void {
    this.layersById.set(layer.id, layer)
    if (!this.chunksByLayer.has(layer.id)) {
      this.chunksByLayer.set(layer.id, new Map())
    }
    if (!this.lockMasksByLayer.has(layer.id)) {
      this.lockMasksByLayer.set(layer.id, new Map())
    }
    if (!this.dirtyByLayer.has(layer.id)) {
      this.dirtyByLayer.set(layer.id, new Set())
    }
  }

  removeLayer(layerId: number): void {
    this.layersById.delete(layerId)
    this.chunksByLayer.delete(layerId)
    this.lockMasksByLayer.delete(layerId)
    this.dirtyByLayer.delete(layerId)
  }

  hasChunksForLayer(layerId: number): boolean {
    const map = this.chunksByLayer.get(layerId)
    return Boolean(map && map.size > 0)
  }

  getLockMask(layerId: number, cx: number, cy: number): Uint8Array | undefined {
    return this.lockMasksByLayer.get(layerId)?.get(chunkKey(cx, cy))
  }

  isHexLocked(layerId: number, col: number, row: number): boolean {
    const cx = col >> 6
    const cy = row >> 6
    const mask = this.lockMasksByLayer.get(layerId)?.get(chunkKey(cx, cy))
    if (!mask) return false
    const idx = ((row & 63) << 6) | (col & 63)
    return (mask[idx >> 3] & (1 << (idx & 7))) !== 0
  }

  setHexLocked(layerId: number, col: number, row: number, locked: boolean): { cx: number; cy: number } | null {
    const layer = this.layersById.get(layerId)
    if (!layer || !isDenseStorageType(layer.storage_type)) return null
    const cx = col >> 6
    const cy = row >> 6
    const key = chunkKey(cx, cy)
    let maskMap = this.lockMasksByLayer.get(layerId)
    if (!maskMap) {
      maskMap = new Map()
      this.lockMasksByLayer.set(layerId, maskMap)
    }
    const idx = ((row & 63) << 6) | (col & 63)
    const byteIdx = idx >> 3
    const bit = 1 << (idx & 7)
    let mask = maskMap.get(key)
    if (!mask) {
      if (!locked) return null
      mask = new Uint8Array(LOCK_MASK_BYTES)
      maskMap.set(key, mask)
    }
    const currentlyLocked = (mask[byteIdx] & bit) !== 0
    if (currentlyLocked === locked) return null
    if (locked) {
      mask[byteIdx] |= bit
    } else {
      mask[byteIdx] &= ~bit
    }
    // Ensure underlying chunk data exists so dirty chunk serialization includes this chunk.
    this.ensureChunk(layerId, cx, cy)
    this.markChunkDirty(layerId, cx, cy)
    return { cx, cy }
  }

  lockedHexCount(layerId: number): number {
    const maskMap = this.lockMasksByLayer.get(layerId)
    if (!maskMap) return 0
    let count = 0
    for (const mask of maskMap.values()) {
      for (let i = 0; i < mask.length; i++) {
        let b = mask[i]
        while (b !== 0) {
          b &= b - 1
          count++
        }
      }
    }
    return count
  }

  unlockAllOnLayer(layerId: number): { changed: number; touched: { layerId: number; cx: number; cy: number }[] } {
    const maskMap = this.lockMasksByLayer.get(layerId)
    if (!maskMap || maskMap.size === 0) return { changed: 0, touched: [] }
    let changed = 0
    const touched: { layerId: number; cx: number; cy: number }[] = []
    for (const [key, mask] of maskMap.entries()) {
      let chunkBits = 0
      for (let i = 0; i < mask.length; i++) {
        let b = mask[i]
        while (b !== 0) {
          b &= b - 1
          chunkBits++
        }
      }
      if (chunkBits > 0) {
        changed += chunkBits
        const { cx, cy } = decodeChunkKey(key)
        this.ensureChunk(layerId, cx, cy)
        this.markChunkDirty(layerId, cx, cy)
        touched.push({ layerId, cx, cy })
      }
    }
    maskMap.clear()
    return { changed, touched }
  }

  getLayer(layerId: number): LayerPayload | undefined {
    return this.layersById.get(layerId)
  }

  getChunk(layerId: number, cx: number, cy: number): DenseArray | undefined {
    return this.chunksByLayer.get(layerId)?.get(chunkKey(cx, cy))
  }

  ensureChunk(layerId: number, cx: number, cy: number): DenseArray | null {
    const layer = this.layersById.get(layerId)
    if (!layer || !isDenseStorageType(layer.storage_type)) return null
    let map = this.chunksByLayer.get(layerId)
    if (!map) {
      map = new Map()
      this.chunksByLayer.set(layerId, map)
    }
    const key = chunkKey(cx, cy)
    let arr = map.get(key)
    if (!arr) {
      arr = allocateArray(layer.storage_type, layer.default_value)
      map.set(key, arr)
    }
    return arr
  }

  markChunkDirty(layerId: number, cx: number, cy: number): void {
    let dirty = this.dirtyByLayer.get(layerId)
    if (!dirty) {
      dirty = new Set()
      this.dirtyByLayer.set(layerId, dirty)
    }
    dirty.add(chunkKey(cx, cy))
  }

  getValue(layerId: number, col: number, row: number): number {
    const layer = this.layersById.get(layerId)
    if (!layer) return 0
    const cx = col >> 6
    const cy = row >> 6
    const arr = this.chunksByLayer.get(layerId)?.get(chunkKey(cx, cy))
    if (!arr) return layer.default_value
    return arr[((row & 63) << 6) | (col & 63)]
  }

  setValue(layerId: number, col: number, row: number, value: number): { cx: number; cy: number } | null {
    const layer = this.layersById.get(layerId)
    if (!layer || !isDenseStorageType(layer.storage_type)) return null
    const cx = col >> 6
    const cy = row >> 6
    const key = chunkKey(cx, cy)
    let map = this.chunksByLayer.get(layerId)
    if (!map) {
      map = new Map()
      this.chunksByLayer.set(layerId, map)
    }
    const idx = ((row & 63) << 6) | (col & 63)
    let arr = map.get(key)
    if (!arr) {
      if (value === layer.default_value) return null
      arr = allocateArray(layer.storage_type, layer.default_value)
      map.set(key, arr)
    }
    if (arr[idx] === value) return null
    arr[idx] = value
    let dirty = this.dirtyByLayer.get(layerId)
    if (!dirty) {
      dirty = new Set()
      this.dirtyByLayer.set(layerId, dirty)
    }
    dirty.add(key)
    return { cx, cy }
  }

  dirtyChunkCount(): number {
    let total = 0
    for (const s of this.dirtyByLayer.values()) {
      total += s.size
    }
    return total
  }

  hasDirtyChunks(): boolean {
    for (const s of this.dirtyByLayer.values()) {
      if (s.size > 0) return true
    }
    return false
  }

  encodeDirtyLayerFrame(layerId: number): { frame: ArrayBuffer; keys: number[] } | null {
    const dirty = this.dirtyByLayer.get(layerId)
    const map = this.chunksByLayer.get(layerId)
    if (!dirty || dirty.size === 0 || !map) return null

    const records: { key: number; cx: number; cy: number; bytes: Uint8Array; lockMask: Uint8Array | null }[] = []
    const lockMap = this.lockMasksByLayer.get(layerId)
    let totalBytes = 4 // uint32 count
    for (const key of dirty) {
      const arr = map.get(key)
      if (!arr) continue
      const { cx, cy } = decodeChunkKey(key)
      const bytes = new Uint8Array(arr.buffer, arr.byteOffset, arr.byteLength)
      const rawMask = lockMap?.get(key) ?? null
      let lockMask: Uint8Array | null = null
      if (rawMask && rawMask.byteLength === LOCK_MASK_BYTES) {
        for (let i = 0; i < rawMask.length; i++) {
          if (rawMask[i] !== 0) {
            lockMask = rawMask
            break
          }
        }
      }
      records.push({ key, cx, cy, bytes, lockMask })
      // cx(2) + cy(2) + enc(1) + dataLen(4) + data + lockLen(4) + lockMask
      totalBytes += 13 + bytes.byteLength + (lockMask ? lockMask.byteLength : 0)
    }
    if (records.length === 0) return null

    const frame = new ArrayBuffer(totalBytes)
    const view = new DataView(frame)
    const out = new Uint8Array(frame)
    let offset = 0
    view.setUint32(offset, records.length, true)
    offset += 4

    for (const rec of records) {
      view.setUint16(offset, rec.cx, true)
      offset += 2
      view.setUint16(offset, rec.cy, true)
      offset += 2
      out[offset] = 0 // wireEncodingRaw
      offset += 1
      view.setUint32(offset, rec.bytes.byteLength, true)
      offset += 4
      out.set(rec.bytes, offset)
      offset += rec.bytes.byteLength
      if (rec.lockMask) {
        view.setUint32(offset, rec.lockMask.byteLength, true)
        offset += 4
        out.set(rec.lockMask, offset)
        offset += rec.lockMask.byteLength
      } else {
        view.setUint32(offset, 0, true)
        offset += 4
      }
    }

    return { frame, keys: records.map((r) => r.key) }
  }

  async saveDirtyChunks(slug: string): Promise<{ savedChunks: number; savedLayers: number }> {
    let savedChunks = 0
    let savedLayers = 0

    for (const [layerId, dirty] of this.dirtyByLayer.entries()) {
      if (dirty.size === 0) continue
      const encoded = this.encodeDirtyLayerFrame(layerId)
      if (!encoded) continue

      const res = await fetch(`/api/maps/${slug}/layers/${layerId}/chunks`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/octet-stream' },
        body: encoded.frame,
      })
      if (!res.ok) {
        throw new Error(`Failed to save layer ${layerId} chunks (HTTP ${res.status})`)
      }

      for (const key of encoded.keys) {
        dirty.delete(key)
      }
      savedChunks += encoded.keys.length
      savedLayers++
    }

    return { savedChunks, savedLayers }
  }

  allocatedChunkCount(): number {
    let total = 0
    for (const m of this.chunksByLayer.values()) {
      total += m.size
    }
    return total
  }

  estimatedMemoryBytes(): number {
    let total = 0
    for (const m of this.chunksByLayer.values()) {
      for (const arr of m.values()) {
        total += arr.byteLength
      }
    }
    return total
  }

  async loadLayer(slug: string, layer: LayerPayload): Promise<number> {
    const res = await fetch(`/api/maps/${slug}/layers/${layer.id}/chunks`)
    if (!res.ok) return 0
    const buf = await res.arrayBuffer()
    if (buf.byteLength < 4) return 0

    const view = new DataView(buf)
    const bytes = new Uint8Array(buf)
    let offset = 0
    const count = view.getUint32(offset, true)
    offset += 4

    const map = this.chunksByLayer.get(layer.id) ?? new Map<number, DenseArray>()
    this.chunksByLayer.set(layer.id, map)
    let lockMap = this.lockMasksByLayer.get(layer.id)
    if (!lockMap) {
      lockMap = new Map<number, Uint8Array>()
      this.lockMasksByLayer.set(layer.id, lockMap)
    }

    for (let i = 0; i < count; i++) {
      const cx = view.getUint16(offset, true)
      offset += 2
      const cy = view.getUint16(offset, true)
      offset += 2
      offset += 1 // encoding byte (always raw over wire)
      const dataLen = view.getUint32(offset, true)
      offset += 4
      const slice = bytes.subarray(offset, offset + dataLen)
      offset += dataLen
      const lockLen = view.getUint32(offset, true)
      offset += 4
      const key = chunkKey(cx, cy)
      if (lockLen === LOCK_MASK_BYTES) {
        lockMap.set(key, new Uint8Array(bytes.slice(offset, offset + lockLen)))
      } else {
        lockMap.delete(key)
      }
      offset += lockLen

      map.set(key, arrayFromBytes(layer.storage_type, slice))
    }
    return count
  }

  /**
   * Populates every chunk of terrain, land_cover, and elevation with a fast deterministic
   * multi-octave continent/mountain field for visual inspection and 1M-hex benchmarking.
   */
  seedSyntheticWorld(terrainLayer?: LayerPayload, landCoverLayer?: LayerPayload, elevationLayer?: LayerPayload): number {
    const t0 = performance.now()
    const terrainMap = terrainLayer ? this.chunksByLayer.get(terrainLayer.id) : undefined
    const coverMap = landCoverLayer ? this.chunksByLayer.get(landCoverLayer.id) : undefined
    const elevMap = elevationLayer ? this.chunksByLayer.get(elevationLayer.id) : undefined

    const invCols = 1 / Math.max(1, this.cols)
    const invRows = 1 / Math.max(1, this.rows)

    for (let cy = 0; cy < this.cyCount; cy++) {
      const rowBase = cy * CHUNK_SIZE
      const rowMax = Math.min(CHUNK_SIZE, this.rows - rowBase)
      for (let cx = 0; cx < this.cxCount; cx++) {
        const colBase = cx * CHUNK_SIZE
        const colMax = Math.min(CHUNK_SIZE, this.cols - colBase)
        const key = chunkKey(cx, cy)

        const tArr = terrainMap ? new Uint16Array(CHUNK_AREA) : null
        const cArr = coverMap ? new Uint16Array(CHUNK_AREA) : null
        const eArr = elevMap ? new Float32Array(CHUNK_AREA) : null

        for (let lr = 0; lr < rowMax; lr++) {
          const row = rowBase + lr
          const ny = row * invRows
          const lat = Math.abs(ny - 0.5) * 2
          const rowOff = lr << 6

          for (let lc = 0; lc < colMax; lc++) {
            const col = colBase + lc
            const nx = col * invCols

            // Fast trigonometric multi-octave elevation field (zero allocation, deterministic).
            const h1 = Math.sin(nx * 9.3 + 0.4) * Math.cos(ny * 7.1 - 0.3)
            const h2 = 0.5 * Math.sin((nx * 19.7 + ny * 13.1) + 1.2)
            const h3 = 0.25 * Math.cos(nx * 41.3 - ny * 37.9)
            const h4 = 0.125 * Math.sin(nx * 89.0 + ny * 73.0)
            const ridge = 1 - Math.abs(Math.sin(nx * 14.0 - ny * 11.0))
            const elev = (h1 + h2 + h3 + h4 + 0.35 * ridge - 0.15) * 1800

            const idx = rowOff | lc
            if (eArr) eArr[idx] = Math.round(elev)

            let terrainCode = 0 // Plains
            let coverCode = 0 // Grassland
            if (elev < -200) {
              terrainCode = 22 // Deep sea
              coverCode = 20 // Open water
            } else if (elev < -20) {
              terrainCode = 21 // Continental shelf
              coverCode = 20
            } else if (elev < 0) {
              terrainCode = 20 // Coastal shallows
              coverCode = 20
            } else if (elev > 1600) {
              terrainCode = 4 // High mountains
              coverCode = 9 // Snow & ice
            } else if (elev > 1100) {
              terrainCode = 3 // Mountains
              coverCode = 7 // Exposed rock
            } else if (elev > 700) {
              terrainCode = 2 // Rugged hills
              coverCode = 2 // Open woodland
            } else if (elev > 350) {
              terrainCode = 1 // Rolling hills
              coverCode = lat > 0.72 ? 1 : 2 // Dense forest / woodland
            } else {
              terrainCode = 0 // Plains
              if (lat > 0.82) coverCode = 9 // Snow
              else if (h2 > 0.12) coverCode = 1 // Dense forest
              else if (h2 < -0.22) coverCode = 4 // Cropland
              else coverCode = 0 // Grassland
            }

            if (tArr) tArr[idx] = terrainCode
            if (cArr) cArr[idx] = coverCode
          }
        }

        if (terrainMap && tArr) {
          terrainMap.set(key, tArr)
          if (terrainLayer) this.dirtyByLayer.get(terrainLayer.id)?.add(key)
        }
        if (coverMap && cArr) {
          coverMap.set(key, cArr)
          if (landCoverLayer) this.dirtyByLayer.get(landCoverLayer.id)?.add(key)
        }
        if (elevMap && eArr) {
          elevMap.set(key, eArr)
          if (elevationLayer) this.dirtyByLayer.get(elevationLayer.id)?.add(key)
        }
      }
    }

    return performance.now() - t0
  }
}
