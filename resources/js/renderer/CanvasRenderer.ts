import type {
  LayerPayload,
  MapEdge,
  MapMeta,
  MapPath,
  MapPoint,
  MapSymbol,
  MapVertex,
  PathWaypoint,
} from '../types/map'
import type { ChunkStore } from '../editor/chunkStore'
import type { SelectionMask } from '../editor/selection'
import {
  CHUNK_SIZE,
  FLAT_CORNERS,
  POINTY_CORNERS,
  SQRT3,
  chunkKey,
  edgeWorldEndpoints,
  hexOffsetToWorld,
  mapWorldBounds,
  offsetToAxial,
  offsetToWorld,
  pickNearestEdge,
  pickNearestVertex,
  vertexWorldPosition,
  visibleOffsetRange,
  worldToOffset,
  type EdgePick,
  type OffsetCoord,
  type VertexPick,
  type WorldPoint,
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

export interface RenderLayerSpec {
  layer: LayerPayload
  opacity: number // 0..1
}

export interface FeatureVisibility {
  rivers: boolean
  borders: boolean
  roads: boolean
  vertices: boolean
  settlements: boolean
  labels: boolean
  riversOpacity: number
  bordersOpacity: number
  roadsOpacity: number
  verticesOpacity: number
  settlementsOpacity: number
  labelsOpacity: number
}

export interface FeatureScene {
  edges: readonly MapEdge[]
  vertices: readonly MapVertex[]
  points: readonly MapPoint[]
  paths: readonly MapPath[]
  symbols: readonly MapSymbol[]
  visibility: FeatureVisibility
}

type NumericRampKind =
  | 'none'
  | 'elevation'
  | 'hillshade'
  | 'slope'
  | 'local_relief'
  | 'temperature'
  | 'precipitation'
  | 'flow_accum'
  | 'drainage_basin'
  | 'drainage_dir'
  | 'coastal_proximity'
  | 'percent'
  | 'generic'

interface ColorPalette {
  cssByCode: Map<number, string>
  rgbaByCode: Map<number, number>
  defaultCss: string
  defaultRgba: number
  numericRamp: NumericRampKind
}

function packRgba(r: number, g: number, b: number): number {
  return (255 << 24) | ((b & 255) << 16) | ((g & 255) << 8) | (r & 255)
}

function rgbCss(r: number, g: number, b: number): string {
  return `rgb(${r & 255},${g & 255},${b & 255})`
}

function hexToPackedRgba(hex: string): number {
  const clean = hex.replace('#', '')
  const r = parseInt(clean.slice(0, 2), 16)
  const g = parseInt(clean.slice(2, 4), 16)
  const b = parseInt(clean.slice(4, 6), 16)
  return packRgba(Number.isNaN(r) ? 120 : r, Number.isNaN(g) ? 120 : g, Number.isNaN(b) ? 120 : b)
}

function lerpRgb(t: number, r0: number, g0: number, b0: number, r1: number, g1: number, b1: number): [number, number, number] {
  const u = Math.max(0, Math.min(1, t))
  return [
    Math.round(r0 + (r1 - r0) * u),
    Math.round(g0 + (g1 - g0) * u),
    Math.round(b0 + (b1 - b0) * u),
  ]
}

function elevationRgb(elev: number): [number, number, number] {
  if (elev < -1500) return [18, 52, 96]
  if (elev < -200) return [31, 83, 128]
  if (elev < -20) return [60, 141, 188]
  if (elev < 0) return [108, 188, 214]
  if (elev < 200) return [165, 214, 111]
  if (elev < 500) return [180, 196, 120]
  if (elev < 900) return [196, 178, 126]
  if (elev < 1400) return [152, 136, 116]
  if (elev < 1900) return [138, 132, 126]
  return [236, 242, 246]
}

function numericRgb(val: number, kind: NumericRampKind): [number, number, number] {
  if (kind === 'elevation') {
    return elevationRgb(val)
  }
  if (kind === 'hillshade') {
    const g = Math.max(0, Math.min(255, Math.round(val)))
    return [g, g, g]
  }
  if (kind === 'slope') {
    const t = Math.max(0, Math.min(1, val / 45))
    if (t < 0.5) return lerpRgb(t * 2, 34, 197, 94, 250, 204, 21)
    return lerpRgb((t - 0.5) * 2, 250, 204, 21, 220, 38, 38)
  }
  if (kind === 'local_relief') {
    const t = Math.max(0, Math.min(1, val / 1500))
    if (t < 0.5) return lerpRgb(t * 2, 30, 58, 138, 16, 185, 129)
    return lerpRgb((t - 0.5) * 2, 16, 185, 129, 245, 158, 11)
  }
  if (kind === 'temperature') {
    // Stored as 0.1 C (-300 = -30C, 350 = +35C)
    const t = Math.max(0, Math.min(1, (val + 200) / 550))
    if (t < 0.5) return lerpRgb(t * 2, 59, 130, 246, 134, 239, 172)
    return lerpRgb((t - 0.5) * 2, 134, 239, 172, 239, 68, 68)
  }
  if (kind === 'precipitation') {
    const t = Math.max(0, Math.min(1, val / 2500))
    if (t < 0.5) return lerpRgb(t * 2, 214, 188, 124, 94, 186, 145)
    return lerpRgb((t - 0.5) * 2, 94, 186, 145, 29, 78, 216)
  }
  if (kind === 'flow_accum') {
    if (val <= 0) return [18, 34, 54]
    const t = Math.max(0, Math.min(1, Math.log10(val + 1) / 3.5))
    if (t < 0.5) return lerpRgb(t * 2, 30, 58, 92, 56, 189, 248)
    return lerpRgb((t - 0.5) * 2, 56, 189, 248, 224, 242, 254)
  }
  if (kind === 'drainage_basin') {
    if (val <= 0) return [24, 56, 88]
    const h = ((Math.imul(val | 0, 2654435761) >>> 0) % 360) / 60
    const s = 0.55
    const v = 0.78
    const c = v * s
    const x = c * (1 - Math.abs((h % 2) - 1))
    const m = v - c
    let r = 0
    let g = 0
    let b = 0
    if (h < 1) [r, g, b] = [c, x, 0]
    else if (h < 2) [r, g, b] = [x, c, 0]
    else if (h < 3) [r, g, b] = [0, c, x]
    else if (h < 4) [r, g, b] = [0, x, c]
    else if (h < 5) [r, g, b] = [x, 0, c]
    else [r, g, b] = [c, 0, x]
    return [Math.round((r + m) * 255), Math.round((g + m) * 255), Math.round((b + m) * 255)]
  }
  if (kind === 'drainage_dir') {
    const dirPalette: [number, number, number][] = [
      [239, 68, 68],
      [245, 158, 11],
      [34, 197, 94],
      [6, 182, 212],
      [59, 130, 246],
      [168, 85, 247],
    ]
    if (val >= 0 && val < 6) return dirPalette[val | 0]
    return [30, 41, 59]
  }
  if (kind === 'coastal_proximity') {
    if (val <= 0) return [31, 83, 128]
    const t = Math.max(0, Math.min(1, val / 60))
    return lerpRgb(t, 45, 212, 191, 217, 119, 6)
  }
  if (kind === 'percent') {
    const t = Math.max(0, Math.min(1, val / 100))
    return lerpRgb(t, 168, 138, 102, 56, 161, 105)
  }
  // Generic continuous ramp (0..1000)
  const t = Math.max(0, Math.min(1, val / 1000))
  if (t < 0.5) return lerpRgb(t * 2, 30, 41, 59, 56, 189, 248)
  return lerpRgb((t - 0.5) * 2, 56, 189, 248, 250, 204, 21)
}

function buildPalette(layer: LayerPayload): ColorPalette {
  const cssByCode = new Map<number, string>()
  const rgbaByCode = new Map<number, number>()
  for (const c of layer.categories) {
    cssByCode.set(c.code, c.color_hex)
    rgbaByCode.set(c.code, hexToPackedRgba(c.color_hex))
  }

  let numericRamp: NumericRampKind = 'none'
  if (layer.categories.length === 0) {
    if (layer.slug === 'elevation') numericRamp = 'elevation'
    else if (layer.slug === 'hillshade') numericRamp = 'hillshade'
    else if (layer.slug === 'slope') numericRamp = 'slope'
    else if (layer.slug === 'local_relief') numericRamp = 'local_relief'
    else if (layer.slug === 'temperature') numericRamp = 'temperature'
    else if (layer.slug === 'precipitation') numericRamp = 'precipitation'
    else if (layer.slug === 'flow_accum') numericRamp = 'flow_accum'
    else if (layer.slug === 'drainage_basin') numericRamp = 'drainage_basin'
    else if (layer.slug === 'drainage_dir') numericRamp = 'drainage_dir'
    else if (layer.slug === 'coastal_proximity') numericRamp = 'coastal_proximity'
    else if (layer.unit === '%') numericRamp = 'percent'
    else numericRamp = 'generic'
  }

  const defaultCss =
    numericRamp !== 'none'
      ? rgbCss(...numericRgb(layer.default_value, numericRamp))
      : (cssByCode.get(layer.default_value) ?? '#6b7280')

  const defaultRgba =
    numericRamp !== 'none'
      ? packRgba(...numericRgb(layer.default_value, numericRamp))
      : hexToPackedRgba(defaultCss)

  return {
    cssByCode,
    rgbaByCode,
    defaultCss,
    defaultRgba,
    numericRamp,
  }
}

export class CanvasRenderer {
  private readonly canvas: HTMLCanvasElement
  private readonly ctx: CanvasRenderingContext2D
  private readonly meta: MapMeta
  private readonly store: ChunkStore
  private renderLayers: RenderLayerSpec[]
  private readonly palettesByLayer = new Map<number, ColorPalette>()
  private readonly tileCacheByLayer = new Map<number, Map<number, HTMLCanvasElement>>()
  private selectionMask: SelectionMask | null = null
  private selectionRevision = -1
  private readonly selectionTileCache = new Map<number, HTMLCanvasElement | null>()
  private previewHexes: readonly OffsetCoord[] | null = null
  private lassoPolygon: readonly WorldPoint[] | null = null
  private marqueeRect: { x0: number; y0: number; x1: number; y1: number } | null = null

  private featureScene: FeatureScene | null = null
  private readonly symbolImgCache = new Map<number, { svg: string; img: HTMLImageElement; ready: boolean }>()
  private readonly parsedPathCache = new Map<number, { raw: string; waypoints: PathWaypoint[] }>()
  private hoveredEdge: EdgePick | null = null
  private hoveredVertex: VertexPick | null = null
  private draftPathWaypoints: readonly PathWaypoint[] | null = null
  private selectedPointId: number | null = null

  private camera: CameraState = { x: 0, y: 0, scale: 16 }
  private width = 1
  private height = 1
  private dpr = 1
  private hovered: HexPick | null = null
  private selected: HexPick | null = null
  private brushPreviewRadius = 0
  private showOutlines = true
  private showLockOverlay = false
  private lockOverlayLayerId: number | null = null
  private dirty = true
  private rafId: number | null = null
  private lastFrameTs = 0
  private smoothFps = 60

  onFrameStats?: (stats: FrameStats) => void

  constructor(canvas: HTMLCanvasElement, meta: MapMeta, store: ChunkStore, initialLayers: RenderLayerSpec[]) {
    const ctx = canvas.getContext('2d', { alpha: false })
    if (!ctx) {
      throw new Error('Canvas 2D context unavailable')
    }
    this.canvas = canvas
    this.ctx = ctx
    this.meta = meta
    this.store = store
    this.renderLayers = initialLayers
    for (const spec of initialLayers) {
      this.palettesByLayer.set(spec.layer.id, buildPalette(spec.layer))
    }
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

  setRenderLayers(specs: RenderLayerSpec[], rebuildPalettes = false): void {
    this.renderLayers = specs
    for (const spec of specs) {
      if (rebuildPalettes || !this.palettesByLayer.has(spec.layer.id)) {
        this.palettesByLayer.set(spec.layer.id, buildPalette(spec.layer))
        if (rebuildPalettes) {
          this.tileCacheByLayer.delete(spec.layer.id)
        }
      }
    }
    this.requestRender()
  }

  setShowOutlines(show: boolean): void {
    this.showOutlines = show
    this.requestRender()
  }

  setLockOverlay(show: boolean, layerId: number | null): void {
    if (this.showLockOverlay === show && this.lockOverlayLayerId === layerId) return
    this.showLockOverlay = show
    this.lockOverlayLayerId = layerId
    this.requestRender()
  }

  setBrushPreviewRadius(radius: number): void {
    if (this.brushPreviewRadius === radius) return
    this.brushPreviewRadius = radius
    this.requestRender()
  }

  invalidateAllTiles(): void {
    this.tileCacheByLayer.clear()
    this.requestRender()
  }

  invalidateLayer(layerId: number): void {
    this.tileCacheByLayer.delete(layerId)
    this.requestRender()
  }

  invalidateTile(layerId: number, cx: number, cy: number): void {
    this.tileCacheByLayer.get(layerId)?.delete(chunkKey(cx, cy))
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

  setSelectionMask(mask: SelectionMask | null): void {
    this.selectionMask = mask
    this.selectionRevision = -1
    this.selectionTileCache.clear()
    this.requestRender()
  }

  invalidateSelection(): void {
    this.selectionRevision = -1
    this.selectionTileCache.clear()
    this.requestRender()
  }

  setPreviewHexes(hexes: readonly OffsetCoord[] | null): void {
    this.previewHexes = hexes
    this.requestRender()
  }

  setLassoPolygon(points: readonly WorldPoint[] | null): void {
    this.lassoPolygon = points
    this.requestRender()
  }

  setMarqueeRect(rect: { x0: number; y0: number; x1: number; y1: number } | null): void {
    this.marqueeRect = rect
    this.requestRender()
  }

  setFeatureScene(scene: FeatureScene): void {
    this.featureScene = scene
    this.syncSymbolImages(scene.symbols)
    this.requestRender()
  }

  setHoveredEdge(edge: EdgePick | null): void {
    if (
      this.hoveredEdge?.q === edge?.q &&
      this.hoveredEdge?.r === edge?.r &&
      this.hoveredEdge?.dir === edge?.dir
    ) {
      return
    }
    this.hoveredEdge = edge
    this.requestRender()
  }

  setHoveredVertex(vertex: VertexPick | null): void {
    if (
      this.hoveredVertex?.q === vertex?.q &&
      this.hoveredVertex?.r === vertex?.r &&
      this.hoveredVertex?.corner === vertex?.corner
    ) {
      return
    }
    this.hoveredVertex = vertex
    this.requestRender()
  }

  setDraftPathWaypoints(waypoints: readonly PathWaypoint[] | null): void {
    this.draftPathWaypoints = waypoints
    this.requestRender()
  }

  setSelectedPointId(id: number | null): void {
    if (this.selectedPointId === id) return
    this.selectedPointId = id
    this.requestRender()
  }

  pickEdge(screenX: number, screenY: number): EdgePick | null {
    const w = this.screenToWorld(screenX, screenY)
    return pickNearestEdge(w.x, w.y, this.meta.offset_layout, this.meta.cols, this.meta.rows)
  }

  pickVertex(screenX: number, screenY: number): VertexPick | null {
    const w = this.screenToWorld(screenX, screenY)
    return pickNearestVertex(w.x, w.y, this.meta.offset_layout, this.meta.cols, this.meta.rows)
  }

  pickPoint(screenX: number, screenY: number): MapPoint | null {
    if (!this.featureScene || !this.featureScene.visibility.settlements) return null
    const scale = this.camera.scale
    const halfW = this.width / 2
    const halfH = this.height / 2
    const hitRadius = Math.max(12, Math.min(24, scale * 0.65))
    let best: MapPoint | null = null
    let bestDist = hitRadius
    for (const pt of this.featureScene.points) {
      const w = hexOffsetToWorld(pt.q, pt.r, pt.offset_x, pt.offset_y, this.meta.offset_layout)
      const sx = (w.x - this.camera.x) * scale + halfW
      const sy = (w.y - this.camera.y) * scale + halfH
      const d = Math.hypot(screenX - sx, screenY - sy)
      if (d < bestDist) {
        bestDist = d
        best = pt
      }
    }
    return best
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
    this.tileCacheByLayer.clear()
    this.selectionTileCache.clear()
  }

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

  private effectiveLayerStack(): RenderLayerSpec[] {
    if (this.renderLayers.length === 0) return []
    // Filter out ungenerated derived layers (e.g. hillshade with 0 chunks) when other layers exist.
    let candidates = this.renderLayers.filter((s) => s.opacity > 0.001)
    if (candidates.length > 1) {
      const filtered = candidates.filter(
        (s) => s.layer.kind !== 'derived' || this.store.hasChunksForLayer(s.layer.id)
      )
      if (filtered.length > 0) {
        candidates = filtered
      }
    }
    // Skip any layers completely occluded by a 100% opaque non-multiply layer above them.
    let startIdx = 0
    for (let i = candidates.length - 1; i >= 0; i--) {
      if (candidates[i].opacity >= 0.999 && candidates[i].layer.slug !== 'hillshade') {
        startIdx = i
        break
      }
    }
    return candidates.slice(startIdx)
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
    ctx.globalAlpha = 1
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

    const stack = this.effectiveLayerStack()
    let lod: FrameStats['lod'] = 'vector'
    if (this.camera.scale < 4.5) {
      lod = 'bitmap'
      for (let i = 0; i < stack.length; i++) {
        const spec = stack[i]
        ctx.globalCompositeOperation = spec.layer.slug === 'hillshade' && i > 0 ? 'multiply' : 'source-over'
        ctx.globalAlpha = spec.opacity
        this.renderBitmapChunks(spec.layer, range.col0, range.col1, range.row0, range.row1)
      }
    } else {
      lod = this.camera.scale >= 12 ? 'detail' : 'vector'
      for (let i = 0; i < stack.length; i++) {
        const spec = stack[i]
        const isTop = i === stack.length - 1
        ctx.globalCompositeOperation = spec.layer.slug === 'hillshade' && i > 0 ? 'multiply' : 'source-over'
        ctx.globalAlpha = spec.opacity
        this.renderVectorHexes(spec.layer, range.col0, range.col1, range.row0, range.row1, isTop)
      }
    }
    ctx.globalCompositeOperation = 'source-over'
    ctx.globalAlpha = 1

    // Passes 5-8: First-class vector features (rivers, paths/roads, borders, vertices, SVG symbols, labels)
    if (this.featureScene) {
      this.renderFeatures(this.featureScene)
    }

    // Pass 10: Lock overlay, selection mask, tool previews, and hover/inspected hex highlighting
    if (this.showLockOverlay && this.lockOverlayLayerId !== null) {
      this.renderLockOverlay(this.lockOverlayLayerId, range.col0, range.col1, range.row0, range.row1)
    }

    if (this.selectionMask && !this.selectionMask.isEmpty()) {
      if (this.camera.scale < 4.5) {
        this.renderSelectionBitmap(range.col0, range.col1, range.row0, range.row1)
      } else {
        this.renderSelectionVector(range.col0, range.col1, range.row0, range.row1)
      }
    }

    if (this.previewHexes && this.previewHexes.length > 0) {
      this.drawPreviewHexes(this.previewHexes)
    }

    if (this.lassoPolygon && this.lassoPolygon.length >= 2) {
      this.drawLassoPolygon(this.lassoPolygon)
    }

    if (this.marqueeRect) {
      this.drawMarqueeRect(this.marqueeRect)
    }

    if (this.hovered) {
      this.drawHexOutline(this.hovered.col, this.hovered.row, 'rgba(255,255,255,0.85)', 1.75)
      if (this.brushPreviewRadius > 0) {
        this.drawBrushPreview(this.hovered.col, this.hovered.row, this.brushPreviewRadius)
      }
    }
    if (this.selected) {
      this.drawHexOutline(this.selected.col, this.selected.row, '#38bdf8', 2.5)
    }

    if (this.hoveredEdge) {
      this.drawEdgeHighlight(this.hoveredEdge)
    }
    if (this.hoveredVertex) {
      this.drawVertexHighlight(this.hoveredVertex)
    }
    if (this.draftPathWaypoints && this.draftPathWaypoints.length > 0) {
      this.drawDraftPath(this.draftPathWaypoints)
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

  private getOrBuildTile(layer: LayerPayload, cx: number, cy: number): HTMLCanvasElement {
    let layerTiles = this.tileCacheByLayer.get(layer.id)
    if (!layerTiles) {
      layerTiles = new Map()
      this.tileCacheByLayer.set(layer.id, layerTiles)
    }
    const key = chunkKey(cx, cy)
    const cached = layerTiles.get(key)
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

    const chunk = this.store.getChunk(layer.id, cx, cy)
    let palette = this.palettesByLayer.get(layer.id)
    if (!palette) {
      palette = buildPalette(layer)
      this.palettesByLayer.set(layer.id, palette)
    }

    if (!chunk) {
      pixels.fill(palette.defaultRgba)
    } else if (palette.numericRamp !== 'none') {
      const ramp = palette.numericRamp
      for (let lr = 0; lr < h; lr++) {
        const srcRow = lr << 6
        const dstRow = lr * w
        for (let lc = 0; lc < w; lc++) {
          const [r, g, b] = numericRgb(chunk[srcRow | lc], ramp)
          pixels[dstRow + lc] = packRgba(r, g, b)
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
    layerTiles.set(key, tile)
    return tile
  }

  private renderBitmapChunks(layer: LayerPayload, col0: number, col1: number, row0: number, row1: number): void {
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
        const tile = this.getOrBuildTile(layer, cx, cy)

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

  private renderVectorHexes(
    layer: LayerPayload,
    col0: number,
    col1: number,
    row0: number,
    row1: number,
    drawDecor: boolean
  ): void {
    const ctx = this.ctx
    const scale = this.camera.scale
    const halfW = this.width / 2
    const halfH = this.height / 2
    const camX = this.camera.x
    const camY = this.camera.y
    const layout = this.meta.offset_layout
    const corners = this.meta.orientation === 'flat' ? FLAT_CORNERS : POINTY_CORNERS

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

    const drawOutline = drawDecor && this.showOutlines && scale >= 12
    const drawCoords = drawDecor && scale >= 30
    const layerId = layer.id
    let palette = this.palettesByLayer.get(layerId)
    if (!palette) {
      palette = buildPalette(layer)
      this.palettesByLayer.set(layerId, palette)
    }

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
        let color: string
        if (palette.numericRamp !== 'none') {
          const [r, g, b] = numericRgb(val, palette.numericRamp)
          color = rgbCss(r, g, b)
        } else {
          color = palette.cssByCode.get(val) ?? palette.defaultCss
        }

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

  private drawBrushPreview(col: number, row: number, radius: number): void {
    const ctx = this.ctx
    const scale = this.camera.scale
    const w = offsetToWorld(col, row, this.meta.offset_layout)
    const sx = (w.x - this.camera.x) * scale + this.width / 2
    const sy = (w.y - this.camera.y) * scale + this.height / 2
    const pxRadius = (radius + 0.5) * SQRT3 * scale

    ctx.save()
    ctx.beginPath()
    ctx.arc(sx, sy, pxRadius, 0, Math.PI * 2)
    ctx.strokeStyle = 'rgba(56, 189, 248, 0.9)'
    ctx.lineWidth = 1.5
    ctx.setLineDash([5, 4])
    ctx.stroke()
    ctx.restore()
  }

  private getOrBuildSelectionTile(cx: number, cy: number): HTMLCanvasElement | null {
    const mask = this.selectionMask
    if (!mask) return null
    if (this.selectionRevision !== mask.revision) {
      this.selectionTileCache.clear()
      this.selectionRevision = mask.revision
    }

    const key = chunkKey(cx, cy)
    if (this.selectionTileCache.has(key)) {
      return this.selectionTileCache.get(key) ?? null
    }

    const colBase = cx * CHUNK_SIZE
    const rowBase = cy * CHUNK_SIZE
    const w = Math.min(CHUNK_SIZE, this.meta.cols - colBase)
    const h = Math.min(CHUNK_SIZE, this.meta.rows - rowBase)
    const cols = this.meta.cols
    const bits = mask.bits

    let hasAny = false
    for (let lr = 0; lr < h && !hasAny; lr++) {
      const rowOff = (rowBase + lr) * cols + colBase
      for (let lc = 0; lc < w; lc++) {
        if (bits[rowOff + lc] === 1) {
          hasAny = true
          break
        }
      }
    }

    if (!hasAny) {
      this.selectionTileCache.set(key, null)
      return null
    }

    const tile = document.createElement('canvas')
    tile.width = w
    tile.height = h
    const tctx = tile.getContext('2d')!
    const img = tctx.createImageData(w, h)
    const pixels = new Uint32Array(img.data.buffer)
    // Semi-transparent sky-400 (#38bdf8 at alpha 135) in little-endian ABGR.
    const selRgba = (135 << 24) | (248 << 16) | (189 << 8) | 56

    for (let lr = 0; lr < h; lr++) {
      const rowOff = (rowBase + lr) * cols + colBase
      const dstRow = lr * w
      for (let lc = 0; lc < w; lc++) {
        if (bits[rowOff + lc] === 1) {
          pixels[dstRow + lc] = selRgba
        }
      }
    }

    tctx.putImageData(img, 0, 0)
    this.selectionTileCache.set(key, tile)
    return tile
  }

  private renderSelectionBitmap(col0: number, col1: number, row0: number, row1: number): void {
    const mask = this.selectionMask
    const bounds = mask?.bounds
    if (!mask || !bounds) return

    const c0 = Math.max(col0, bounds.minCol)
    const c1 = Math.min(col1, bounds.maxCol)
    const r0 = Math.max(row0, bounds.minRow)
    const r1 = Math.min(row1, bounds.maxRow)
    if (c0 > c1 || r0 > r1) return

    const cx0 = c0 >> 6
    const cx1 = c1 >> 6
    const cy0 = r0 >> 6
    const cy1 = r1 >> 6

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
        const tile = this.getOrBuildSelectionTile(cx, cy)
        if (!tile) continue
        const colBase = cx * CHUNK_SIZE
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

  private renderSelectionVector(col0: number, col1: number, row0: number, row1: number): void {
    const mask = this.selectionMask
    const bounds = mask?.bounds
    if (!mask || !bounds) return

    const c0 = Math.max(col0, bounds.minCol)
    const c1 = Math.min(col1, bounds.maxCol)
    const r0 = Math.max(row0, bounds.minRow)
    const r1 = Math.min(row1, bounds.maxRow)
    if (c0 > c1 || r0 > r1) return

    const ctx = this.ctx
    const scale = this.camera.scale
    const halfW = this.width / 2
    const halfH = this.height / 2
    const camX = this.camera.x
    const camY = this.camera.y
    const layout = this.meta.offset_layout
    const corners = this.meta.orientation === 'flat' ? FLAT_CORNERS : POINTY_CORNERS
    const cols = this.meta.cols
    const bits = mask.bits

    const dx0 = corners[0][0] * scale
    const dy0 = corners[0][1] * scale
    const dx1 = corners[1][0] * scale
    const dy1 = corners[1][1] * scale
    const dx2 = corners[2][0] * scale
    const dy2 = corners[2][1] * scale
    const dx3 = corners[3][0] * scale
    const dy3 = corners[3][1] * scale
    const dx4 = corners[4][0] * scale
    const dy4 = corners[4][1] * scale
    const dx5 = corners[5][0] * scale
    const dy5 = corners[5][1] * scale

    ctx.beginPath()
    let any = false
    for (let row = r0; row <= r1; row++) {
      const rowOff = row * cols
      for (let col = c0; col <= c1; col++) {
        if (bits[rowOff + col] !== 1) continue
        any = true
        const w = offsetToWorld(col, row, layout)
        const sx = (w.x - camX) * scale + halfW
        const sy = (w.y - camY) * scale + halfH
        ctx.moveTo(sx + dx0, sy + dy0)
        ctx.lineTo(sx + dx1, sy + dy1)
        ctx.lineTo(sx + dx2, sy + dy2)
        ctx.lineTo(sx + dx3, sy + dy3)
        ctx.lineTo(sx + dx4, sy + dy4)
        ctx.lineTo(sx + dx5, sy + dy5)
        ctx.closePath()
      }
    }
    if (!any) return

    ctx.fillStyle = 'rgba(56, 189, 248, 0.28)'
    ctx.fill()
    if (scale >= 8) {
      ctx.strokeStyle = 'rgba(125, 211, 252, 0.85)'
      ctx.lineWidth = Math.max(1, scale * 0.06)
      ctx.stroke()
    }
  }

  private drawPreviewHexes(hexes: readonly OffsetCoord[]): void {
    const ctx = this.ctx
    const scale = this.camera.scale
    const halfW = this.width / 2
    const halfH = this.height / 2
    const camX = this.camera.x
    const camY = this.camera.y
    const layout = this.meta.offset_layout
    const corners = this.meta.orientation === 'flat' ? FLAT_CORNERS : POINTY_CORNERS

    ctx.beginPath()
    for (let i = 0; i < hexes.length; i++) {
      const { col, row } = hexes[i]
      const w = offsetToWorld(col, row, layout)
      const sx = (w.x - camX) * scale + halfW
      const sy = (w.y - camY) * scale + halfH
      for (let c = 0; c < 6; c++) {
        const px = sx + corners[c][0] * scale
        const py = sy + corners[c][1] * scale
        if (c === 0) ctx.moveTo(px, py)
        else ctx.lineTo(px, py)
      }
      ctx.closePath()
    }
    ctx.fillStyle = 'rgba(250, 204, 21, 0.32)'
    ctx.fill()
    if (scale >= 6) {
      ctx.strokeStyle = 'rgba(250, 204, 21, 0.9)'
      ctx.lineWidth = Math.max(1, scale * 0.06)
      ctx.stroke()
    }
  }

  private drawLassoPolygon(points: readonly WorldPoint[]): void {
    const ctx = this.ctx
    const scale = this.camera.scale
    const halfW = this.width / 2
    const halfH = this.height / 2
    const camX = this.camera.x
    const camY = this.camera.y

    ctx.save()
    ctx.beginPath()
    for (let i = 0; i < points.length; i++) {
      const sx = (points[i].x - camX) * scale + halfW
      const sy = (points[i].y - camY) * scale + halfH
      if (i === 0) ctx.moveTo(sx, sy)
      else ctx.lineTo(sx, sy)
    }
    ctx.closePath()
    ctx.fillStyle = 'rgba(56, 189, 248, 0.14)'
    ctx.fill()
    ctx.strokeStyle = '#38bdf8'
    ctx.lineWidth = 1.5
    ctx.setLineDash([5, 4])
    ctx.stroke()
    ctx.restore()
  }

  private drawMarqueeRect(rect: { x0: number; y0: number; x1: number; y1: number }): void {
    const ctx = this.ctx
    const scale = this.camera.scale
    const halfW = this.width / 2
    const halfH = this.height / 2
    const camX = this.camera.x
    const camY = this.camera.y

    const sx0 = (rect.x0 - camX) * scale + halfW
    const sy0 = (rect.y0 - camY) * scale + halfH
    const sx1 = (rect.x1 - camX) * scale + halfW
    const sy1 = (rect.y1 - camY) * scale + halfH

    const x = Math.min(sx0, sx1)
    const y = Math.min(sy0, sy1)
    const w = Math.abs(sx1 - sx0)
    const h = Math.abs(sy1 - sy0)

    ctx.save()
    ctx.fillStyle = 'rgba(56, 189, 248, 0.14)'
    ctx.fillRect(x, y, w, h)
    ctx.strokeStyle = '#38bdf8'
    ctx.lineWidth = 1.5
    ctx.setLineDash([5, 4])
    ctx.strokeRect(x, y, w, h)
    ctx.restore()
  }

  private syncSymbolImages(symbols: readonly MapSymbol[]): void {
    for (const sym of symbols) {
      const existing = this.symbolImgCache.get(sym.id)
      if (existing && existing.svg === sym.svg_content) continue
      const img = new Image()
      const entry = { svg: sym.svg_content, img, ready: false }
      this.symbolImgCache.set(sym.id, entry)
      img.onload = () => {
        entry.ready = true
        this.requestRender()
      }
      img.src = `data:image/svg+xml;charset=utf-8,${encodeURIComponent(sym.svg_content)}`
    }
  }

  private getPathWaypoints(p: MapPath): PathWaypoint[] {
    const cached = this.parsedPathCache.get(p.id)
    if (cached && cached.raw === p.waypoints_json) return cached.waypoints
    try {
      const parsed = JSON.parse(p.waypoints_json) as PathWaypoint[]
      const list = Array.isArray(parsed) ? parsed : []
      this.parsedPathCache.set(p.id, { raw: p.waypoints_json, waypoints: list })
      return list
    } catch {
      return []
    }
  }

  private renderFeatures(scene: FeatureScene): void {
    const ctx = this.ctx
    const scale = this.camera.scale
    const halfW = this.width / 2
    const halfH = this.height / 2
    const camX = this.camera.x
    const camY = this.camera.y
    const layout = this.meta.offset_layout
    const vis = scene.visibility

    const toScreenX = (wx: number) => (wx - camX) * scale + halfW
    const toScreenY = (wy: number) => (wy - camY) * scale + halfH

    // Pass 5a: Rivers (canonical edges with kind === 'river')
    if (vis.rivers && vis.riversOpacity > 0.001 && scene.edges.length > 0) {
      ctx.save()
      ctx.globalAlpha = vis.riversOpacity
      ctx.lineCap = 'round'
      ctx.lineJoin = 'round'
      for (const edge of scene.edges) {
        if (edge.kind !== 'river') continue
        const [a, b] = edgeWorldEndpoints(edge.q, edge.r, edge.dir, layout)
        const ax = toScreenX(a.x)
        const ay = toScreenY(a.y)
        const bx = toScreenX(b.x)
        const by = toScreenY(b.y)
        if (Math.max(ax, bx) < -30 || Math.min(ax, bx) > this.width + 30) continue
        if (Math.max(ay, by) < -30 || Math.min(ay, by) > this.height + 30) continue

        const baseW = Math.max(1.5, scale * 0.14 * Math.max(0.5, edge.width))
        // Subtle dark casing + vivid river core
        ctx.strokeStyle = 'rgba(12, 74, 110, 0.85)'
        ctx.lineWidth = baseW + 1.5
        ctx.beginPath()
        ctx.moveTo(ax, ay)
        ctx.lineTo(bx, by)
        ctx.stroke()

        ctx.strokeStyle = '#38bdf8'
        ctx.lineWidth = baseW
        ctx.beginPath()
        ctx.moveTo(ax, ay)
        ctx.lineTo(bx, by)
        ctx.stroke()
      }
      ctx.restore()
    }

    // Pass 5b: Paths (roads, trade_route, trail)
    if (vis.roads && vis.roadsOpacity > 0.001 && scene.paths.length > 0) {
      ctx.save()
      ctx.globalAlpha = vis.roadsOpacity
      ctx.lineCap = 'round'
      ctx.lineJoin = 'round'
      for (const path of scene.paths) {
        const wps = this.getPathWaypoints(path)
        if (wps.length < 2) continue
        ctx.beginPath()
        for (let i = 0; i < wps.length; i++) {
          const w = hexOffsetToWorld(wps[i].q, wps[i].r, wps[i].offset_x, wps[i].offset_y, layout)
          const sx = toScreenX(w.x)
          const sy = toScreenY(w.y)
          if (i === 0) ctx.moveTo(sx, sy)
          else ctx.lineTo(sx, sy)
        }
        const lw = Math.max(1.25, scale * (path.kind === 'trade_route' ? 0.13 : path.kind === 'road' ? 0.1 : 0.07))
        if (path.kind === 'trail') {
          ctx.setLineDash([Math.max(3, scale * 0.2), Math.max(3, scale * 0.18)])
          ctx.strokeStyle = '#d6d3d1'
          ctx.lineWidth = lw
          ctx.stroke()
          ctx.setLineDash([])
        } else if (path.kind === 'trade_route') {
          ctx.setLineDash([Math.max(6, scale * 0.35), Math.max(4, scale * 0.2)])
          ctx.strokeStyle = '#18181b'
          ctx.lineWidth = lw + 1.5
          ctx.stroke()
          ctx.strokeStyle = '#fbbf24'
          ctx.lineWidth = lw
          ctx.stroke()
          ctx.setLineDash([])
        } else {
          ctx.setLineDash([])
          ctx.strokeStyle = '#292524'
          ctx.lineWidth = lw + 1.5
          ctx.stroke()
          ctx.strokeStyle = '#d97706'
          ctx.lineWidth = lw
          ctx.stroke()
        }
      }
      ctx.restore()
    }

    // Pass 6a: Borders, Walls, Cliffs (canonical edges with kind !== 'river')
    if (vis.borders && vis.bordersOpacity > 0.001 && scene.edges.length > 0) {
      ctx.save()
      ctx.globalAlpha = vis.bordersOpacity
      ctx.lineCap = 'round'
      for (const edge of scene.edges) {
        if (edge.kind === 'river') continue
        const [a, b] = edgeWorldEndpoints(edge.q, edge.r, edge.dir, layout)
        const ax = toScreenX(a.x)
        const ay = toScreenY(a.y)
        const bx = toScreenX(b.x)
        const by = toScreenY(b.y)
        if (Math.max(ax, bx) < -30 || Math.min(ax, bx) > this.width + 30) continue
        if (Math.max(ay, by) < -30 || Math.min(ay, by) > this.height + 30) continue

        const lw = Math.max(1.5, scale * 0.12 * Math.max(0.5, edge.width))
        if (edge.kind === 'wall') {
          ctx.setLineDash([])
          ctx.strokeStyle = '#18181b'
          ctx.lineWidth = lw + 2
          ctx.beginPath()
          ctx.moveTo(ax, ay)
          ctx.lineTo(bx, by)
          ctx.stroke()
          ctx.strokeStyle = '#e4e4e7'
          ctx.lineWidth = lw
          ctx.beginPath()
          ctx.moveTo(ax, ay)
          ctx.lineTo(bx, by)
          ctx.stroke()
        } else if (edge.kind === 'cliff') {
          ctx.setLineDash([Math.max(2, scale * 0.12), Math.max(2, scale * 0.1)])
          ctx.strokeStyle = '#78350f'
          ctx.lineWidth = lw + 1
          ctx.beginPath()
          ctx.moveTo(ax, ay)
          ctx.lineTo(bx, by)
          ctx.stroke()
          ctx.setLineDash([])
        } else {
          // Political border
          ctx.setLineDash([Math.max(5, scale * 0.28), Math.max(3, scale * 0.16)])
          ctx.strokeStyle = '#f43f5e'
          ctx.lineWidth = lw
          ctx.beginPath()
          ctx.moveTo(ax, ay)
          ctx.lineTo(bx, by)
          ctx.stroke()
          ctx.setLineDash([])
        }
      }
      ctx.restore()
    }

    // Pass 6b: Canonical Vertices (junctions, outlets, markers)
    if (vis.vertices && vis.verticesOpacity > 0.001 && scene.vertices.length > 0 && scale >= 3) {
      ctx.save()
      ctx.globalAlpha = vis.verticesOpacity
      const r = Math.max(2.5, Math.min(7, scale * 0.18))
      for (const v of scene.vertices) {
        const pos = vertexWorldPosition(v.q, v.r, v.corner, layout)
        const sx = toScreenX(pos.x)
        const sy = toScreenY(pos.y)
        if (sx < -20 || sx > this.width + 20 || sy < -20 || sy > this.height + 20) continue

        ctx.beginPath()
        ctx.arc(sx, sy, r, 0, Math.PI * 2)
        ctx.fillStyle = v.kind === 'junction' ? '#38bdf8' : v.kind === 'outlet' ? '#2dd4bf' : '#f59e0b'
        ctx.fill()
        ctx.strokeStyle = '#09090b'
        ctx.lineWidth = 1.5
        ctx.stroke()
      }
      ctx.restore()
    }

    // Pass 7: SVG Symbols (Points / Settlements)
    const symbolMap = new Map<number, MapSymbol>()
    for (const sym of scene.symbols) {
      symbolMap.set(sym.id, sym)
    }

    if (vis.settlements && vis.settlementsOpacity > 0.001 && scene.points.length > 0) {
      ctx.save()
      ctx.globalAlpha = vis.settlementsOpacity
      for (const pt of scene.points) {
        const w = hexOffsetToWorld(pt.q, pt.r, pt.offset_x, pt.offset_y, layout)
        const sx = toScreenX(w.x)
        const sy = toScreenY(w.y)
        if (sx < -40 || sx > this.width + 40 || sy < -40 || sy > this.height + 40) continue

        const sym = pt.symbol_id !== null ? symbolMap.get(pt.symbol_id) : undefined
        const cached = pt.symbol_id !== null ? this.symbolImgCache.get(pt.symbol_id) : undefined
        const iconSize = Math.max(10, Math.min(48, scale * 0.95 * (sym?.default_scale ?? 1)))

        if (cached && cached.ready && sym) {
          ctx.drawImage(
            cached.img,
            sx - iconSize * sym.anchor_x,
            sy - iconSize * sym.anchor_y,
            iconSize,
            iconSize
          )
        } else {
          ctx.beginPath()
          ctx.arc(sx, sy, Math.max(3, iconSize * 0.25), 0, Math.PI * 2)
          ctx.fillStyle = '#fef3c7'
          ctx.fill()
          ctx.strokeStyle = '#18181b'
          ctx.lineWidth = 1.75
          ctx.stroke()
        }

        if (this.selectedPointId === pt.id) {
          ctx.beginPath()
          ctx.arc(sx, sy, iconSize * 0.62, 0, Math.PI * 2)
          ctx.strokeStyle = '#38bdf8'
          ctx.lineWidth = 2
          ctx.stroke()
        }
      }
      ctx.restore()
    }

    // Pass 8: Labels (Points, and named rivers/roads at detail zoom)
    if (vis.labels && vis.labelsOpacity > 0.001 && scale >= 4) {
      ctx.save()
      ctx.globalAlpha = vis.labelsOpacity
      const fontSize = Math.max(9, Math.min(14, Math.round(scale * 0.42)))
      ctx.font = `600 ${fontSize}px ui-sans-serif, system-ui, -apple-system, sans-serif`
      ctx.textAlign = 'center'
      ctx.textBaseline = 'top'
      ctx.lineJoin = 'round'

      if (vis.settlements) {
        for (const pt of scene.points) {
          if (!pt.name) continue
          const w = hexOffsetToWorld(pt.q, pt.r, pt.offset_x, pt.offset_y, layout)
          const sx = toScreenX(w.x)
          const sy = toScreenY(w.y)
          if (sx < -80 || sx > this.width + 80 || sy < -40 || sy > this.height + 40) continue
          const yOff = Math.max(7, Math.min(26, scale * 0.52))
          ctx.strokeStyle = 'rgba(9, 9, 11, 0.92)'
          ctx.lineWidth = 3.2
          ctx.strokeText(pt.name, sx, sy + yOff)
          ctx.fillStyle = '#fafafa'
          ctx.fillText(pt.name, sx, sy + yOff)
        }
      }

      if (scale >= 12) {
        ctx.font = `italic 500 ${Math.max(9, fontSize - 1)}px ui-sans-serif, system-ui, sans-serif`
        ctx.textBaseline = 'middle'
        if (vis.roads) {
          for (const path of scene.paths) {
            if (!path.name) continue
            const wps = this.getPathWaypoints(path)
            if (wps.length < 2) continue
            const mid = wps[Math.floor(wps.length / 2)]
            const w = hexOffsetToWorld(mid.q, mid.r, mid.offset_x, mid.offset_y, layout)
            const sx = toScreenX(w.x)
            const sy = toScreenY(w.y) - 10
            if (sx < -80 || sx > this.width + 80 || sy < -40 || sy > this.height + 40) continue
            ctx.strokeStyle = 'rgba(9, 9, 11, 0.9)'
            ctx.lineWidth = 3
            ctx.strokeText(path.name, sx, sy)
            ctx.fillStyle = '#fcd34d'
            ctx.fillText(path.name, sx, sy)
          }
        }
      }
      ctx.restore()
    }
  }

  private drawEdgeHighlight(edge: EdgePick): void {
    const ctx = this.ctx
    const scale = this.camera.scale
    const halfW = this.width / 2
    const halfH = this.height / 2
    const ax = (edge.a.x - this.camera.x) * scale + halfW
    const ay = (edge.a.y - this.camera.y) * scale + halfH
    const bx = (edge.b.x - this.camera.x) * scale + halfW
    const by = (edge.b.y - this.camera.y) * scale + halfH

    ctx.save()
    ctx.strokeStyle = '#facc15'
    ctx.lineWidth = Math.max(3, scale * 0.2)
    ctx.lineCap = 'round'
    ctx.beginPath()
    ctx.moveTo(ax, ay)
    ctx.lineTo(bx, by)
    ctx.stroke()
    ctx.restore()
  }

  private drawVertexHighlight(vertex: VertexPick): void {
    const ctx = this.ctx
    const scale = this.camera.scale
    const halfW = this.width / 2
    const halfH = this.height / 2
    const sx = (vertex.pos.x - this.camera.x) * scale + halfW
    const sy = (vertex.pos.y - this.camera.y) * scale + halfH

    ctx.save()
    ctx.beginPath()
    ctx.arc(sx, sy, Math.max(5, Math.min(10, scale * 0.25)), 0, Math.PI * 2)
    ctx.fillStyle = 'rgba(250, 204, 21, 0.35)'
    ctx.fill()
    ctx.strokeStyle = '#facc15'
    ctx.lineWidth = 2
    ctx.stroke()
    ctx.restore()
  }

  private drawDraftPath(waypoints: readonly PathWaypoint[]): void {
    const ctx = this.ctx
    const scale = this.camera.scale
    const halfW = this.width / 2
    const halfH = this.height / 2
    const layout = this.meta.offset_layout

    ctx.save()
    ctx.strokeStyle = '#fbbf24'
    ctx.lineWidth = Math.max(2, scale * 0.12)
    ctx.setLineDash([6, 4])
    ctx.beginPath()
    for (let i = 0; i < waypoints.length; i++) {
      const w = hexOffsetToWorld(waypoints[i].q, waypoints[i].r, waypoints[i].offset_x, waypoints[i].offset_y, layout)
      const sx = (w.x - this.camera.x) * scale + halfW
      const sy = (w.y - this.camera.y) * scale + halfH
      if (i === 0) ctx.moveTo(sx, sy)
      else ctx.lineTo(sx, sy)
    }
    ctx.stroke()
    ctx.setLineDash([])

    for (const wp of waypoints) {
      const w = hexOffsetToWorld(wp.q, wp.r, wp.offset_x, wp.offset_y, layout)
      const sx = (w.x - this.camera.x) * scale + halfW
      const sy = (w.y - this.camera.y) * scale + halfH
      ctx.beginPath()
      ctx.arc(sx, sy, 4, 0, Math.PI * 2)
      ctx.fillStyle = '#fef3c7'
      ctx.fill()
      ctx.strokeStyle = '#18181b'
      ctx.lineWidth = 1.5
      ctx.stroke()
    }
    ctx.restore()
  }

  private renderLockOverlay(layerId: number, col0: number, col1: number, row0: number, row1: number): void {
    const ctx = this.ctx
    const scale = this.camera.scale
    const halfW = this.width / 2
    const halfH = this.height / 2
    const corners = this.meta.orientation === 'flat' ? FLAT_CORNERS : POINTY_CORNERS
    const layout = this.meta.offset_layout

    const cx0 = col0 >> 6
    const cx1 = col1 >> 6
    const cy0 = row0 >> 6
    const cy1 = row1 >> 6

    ctx.save()
    ctx.fillStyle = 'rgba(245, 158, 11, 0.28)'
    ctx.strokeStyle = 'rgba(251, 191, 36, 0.85)'
    ctx.lineWidth = Math.max(1, Math.min(2, scale * 0.08))

    for (let cy = cy0; cy <= cy1; cy++) {
      const rStart = Math.max(row0, cy * CHUNK_SIZE)
      const rEnd = Math.min(row1, (cy + 1) * CHUNK_SIZE - 1)
      for (let cx = cx0; cx <= cx1; cx++) {
        const mask = this.store.getLockMask(layerId, cx, cy)
        if (!mask) continue
        const cStart = Math.max(col0, cx * CHUNK_SIZE)
        const cEnd = Math.min(col1, (cx + 1) * CHUNK_SIZE - 1)
        for (let row = rStart; row <= rEnd; row++) {
          const lr = (row & 63) << 6
          for (let col = cStart; col <= cEnd; col++) {
            const localIdx = lr | (col & 63)
            if ((mask[localIdx >> 3] & (1 << (localIdx & 7))) === 0) continue
            const pt = offsetToWorld(col, row, layout)
            const sx = (pt.x - this.camera.x) * scale + halfW
            const sy = (pt.y - this.camera.y) * scale + halfH
            if (scale < 4.5) {
              const s = Math.max(2, scale * 1.5)
              ctx.fillRect(sx - s * 0.5, sy - s * 0.5, s, s)
            } else {
              ctx.beginPath()
              ctx.moveTo(sx + corners[0][0] * scale, sy + corners[0][1] * scale)
              for (let k = 1; k < 6; k++) {
                ctx.lineTo(sx + corners[k][0] * scale, sy + corners[k][1] * scale)
              }
              ctx.closePath()
              ctx.fill()
              ctx.stroke()
            }
          }
        }
      }
    }
    ctx.restore()
  }
}
