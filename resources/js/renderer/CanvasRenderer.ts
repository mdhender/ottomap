import type { LayerPayload, MapMeta } from '../types/map'
import type { ChunkStore } from '../editor/chunkStore'
import {
  CHUNK_SIZE,
  FLAT_CORNERS,
  POINTY_CORNERS,
  SQRT3,
  chunkKey,
  mapWorldBounds,
  offsetToAxial,
  offsetToWorld,
  visibleOffsetRange,
  worldToOffset,
} from '../editor/hexMath'

export interface CameraState {
  x: number
  y: number
  scale: number // CSS pixels per unit hex radius
}

export interface HexPick {
  col: number
  row: number
  q: number
  r: number
}

export interface FrameStats {
  renderMs: number
  fps: number
  visibleHexes: number
  lod: 'bitmap' | 'vector' | 'detail'
  zoomPercent: number
}

export interface BenchmarkReport {
  totalHexes: number
  seedMs: number
  frames: number
  avgRenderMs: number
  p95RenderMs: number
  avgFps: number
  memoryMB: number
}

interface ColorPalette {
  cssByCode: Map<number, string>
  rgbaByCode: Map<number, number>
  defaultCss: string
  defaultRgba: number
  isElevation: boolean
}

function hexToPackedRgba(hex: string): number {
  const clean = hex.replace('#', '')
  const r = parseInt(clean.slice(0, 2), 16) || 120
  const g = parseInt(clean.slice(2, 4), 16) || 120
  const b = parseInt(clean.slice(4, 6), 16) || 120
  // Little-endian ABGR for Uint32Array view over ImageData.data
  return (255 << 24) | (b << 16) | (g << 8) | r
}

function elevationToRgba(elev: number): number {
  let r: number
  let g: number
  let b: number
  if (elev < -1500) {
    r = 18; g = 52; b = 96
  } else if (elev < -200) {
    r = 31; g = 83; b = 128
  } else if (elev < -20) {
    r = 60; g = 141; b = 188
  } else if (elev < 0) {
    r = 108; g = 188; b = 214
  } else if (elev < 200) {
    r = 165; g = 214; b = 111
  } else if (elev < 500) {
    r = 180; g = 196; b = 120
  } else if (elev < 900) {
    r = 196; g = 178; b = 126
  } else if (elev < 1400) {
    r = 152; g = 136; b = 116
  } else if (elev < 1900) {
    r = 138; g = 132; b = 126
  } else {
    r = 236; g = 242; b = 246
  }
  return (255 << 24) | (b << 16) | (g << 8) | r
}

function elevationToCss(elev: number): string {
  if (elev < -1500) return '#123460'
  if (elev < -200) return '#1f5380'
  if (elev < -20) return '#3c8dbc'
  if (elev < 0) return '#6cbcd6'
  if (elev < 200) return '#a5d66f'
  if (elev < 500) return '#b4c478'
  if (elev < 900) return '#c4b27e'
  if (elev < 1400) return '#988874'
  if (elev < 1900) return '#8a847e'
  return '#ecf2f6'
}

function buildPalette(layer: LayerPayload): ColorPalette {
  const cssByCode = new Map<number, string>()
  const rgbaByCode = new Map<number, number>()
  for (const c of layer.categories) {
    cssByCode.set(c.code, c.color_hex)
    rgbaByCode.set(c.code, hexToPackedRgba(c.color_hex))
  }
  const defaultCss = cssByCode.get(layer.default_value) ?? '#6b7280'
  return {
    cssByCode,
    rgbaByCode,
    defaultCss,
    defaultRgba: hexToPackedRgba(defaultCss),
    isElevation: layer.slug === 'elevation',
  }
}

export class CanvasRenderer {
  private readonly canvas: HTMLCanvasElement
  private readonly ctx: CanvasRenderingContext2D
  private readonly meta: MapMeta
  private readonly store: ChunkStore
  private activeLayer: LayerPayload
  private palette: ColorPalette
  private readonly tileCache = new Map<number, HTMLCanvasElement>()

  private camera: CameraState = { x: 0, y: 0, scale: 16 }
  private width = 1
  private height = 1
  private dpr = 1
  private hovered: HexPick | null = null
  private selected: HexPick | null = null
  private showOutlines = true
  private dirty = true
  private rafId: number | null = null
  private lastFrameTs = 0
  private smoothFps = 60

  onFrameStats?: (stats: FrameStats) => void

  constructor(canvas: HTMLCanvasElement, meta: MapMeta, store: ChunkStore, activeLayer: LayerPayload) {
    const ctx = canvas.getContext('2d', { alpha: false })
    if (!ctx) {
      throw new Error('Canvas 2D context unavailable')
    }
    this.canvas = canvas
    this.ctx = ctx
    this.meta = meta
    this.store = store
    this.activeLayer = activeLayer
    this.palette = buildPalette(activeLayer)
  }

  resize(cssWidth: number, cssHeight: number): void {
    this.width = Math.max(1, Math.floor(cssWidth))
    this.height = Math.max(1, Math.floor(cssHeight))
    this.dpr = Math.min(window.devicePixelRatio || 1, 2)
    this.canvas.width = Math.floor(this.width * this.dpr)
    this.canvas.height = Math.floor(this.height * this.dpr)
    this.canvas.style.width = `${this.width}px`
    this.canvas.style.height = `${this.height}px`
    this.requestRender()
  }

  fitToViewport(): void {
    const bounds = mapWorldBounds(this.meta.cols, this.meta.rows, this.meta.orientation)
    const pad = 0.92
    const scaleX = (this.width * pad) / bounds.width
    const scaleY = (this.height * pad) / bounds.height
    this.camera = {
      x: bounds.minX + bounds.width / 2,
      y: bounds.minY + bounds.height / 2,
      scale: Math.max(0.25, Math.min(64, Math.min(scaleX, scaleY))),
    }
    this.requestRender()
  }

  setActiveLayer(layer: LayerPayload): void {
    if (this.activeLayer.id === layer.id) return
    this.activeLayer = layer
    this.palette = buildPalette(layer)
    this.tileCache.clear()
    this.requestRender()
  }

  setShowOutlines(show: boolean): void {
    this.showOutlines = show
    this.requestRender()
  }

  invalidateAllTiles(): void {
    this.tileCache.clear()
    this.requestRender()
  }

  invalidateTile(cx: number, cy: number): void {
    this.tileCache.delete(chunkKey(cx, cy))
    this.requestRender()
  }

  setHovered(pick: HexPick | null): void {
    if (this.hovered?.col === pick?.col && this.hovered?.row === pick?.row) return
    this.hovered = pick
    this.requestRender()
  }

  setSelected(pick: HexPick | null): void {
    if (this.selected?.col === pick?.col && this.selected?.row === pick?.row) return
    this.selected = pick
    this.requestRender()
  }

  panBy(dxCss: number, dyCss: number): void {
    this.camera.x -= dxCss / this.camera.scale
    this.camera.y -= dyCss / this.camera.scale
    this.requestRender()
  }

  zoomAt(screenX: number, screenY: number, factor: number): void {
    const worldBefore = this.screenToWorld(screenX, screenY)
    const nextScale = Math.max(0.2, Math.min(96, this.camera.scale * factor))
    this.camera.scale = nextScale
    const worldAfter = this.screenToWorld(screenX, screenY)
    this.camera.x += worldBefore.x - worldAfter.x
    this.camera.y += worldBefore.y - worldAfter.y
    this.requestRender()
  }

  getCamera(): CameraState {
    return { ...this.camera }
  }

  screenToWorld(sx: number, sy: number): { x: number; y: number } {
    return {
      x: (sx - this.width / 2) / this.camera.scale + this.camera.x,
      y: (sy - this.height / 2) / this.camera.scale + this.camera.y,
    }
  }

  pickHex(screenX: number, screenY: number): HexPick | null {
    const w = this.screenToWorld(screenX, screenY)
    const { col, row } = worldToOffset(w.x, w.y, this.meta.offset_layout)
    if (col < 0 || col >= this.meta.cols || row < 0 || row >= this.meta.rows) {
      return null
    }
    const { q, r } = offsetToAxial(col, row, this.meta.offset_layout)
    return { col, row, q, r }
  }

  requestRender(): void {
    this.dirty = true
    if (this.rafId === null) {
      this.rafId = requestAnimationFrame((ts) => {
        this.rafId = null
        if (this.dirty) {
          this.dirty = false
          this.renderFrame(ts)
        }
      })
    }
  }

  destroy(): void {
    if (this.rafId !== null) {
      cancelAnimationFrame(this.rafId)
      this.rafId = null
    }
    this.tileCache.clear()
  }

  /**
   * Runs a 120-frame animated pan & zoom benchmark sweep across the full map
   * and returns timing statistics (avg/p95 render ms, FPS, memory).
   */
  runBenchmark(seedMs: number): Promise<BenchmarkReport> {
    const bounds = mapWorldBounds(this.meta.cols, this.meta.rows, this.meta.orientation)
    const overviewScale = Math.max(
      0.25,
      Math.min((this.width * 0.92) / bounds.width, (this.height * 0.92) / bounds.height)
    )
    const detailScale = 22
    const centerX = bounds.minX + bounds.width / 2
    const centerY = bounds.minY + bounds.height / 2

    const totalFrames = 120
    const renderSamples: number[] = []
    const frameDeltas: number[] = []
    let frame = 0
    let prevTs = 0

    return new Promise((resolve) => {
      const step = (ts: number) => {
        if (prevTs > 0) {
          frameDeltas.push(ts - prevTs)
        }
        prevTs = ts

        const t = frame / (totalFrames - 1)
        // Phase 1 (0..0.35): zoom in from overview -> detail;
        // Phase 2 (0.35..0.75): pan across world at detail/medium zoom;
        // Phase 3 (0.75..1.0): zoom back out to overview.
        if (t < 0.35) {
          const u = t / 0.35
          this.camera.scale = overviewScale * Math.pow(detailScale / overviewScale, u)
          this.camera.x = centerX
          this.camera.y = centerY
        } else if (t < 0.75) {
          const u = (t - 0.35) / 0.4
          const angle = u * Math.PI * 2
          this.camera.scale = detailScale * (0.65 + 0.35 * Math.cos(angle))
          this.camera.x = centerX + Math.cos(angle) * bounds.width * 0.28
          this.camera.y = centerY + Math.sin(angle) * bounds.height * 0.28
        } else {
          const u = (t - 0.75) / 0.25
          this.camera.scale = detailScale * Math.pow(overviewScale / detailScale, u)
          this.camera.x = centerX
          this.camera.y = centerY
        }

        const stats = this.renderFrame(ts)
        renderSamples.push(stats.renderMs)
        frame++

        if (frame < totalFrames) {
          requestAnimationFrame(step)
        } else {
          const sorted = [...renderSamples].sort((a, b) => a - b)
          const avgRenderMs = renderSamples.reduce((a, b) => a + b, 0) / renderSamples.length
          const p95RenderMs = sorted[Math.min(sorted.length - 1, Math.floor(sorted.length * 0.95))]
          const avgDelta = frameDeltas.length > 0 ? frameDeltas.reduce((a, b) => a + b, 0) / frameDeltas.length : 16.67
          resolve({
            totalHexes: this.meta.cols * this.meta.rows,
            seedMs,
            frames: totalFrames,
            avgRenderMs,
            p95RenderMs,
            avgFps: 1000 / Math.max(1, avgDelta),
            memoryMB: this.store.estimatedMemoryBytes() / (1024 * 1024),
          })
        }
      }
      requestAnimationFrame(step)
    })
  }

  private renderFrame(ts: number): FrameStats {
    const t0 = performance.now()
    if (this.lastFrameTs > 0 && ts > this.lastFrameTs) {
      const instFps = 1000 / (ts - this.lastFrameTs)
      this.smoothFps = this.smoothFps * 0.85 + Math.min(240, instFps) * 0.15
    }
    this.lastFrameTs = ts

    const ctx = this.ctx
    ctx.setTransform(this.dpr, 0, 0, this.dpr, 0, 0)
    ctx.fillStyle = '#09090b'
    ctx.fillRect(0, 0, this.width, this.height)

    const halfW = this.width / 2 / this.camera.scale
    const halfH = this.height / 2 / this.camera.scale
    const worldMinX = this.camera.x - halfW
    const worldMaxX = this.camera.x + halfW
    const worldMinY = this.camera.y - halfH
    const worldMaxY = this.camera.y + halfH

    const range = visibleOffsetRange(
      worldMinX,
      worldMinY,
      worldMaxX,
      worldMaxY,
      this.meta.cols,
      this.meta.rows,
      this.meta.orientation
    )

    const visibleCols = Math.max(0, range.col1 - range.col0 + 1)
    const visibleRows = Math.max(0, range.row1 - range.row0 + 1)
    const visibleHexes = visibleCols * visibleRows

    let lod: FrameStats['lod'] = 'vector'
    if (this.camera.scale < 4.5) {
      lod = 'bitmap'
      this.renderBitmapChunks(range.col0, range.col1, range.row0, range.row1)
    } else {
      lod = this.camera.scale >= 12 ? 'detail' : 'vector'
      this.renderVectorHexes(range.col0, range.col1, range.row0, range.row1)
    }

    if (this.hovered) {
      this.drawHexOutline(this.hovered.col, this.hovered.row, 'rgba(255,255,255,0.85)', 1.75)
    }
    if (this.selected) {
      this.drawHexOutline(this.selected.col, this.selected.row, '#38bdf8', 2.5)
    }

    const renderMs = performance.now() - t0
    const stats: FrameStats = {
      renderMs,
      fps: this.smoothFps,
      visibleHexes,
      lod,
      zoomPercent: Math.round((this.camera.scale / 16) * 100),
    }
    this.onFrameStats?.(stats)
    return stats
  }

  private getOrBuildTile(cx: number, cy: number): HTMLCanvasElement {
    const key = chunkKey(cx, cy)
    const cached = this.tileCache.get(key)
    if (cached) return cached

    const colBase = cx * CHUNK_SIZE
    const rowBase = cy * CHUNK_SIZE
    const w = Math.min(CHUNK_SIZE, this.meta.cols - colBase)
    const h = Math.min(CHUNK_SIZE, this.meta.rows - rowBase)

    const tile = document.createElement('canvas')
    tile.width = w
    tile.height = h
    const tctx = tile.getContext('2d')!
    const img = tctx.createImageData(w, h)
    const pixels = new Uint32Array(img.data.buffer)

    const chunk = this.store.getChunk(this.activeLayer.id, cx, cy)
    const palette = this.palette

    if (!chunk) {
      const fill = palette.isElevation
        ? elevationToRgba(this.activeLayer.default_value)
        : palette.defaultRgba
      pixels.fill(fill)
    } else if (palette.isElevation) {
      for (let lr = 0; lr < h; lr++) {
        const srcRow = lr << 6
        const dstRow = lr * w
        for (let lc = 0; lc < w; lc++) {
          pixels[dstRow + lc] = elevationToRgba(chunk[srcRow | lc])
        }
      }
    } else {
      for (let lr = 0; lr < h; lr++) {
        const srcRow = lr << 6
        const dstRow = lr * w
        for (let lc = 0; lc < w; lc++) {
          const code = chunk[srcRow | lc]
          pixels[dstRow + lc] = palette.rgbaByCode.get(code) ?? palette.defaultRgba
        }
      }
    }

    tctx.putImageData(img, 0, 0)
    this.tileCache.set(key, tile)
    return tile
  }

  private renderBitmapChunks(col0: number, col1: number, row0: number, row1: number): void {
    const cx0 = col0 >> 6
    const cx1 = col1 >> 6
    const cy0 = row0 >> 6
    const cy1 = row1 >> 6

    const ctx = this.ctx
    const scale = this.camera.scale
    const halfW = this.width / 2
    const halfH = this.height / 2
    const isFlat = this.meta.orientation === 'flat'
    const stepX = isFlat ? 1.5 : SQRT3
    const stepY = isFlat ? SQRT3 : 1.5

    ctx.imageSmoothingEnabled = false

    for (let cy = cy0; cy <= cy1; cy++) {
      const rowBase = cy * CHUNK_SIZE
      for (let cx = cx0; cx <= cx1; cx++) {
        const colBase = cx * CHUNK_SIZE
        const tile = this.getOrBuildTile(cx, cy)

        const wx = colBase * stepX - (isFlat ? 1 : SQRT3 / 2)
        const wy = rowBase * stepY - (isFlat ? SQRT3 / 2 : 1)
        const sx = (wx - this.camera.x) * scale + halfW
        const sy = (wy - this.camera.y) * scale + halfH
        const sw = tile.width * stepX * scale + 0.5
        const sh = tile.height * stepY * scale + 0.5

        ctx.drawImage(tile, sx, sy, sw, sh)
      }
    }
  }

  private renderVectorHexes(col0: number, col1: number, row0: number, row1: number): void {
    const ctx = this.ctx
    const scale = this.camera.scale
    const halfW = this.width / 2
    const halfH = this.height / 2
    const camX = this.camera.x
    const camY = this.camera.y
    const layout = this.meta.offset_layout
    const corners = this.meta.orientation === 'flat' ? FLAT_CORNERS : POINTY_CORNERS

    // Slightly expand fill radius by 0.4px to prevent subpixel hairline seams between hexes.
    const fillScale = scale + 0.4
    const dx0 = corners[0][0] * fillScale
    const dy0 = corners[0][1] * fillScale
    const dx1 = corners[1][0] * fillScale
    const dy1 = corners[1][1] * fillScale
    const dx2 = corners[2][0] * fillScale
    const dy2 = corners[2][1] * fillScale
    const dx3 = corners[3][0] * fillScale
    const dy3 = corners[3][1] * fillScale
    const dx4 = corners[4][0] * fillScale
    const dy4 = corners[4][1] * fillScale
    const dx5 = corners[5][0] * fillScale
    const dy5 = corners[5][1] * fillScale

    const drawOutline = this.showOutlines && scale >= 12
    const drawCoords = scale >= 30
    const layerId = this.activeLayer.id
    const palette = this.palette

    if (drawOutline) {
      ctx.strokeStyle = 'rgba(0, 0, 0, 0.24)'
      ctx.lineWidth = Math.max(0.75, scale * 0.04)
    }
    if (drawCoords) {
      ctx.font = `${Math.max(9, Math.floor(scale * 0.28))}px ui-monospace, monospace`
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
    }

    for (let row = row0; row <= row1; row++) {
      for (let col = col0; col <= col1; col++) {
        const w = offsetToWorld(col, row, layout)
        const sx = (w.x - camX) * scale + halfW
        const sy = (w.y - camY) * scale + halfH

        const val = this.store.getValue(layerId, col, row)
        const color = palette.isElevation
          ? elevationToCss(val)
          : palette.cssByCode.get(val) ?? palette.defaultCss

        ctx.beginPath()
        ctx.moveTo(sx + dx0, sy + dy0)
        ctx.lineTo(sx + dx1, sy + dy1)
        ctx.lineTo(sx + dx2, sy + dy2)
        ctx.lineTo(sx + dx3, sy + dy3)
        ctx.lineTo(sx + dx4, sy + dy4)
        ctx.lineTo(sx + dx5, sy + dy5)
        ctx.closePath()
        ctx.fillStyle = color
        ctx.fill()
        if (drawOutline) {
          ctx.stroke()
        }
        if (drawCoords) {
          ctx.fillStyle = 'rgba(0, 0, 0, 0.55)'
          ctx.fillText(`${col},${row}`, sx, sy)
        }
      }
    }
  }

  private drawHexOutline(col: number, row: number, color: string, lineWidth: number): void {
    const ctx = this.ctx
    const scale = this.camera.scale
    const w = offsetToWorld(col, row, this.meta.offset_layout)
    const sx = (w.x - this.camera.x) * scale + this.width / 2
    const sy = (w.y - this.camera.y) * scale + this.height / 2
    const corners = this.meta.orientation === 'flat' ? FLAT_CORNERS : POINTY_CORNERS

    ctx.beginPath()
    for (let i = 0; i < 6; i++) {
      const px = sx + corners[i][0] * scale
      const py = sy + corners[i][1] * scale
      if (i === 0) ctx.moveTo(px, py)
      else ctx.lineTo(px, py)
    }
    ctx.closePath()
    ctx.strokeStyle = color
    ctx.lineWidth = lineWidth
    ctx.stroke()
  }
}
