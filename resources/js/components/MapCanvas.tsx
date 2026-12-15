import { forwardRef, useEffect, useImperativeHandle, useRef, useState } from 'react'
import { isDenseStorageType, type ChunkStore } from '../editor/chunkStore'
import {
  axialToOffset,
  hexDisk,
  hexLine,
  hexRect,
  offsetToAxial,
  offsetToWorld,
  visibleOffsetRange,
  worldToHexOffset,
  type CanonicalEdge,
  type CanonicalVertex,
  type OffsetCoord,
  type WorldPoint,
} from '../editor/hexMath'
import { StrokeDiffBuilder, type HistoryCommand, type TouchedChunk } from '../editor/history'
import {
  applySculptBrushStamp,
  sculptAlongPath,
  type SculptFalloff,
  type SculptMode,
} from '../editor/elevationSculpt'
import { floodFill, paintHexList } from '../editor/operations'
import type { SelectionMask, SelectionMode } from '../editor/selection'
import {
  CanvasRenderer,
  type BenchmarkReport,
  type FeatureScene,
  type FrameStats,
  type HexPick,
  type RenderLayerSpec,
} from '../renderer/CanvasRenderer'
import type { LayerPayload, MapMeta, MapPoint, PathWaypoint } from '../types/map'

export type EditorToolId =
  | 'select'
  | 'pencil'
  | 'brush'
  | 'fill'
  | 'line'
  | 'rect'
  | 'erase'
  | 'sample'
  | 'elevate'
  | 'river'
  | 'border'
  | 'vertex'
  | 'road'
  | 'point'
  | 'measure'
export type SelectSubMode = 'hex' | 'box' | 'lasso' | 'contiguous'

export interface MapCanvasHandle {
  fitToViewport: () => void
  zoomBy: (factor: number) => void
  invalidateAllTiles: () => void
  invalidateLayer: (layerId: number) => void
  invalidateChunks: (chunks: readonly TouchedChunk[]) => void
  invalidateSelection: () => void
  requestRender: () => void
  refreshPalettes: () => void
  runBenchmark: (seedMs: number) => Promise<BenchmarkReport>
}

interface MapCanvasProps {
  meta: MapMeta
  store: ChunkStore
  selectionMask: SelectionMask
  activeLayer: LayerPayload
  elevationLayer: LayerPayload | null
  renderLayers: RenderLayerSpec[]
  activeTool: EditorToolId
  selectSubMode: SelectSubMode
  sculptMode: SculptMode
  sculptStrength: number
  sculptFalloff: SculptFalloff
  sculptAutoLock: boolean
  showLockOverlay: boolean
  brushRadius: number
  rectOutlineOnly: boolean
  paintValue: number
  showOutlines: boolean
  featureScene: FeatureScene
  draftPathWaypoints: readonly PathWaypoint[]
  selectedHex: HexPick | null
  selectedPointId: number | null
  onHover: (pick: HexPick | null) => void
  onSelect: (pick: HexPick | null) => void
  onSelectionChange: () => void
  onSample: (value: number, pick: HexPick) => void
  onCommitCommand: (command: HistoryCommand, changedCount: number) => void
  onLockedAttempt: () => void
  onStats: (stats: FrameStats) => void
  onEdgeAction: (edge: CanonicalEdge, remove: boolean) => void
  onVertexAction: (vertex: CanonicalVertex, remove: boolean) => void
  onRoadWaypointAdd: (waypoint: PathWaypoint) => void
  onRoadFinish: () => void
  onPointClick: (pick: HexPick, offsetX: number, offsetY: number, hitPoint: MapPoint | null) => void
}

function selectionModeFromEvent(e: PointerEvent): SelectionMode {
  if (e.shiftKey) return 'add'
  if (e.altKey) return 'subtract'
  return 'replace'
}

export const MapCanvas = forwardRef<MapCanvasHandle, MapCanvasProps>(function MapCanvas(
  {
    meta,
    store,
    selectionMask,
    activeLayer,
    elevationLayer,
    renderLayers,
    activeTool,
    selectSubMode,
    sculptMode,
    sculptStrength,
    sculptFalloff,
    sculptAutoLock,
    showLockOverlay,
    brushRadius,
    rectOutlineOnly,
    paintValue,
    showOutlines,
    featureScene,
    draftPathWaypoints,
    selectedHex,
    selectedPointId,
    onHover,
    onSelect,
    onSelectionChange,
    onSample,
    onCommitCommand,
    onLockedAttempt,
    onStats,
    onEdgeAction,
    onVertexAction,
    onRoadWaypointAdd,
    onRoadFinish,
    onPointClick,
  },
  ref
) {
  const containerRef = useRef<HTMLDivElement>(null)
  const canvasRef = useRef<HTMLCanvasElement>(null)
  const rendererRef = useRef<CanvasRenderer | null>(null)
  const [panning, setPanning] = useState(false)
  const [spaceHeld, setSpaceHeld] = useState(false)

  // Keep latest mutable props/callbacks in refs so canvas event listeners never tear down on React state updates.
  const stateRef = useRef({
    activeLayer,
    elevationLayer,
    renderLayers,
    activeTool,
    selectSubMode,
    sculptMode,
    sculptStrength,
    sculptFalloff,
    sculptAutoLock,
    brushRadius,
    rectOutlineOnly,
    paintValue,
    spaceHeld,
    featureScene,
    onHover,
    onSelect,
    onSelectionChange,
    onSample,
    onCommitCommand,
    onLockedAttempt,
    onStats,
    onEdgeAction,
    onVertexAction,
    onRoadWaypointAdd,
    onRoadFinish,
    onPointClick,
  })
  stateRef.current = {
    activeLayer,
    elevationLayer,
    renderLayers,
    activeTool,
    selectSubMode,
    sculptMode,
    sculptStrength,
    sculptFalloff,
    sculptAutoLock,
    brushRadius,
    rectOutlineOnly,
    paintValue,
    spaceHeld,
    featureScene,
    onHover,
    onSelect,
    onSelectionChange,
    onSample,
    onCommitCommand,
    onLockedAttempt,
    onStats,
    onEdgeAction,
    onVertexAction,
    onRoadWaypointAdd,
    onRoadFinish,
    onPointClick,
  }

  useImperativeHandle(ref, () => ({
    fitToViewport: () => rendererRef.current?.fitToViewport(),
    zoomBy: (factor: number) => {
      const container = containerRef.current
      if (!container || !rendererRef.current) return
      rendererRef.current.zoomAt(container.clientWidth / 2, container.clientHeight / 2, factor)
    },
    invalidateAllTiles: () => rendererRef.current?.invalidateAllTiles(),
    invalidateLayer: (layerId: number) => rendererRef.current?.invalidateLayer(layerId),
    invalidateChunks: (chunks: readonly TouchedChunk[]) => {
      const r = rendererRef.current
      if (!r) return
      for (let i = 0; i < chunks.length; i++) {
        r.invalidateTile(chunks[i].layerId, chunks[i].cx, chunks[i].cy)
      }
      r.requestRender()
    },
    invalidateSelection: () => rendererRef.current?.invalidateSelection(),
    requestRender: () => rendererRef.current?.requestRender(),
    refreshPalettes: () => rendererRef.current?.setRenderLayers(stateRef.current.renderLayers, true),
    runBenchmark: async (seedMs: number) => {
      if (!rendererRef.current) {
        throw new Error('Renderer not initialized')
      }
      return rendererRef.current.runBenchmark(seedMs)
    },
  }))

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.code === 'Space' && !e.repeat) {
        const tag = (e.target as HTMLElement | null)?.tagName
        if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return
        setSpaceHeld(true)
      }
    }
    const onKeyUp = (e: KeyboardEvent) => {
      if (e.code === 'Space') {
        setSpaceHeld(false)
      }
    }
    const onBlur = () => setSpaceHeld(false)
    window.addEventListener('keydown', onKeyDown)
    window.addEventListener('keyup', onKeyUp)
    window.addEventListener('blur', onBlur)
    return () => {
      window.removeEventListener('keydown', onKeyDown)
      window.removeEventListener('keyup', onKeyUp)
      window.removeEventListener('blur', onBlur)
    }
  }, [])

  useEffect(() => {
    const container = containerRef.current
    const canvas = canvasRef.current
    if (!container || !canvas) return

    const renderer = new CanvasRenderer(canvas, meta, store, stateRef.current.renderLayers)
    renderer.setSelectionMask(selectionMask)
    renderer.setFeatureScene(stateRef.current.featureScene)
    rendererRef.current = renderer

    let lastStatsEmit = 0
    renderer.onFrameStats = (stats) => {
      const now = performance.now()
      if (now - lastStatsEmit > 100) {
        lastStatsEmit = now
        stateRef.current.onStats(stats)
      }
    }

    renderer.resize(container.clientWidth, container.clientHeight)
    renderer.fitToViewport()

    const ro = new ResizeObserver((entries) => {
      for (const entry of entries) {
        renderer.resize(entry.contentRect.width, entry.contentRect.height)
      }
    })
    ro.observe(container)

    const onWheel = (e: WheelEvent) => {
      e.preventDefault()
      const rect = canvas.getBoundingClientRect()
      const sx = e.clientX - rect.left
      const sy = e.clientY - rect.top
      const factor = Math.exp(-e.deltaY * 0.0018)
      renderer.zoomAt(sx, sy, factor)
    }

    const onContextMenu = (e: MouseEvent) => {
      e.preventDefault()
    }

    type DragMode =
      | 'none'
      | 'pan'
      | 'paint'
      | 'sculpt-brush'
      | 'sculpt-path'
      | 'line'
      | 'rect'
      | 'select-hex'
      | 'select-box'
      | 'select-lasso'
      | 'edge-draw'
    let mode: DragMode = 'none'
    let didDrag = false
    let startX = 0
    let startY = 0
    let lastX = 0
    let lastY = 0
    let lastHoverEmit = 0
    let lastPaintHex: HexPick | null = null
    let lastEdgeKey: string | null = null
    let edgeRemoveMode = false
    let strokeBuilder: StrokeDiffBuilder | null = null
    let strokeLabel = 'Paint'
    let sculptFlattenTarget = 0
    let sculptStrokeSeed = 1337
    let sculptEndHex: HexPick | null = null

    let shapeStartHex: HexPick | null = null
    let shapePreviewHexes: OffsetCoord[] = []
    let activeSelectMode: SelectionMode = 'replace'
    let selectStartWorld: WorldPoint | null = null
    let lassoPoints: WorldPoint[] = []
    let lastSelectHex: HexPick | null = null

    const computeLineHexes = (a: HexPick, b: HexPick): OffsetCoord[] => {
      const axialA = offsetToAxial(a.col, a.row, meta.offset_layout)
      const axialB = offsetToAxial(b.col, b.row, meta.offset_layout)
      const line = hexLine(axialA, axialB)
      const out: OffsetCoord[] = []
      for (let i = 0; i < line.length; i++) {
        const off = axialToOffset(line[i].q, line[i].r, meta.offset_layout)
        if (off.col >= 0 && off.col < meta.cols && off.row >= 0 && off.row < meta.rows) {
          out.push(off)
        }
      }
      return out
    }

    const applyStamp = (centerCol: number, centerRow: number, radius: number, value: number): number => {
      const layer = stateRef.current.activeLayer
      const hexes = hexDisk(
        centerCol,
        centerRow,
        radius,
        meta.cols,
        meta.rows,
        meta.offset_layout,
        meta.wrap_x,
        meta.wrap_y
      )
      const constrain = !selectionMask.isEmpty()
      let changed = 0
      for (let i = 0; i < hexes.length; i++) {
        const h = hexes[i]
        if (constrain && !selectionMask.has(h.col, h.row)) continue
        const before = store.getValue(layer.id, h.col, h.row)
        if (before === value) continue
        const touched = store.setValue(layer.id, h.col, h.row, value)
        if (touched) {
          strokeBuilder?.record(h.col, h.row, before, value)
          renderer.invalidateTile(layer.id, touched.cx, touched.cy)
          changed++
        }
      }
      if (changed > 0) {
        renderer.requestRender()
      }
      return changed
    }

    const paintToPick = (pick: HexPick) => {
      const { activeTool: tool, activeLayer: layer, brushRadius: radius, paintValue: value } = stateRef.current
      const stampRadius = tool === 'brush' || tool === 'erase' ? (tool === 'erase' ? Math.max(0, radius - 1) : radius) : 0
      const targetVal = tool === 'erase' ? layer.default_value : value

      if (!lastPaintHex) {
        applyStamp(pick.col, pick.row, stampRadius, targetVal)
        lastPaintHex = pick
        return
      }

      if (lastPaintHex.col === pick.col && lastPaintHex.row === pick.row) {
        return
      }

      const a = offsetToAxial(lastPaintHex.col, lastPaintHex.row, meta.offset_layout)
      const b = offsetToAxial(pick.col, pick.row, meta.offset_layout)
      const line = hexLine(a, b)
      for (let i = 1; i < line.length; i++) {
        const off = axialToOffset(line[i].q, line[i].r, meta.offset_layout)
        if (off.col >= 0 && off.col < meta.cols && off.row >= 0 && off.row < meta.rows) {
          applyStamp(off.col, off.row, stampRadius, targetVal)
        }
      }
      lastPaintHex = pick
    }

    const sculptToPick = (pick: HexPick) => {
      const {
        elevationLayer: elevLayer,
        sculptMode: sMode,
        sculptStrength: strength,
        sculptFalloff: falloff,
        sculptAutoLock: autoLock,
        brushRadius: radius,
      } = stateRef.current
      if (!elevLayer || !strokeBuilder || sMode === 'ridge' || sMode === 'valley') return

      const stampAt = (col: number, row: number) => {
        const touched = applySculptBrushStamp(
          store,
          elevLayer,
          col,
          row,
          {
            mode: sMode,
            radius,
            strength,
            falloff,
            targetElevation: sculptFlattenTarget,
            layout: meta.offset_layout,
            wrapX: meta.wrap_x,
            wrapY: meta.wrap_y,
            mask: selectionMask,
            autoLock,
            respectLocks: !autoLock,
            strokeSeed: sculptStrokeSeed,
          },
          strokeBuilder!
        )
        for (let i = 0; i < touched.length; i++) {
          renderer.invalidateTile(touched[i].layerId, touched[i].cx, touched[i].cy)
        }
        if (touched.length > 0) {
          renderer.requestRender()
        }
      }

      if (!lastPaintHex) {
        stampAt(pick.col, pick.row)
        lastPaintHex = pick
        return
      }
      if (lastPaintHex.col === pick.col && lastPaintHex.row === pick.row) return

      const a = offsetToAxial(lastPaintHex.col, lastPaintHex.row, meta.offset_layout)
      const b = offsetToAxial(pick.col, pick.row, meta.offset_layout)
      const line = hexLine(a, b)
      for (let i = 1; i < line.length; i++) {
        const off = axialToOffset(line[i].q, line[i].r, meta.offset_layout)
        if (off.col >= 0 && off.col < meta.cols && off.row >= 0 && off.row < meta.rows) {
          stampAt(off.col, off.row)
        }
      }
      lastPaintHex = pick
    }

    const onPointerDown = (e: PointerEvent) => {
      if (e.button !== 0 && e.button !== 1 && e.button !== 2) return
      const rect = canvas.getBoundingClientRect()
      const sx = e.clientX - rect.left
      const sy = e.clientY - rect.top
      const {
        activeTool: tool,
        selectSubMode: subMode,
        activeLayer: layer,
        spaceHeld: isSpace,
        paintValue: value,
        rectOutlineOnly: outlineOnly,
      } = stateRef.current

      // Middle click, right click, Space+drag, or Measure tool always pans.
      if (e.button === 1 || e.button === 2 || isSpace || tool === 'measure') {
        mode = 'pan'
        didDrag = false
        startX = lastX = e.clientX
        startY = lastY = e.clientY
        canvas.setPointerCapture(e.pointerId)
        return
      }

      // Eyedropper
      if (tool === 'sample') {
        const pick = renderer.pickHex(sx, sy)
        if (pick) {
          const sampled = store.getValue(layer.id, pick.col, pick.row)
          renderer.setSelected(pick)
          stateRef.current.onSelect(pick)
          stateRef.current.onSample(sampled, pick)
        }
        return
      }

      // Select tools
      if (tool === 'select') {
        activeSelectMode = selectionModeFromEvent(e)
        const pick = renderer.pickHex(sx, sy)

        if (subMode === 'contiguous') {
          if (pick) {
            renderer.setSelected(pick)
            stateRef.current.onSelect(pick)
            selectionMask.selectContiguous(
              store,
              layer.id,
              pick.col,
              pick.row,
              meta.offset_layout,
              meta.wrap_x,
              meta.wrap_y,
              activeSelectMode
            )
            renderer.invalidateSelection()
            stateRef.current.onSelectionChange()
          }
          return
        }

        if (subMode === 'box') {
          mode = 'select-box'
          didDrag = false
          startX = e.clientX
          startY = e.clientY
          selectStartWorld = renderer.screenToWorld(sx, sy)
          renderer.setMarqueeRect({
            x0: selectStartWorld.x,
            y0: selectStartWorld.y,
            x1: selectStartWorld.x,
            y1: selectStartWorld.y,
          })
          canvas.setPointerCapture(e.pointerId)
          return
        }

        if (subMode === 'lasso') {
          mode = 'select-lasso'
          didDrag = false
          startX = e.clientX
          startY = e.clientY
          const w = renderer.screenToWorld(sx, sy)
          lassoPoints = [w]
          renderer.setLassoPolygon(lassoPoints)
          canvas.setPointerCapture(e.pointerId)
          return
        }

        // Default: hex select (click to inspect/select, drag to paint-select hexes)
        mode = 'select-hex'
        didDrag = false
        startX = e.clientX
        startY = e.clientY
        lastSelectHex = pick
        canvas.setPointerCapture(e.pointerId)
        if (pick) {
          renderer.setSelected(pick)
          stateRef.current.onSelect(pick)
          selectionMask.applyHexes([{ col: pick.col, row: pick.row }], activeSelectMode)
          renderer.invalidateSelection()
          stateRef.current.onSelectionChange()
        } else if (activeSelectMode === 'replace') {
          renderer.setSelected(null)
          stateRef.current.onSelect(null)
          if (selectionMask.clear()) {
            renderer.invalidateSelection()
            stateRef.current.onSelectionChange()
          }
        }
        return
      }

      // Feature tools: River & Border (canonical edges)
      if (tool === 'river' || tool === 'border') {
        const edgePick = renderer.pickEdge(sx, sy)
        if (!edgePick) return
        mode = 'edge-draw'
        edgeRemoveMode = e.altKey
        lastEdgeKey = `${edgePick.q},${edgePick.r},${edgePick.dir}`
        renderer.setHoveredEdge(edgePick)
        stateRef.current.onEdgeAction({ q: edgePick.q, r: edgePick.r, dir: edgePick.dir }, edgeRemoveMode)
        canvas.setPointerCapture(e.pointerId)
        return
      }

      // Feature tool: Vertex (canonical corner)
      if (tool === 'vertex') {
        const vertexPick = renderer.pickVertex(sx, sy)
        if (!vertexPick) return
        renderer.setHoveredVertex(vertexPick)
        stateRef.current.onVertexAction({ q: vertexPick.q, r: vertexPick.r, corner: vertexPick.corner }, e.altKey)
        return
      }

      // Feature tool: Road / Path (click hexes to add waypoints)
      if (tool === 'road') {
        const pick = renderer.pickHex(sx, sy)
        if (!pick) return
        const w = renderer.screenToWorld(sx, sy)
        const off = worldToHexOffset(w.x, w.y, pick.col, pick.row, meta.offset_layout)
        stateRef.current.onRoadWaypointAdd({
          q: pick.q,
          r: pick.r,
          offset_x: Math.round(off.offset_x * 100) / 100,
          offset_y: Math.round(off.offset_y * 100) / 100,
        })
        return
      }

      // Feature tool: Point / Settlement (click to place or select existing)
      if (tool === 'point') {
        const hitPt = renderer.pickPoint(sx, sy)
        const pick = renderer.pickHex(sx, sy)
        if (!pick) return
        const w = renderer.screenToWorld(sx, sy)
        const off = worldToHexOffset(w.x, w.y, pick.col, pick.row, meta.offset_layout)
        renderer.setSelected(pick)
        stateRef.current.onSelect(pick)
        stateRef.current.onPointClick(
          pick,
          Math.round(off.offset_x * 100) / 100,
          Math.round(off.offset_y * 100) / 100,
          hitPt
        )
        return
      }

      // Elevation sculpting tools (always target the Elevation layer)
      if (tool === 'elevate') {
        const { elevationLayer: elevLayer, sculptMode: sMode } = stateRef.current
        if (!elevLayer || elevLayer.is_locked) {
          stateRef.current.onLockedAttempt()
          return
        }
        const pick = renderer.pickHex(sx, sy)
        if (!pick) return

        if (sMode === 'ridge' || sMode === 'valley') {
          mode = 'sculpt-path'
          shapeStartHex = pick
          sculptEndHex = pick
          shapePreviewHexes = [{ col: pick.col, row: pick.row }]
          renderer.setPreviewHexes(shapePreviewHexes)
          canvas.setPointerCapture(e.pointerId)
          return
        }

        mode = 'sculpt-brush'
        lastPaintHex = null
        sculptFlattenTarget = store.getValue(elevLayer.id, pick.col, pick.row)
        sculptStrokeSeed = (Date.now() & 0xffff) ^ (pick.col * 31 + pick.row * 17)
        strokeBuilder = new StrokeDiffBuilder(elevLayer.id, elevLayer.storage_type, meta.cols)
        strokeLabel = `Sculpt (${sMode})`
        canvas.setPointerCapture(e.pointerId)
        renderer.setHovered(pick)
        sculptToPick(pick)
        return
      }

      // Mutating tools require an unlocked dense layer.
      if (layer.is_locked || !isDenseStorageType(layer.storage_type)) {
        stateRef.current.onLockedAttempt()
        return
      }

      // Flood Fill
      if (tool === 'fill') {
        const pick = renderer.pickHex(sx, sy)
        if (!pick) return
        const res = floodFill(
          store,
          layer,
          pick.col,
          pick.row,
          value,
          meta.offset_layout,
          meta.wrap_x,
          meta.wrap_y,
          selectionMask
        )
        if (res.command) {
          for (let i = 0; i < res.touchedChunks.length; i++) {
            const c = res.touchedChunks[i]
            renderer.invalidateTile(c.layerId, c.cx, c.cy)
          }
          renderer.requestRender()
          stateRef.current.onCommitCommand(res.command, res.changedCount)
        }
        return
      }

      // Line or Rectangle shape tools
      if (tool === 'line' || tool === 'rect') {
        const pick = renderer.pickHex(sx, sy)
        if (!pick) return
        mode = tool
        shapeStartHex = pick
        shapePreviewHexes =
          tool === 'line'
            ? [{ col: pick.col, row: pick.row }]
            : hexRect(pick.col, pick.row, pick.col, pick.row, meta.cols, meta.rows, outlineOnly)
        renderer.setPreviewHexes(shapePreviewHexes)
        canvas.setPointerCapture(e.pointerId)
        return
      }

      // Pencil, Brush, Eraser
      mode = 'paint'
      lastPaintHex = null
      strokeBuilder = new StrokeDiffBuilder(layer.id, layer.storage_type, meta.cols)
      strokeLabel = tool === 'erase' ? 'Erase' : tool === 'pencil' ? 'Pencil' : 'Brush Stroke'
      canvas.setPointerCapture(e.pointerId)

      const pick = renderer.pickHex(sx, sy)
      if (pick) {
        renderer.setHovered(pick)
        paintToPick(pick)
      }
    }

    const onPointerMove = (e: PointerEvent) => {
      const rect = canvas.getBoundingClientRect()
      const sx = e.clientX - rect.left
      const sy = e.clientY - rect.top

      if (mode === 'pan') {
        const dx = e.clientX - lastX
        const dy = e.clientY - lastY
        lastX = e.clientX
        lastY = e.clientY
        if (!didDrag && Math.hypot(e.clientX - startX, e.clientY - startY) > 4) {
          didDrag = true
          setPanning(true)
        }
        if (didDrag) {
          renderer.panBy(dx, dy)
          return
        }
      }

      if (mode === 'select-box' && selectStartWorld) {
        if (!didDrag && Math.hypot(e.clientX - startX, e.clientY - startY) > 3) {
          didDrag = true
        }
        const cur = renderer.screenToWorld(sx, sy)
        renderer.setMarqueeRect({
          x0: selectStartWorld.x,
          y0: selectStartWorld.y,
          x1: cur.x,
          y1: cur.y,
        })
        return
      }

      if (mode === 'select-lasso') {
        if (!didDrag && Math.hypot(e.clientX - startX, e.clientY - startY) > 3) {
          didDrag = true
        }
        const cur = renderer.screenToWorld(sx, sy)
        const prev = lassoPoints[lassoPoints.length - 1]
        if (!prev || Math.hypot(cur.x - prev.x, cur.y - prev.y) > 0.35) {
          lassoPoints.push(cur)
          renderer.setLassoPolygon(lassoPoints)
        }
        return
      }

      const pick = renderer.pickHex(sx, sy)
      renderer.setHovered(pick)

      const curTool = stateRef.current.activeTool
      if (curTool === 'river' || curTool === 'border') {
        const edgePick = renderer.pickEdge(sx, sy)
        renderer.setHoveredEdge(edgePick)
        renderer.setHoveredVertex(null)
        if (mode === 'edge-draw' && edgePick) {
          const key = `${edgePick.q},${edgePick.r},${edgePick.dir}`
          if (key !== lastEdgeKey) {
            lastEdgeKey = key
            stateRef.current.onEdgeAction({ q: edgePick.q, r: edgePick.r, dir: edgePick.dir }, edgeRemoveMode)
          }
        }
      } else if (curTool === 'vertex') {
        renderer.setHoveredEdge(null)
        renderer.setHoveredVertex(renderer.pickVertex(sx, sy))
      } else {
        renderer.setHoveredEdge(null)
        renderer.setHoveredVertex(null)
      }

      if (mode === 'paint' && pick) {
        paintToPick(pick)
      } else if (mode === 'sculpt-brush' && pick) {
        sculptToPick(pick)
      } else if (mode === 'sculpt-path' && shapeStartHex && pick) {
        sculptEndHex = pick
        shapePreviewHexes = computeLineHexes(shapeStartHex, pick)
        renderer.setPreviewHexes(shapePreviewHexes)
      } else if (mode === 'line' && shapeStartHex && pick) {
        shapePreviewHexes = computeLineHexes(shapeStartHex, pick)
        renderer.setPreviewHexes(shapePreviewHexes)
      } else if (mode === 'rect' && shapeStartHex && pick) {
        shapePreviewHexes = hexRect(
          shapeStartHex.col,
          shapeStartHex.row,
          pick.col,
          pick.row,
          meta.cols,
          meta.rows,
          stateRef.current.rectOutlineOnly
        )
        renderer.setPreviewHexes(shapePreviewHexes)
      } else if (mode === 'select-hex' && pick) {
        if (!lastSelectHex || lastSelectHex.col !== pick.col || lastSelectHex.row !== pick.row) {
          const line = lastSelectHex ? computeLineHexes(lastSelectHex, pick) : [{ col: pick.col, row: pick.row }]
          const dragMode: SelectionMode = activeSelectMode === 'subtract' ? 'subtract' : 'add'
          selectionMask.applyHexes(line, dragMode)
          lastSelectHex = pick
          renderer.invalidateSelection()
          stateRef.current.onSelectionChange()
        }
      }

      const now = performance.now()
      if (now - lastHoverEmit > 32) {
        lastHoverEmit = now
        stateRef.current.onHover(pick)
      }
    }

    const onPointerUp = (e: PointerEvent) => {
      if (mode === 'none') return
      const prevMode = mode
      mode = 'none'

      if (canvas.hasPointerCapture(e.pointerId)) {
        canvas.releasePointerCapture(e.pointerId)
      }
      setPanning(false)

      if (prevMode === 'paint' || prevMode === 'sculpt-brush') {
        lastPaintHex = null
        const cmd = strokeBuilder?.build(strokeLabel) ?? null
        strokeBuilder = null
        if (cmd) {
          stateRef.current.onCommitCommand(cmd, cmd.diffs[0].indices.length)
        }
        return
      }

      if (prevMode === 'sculpt-path') {
        const start = shapeStartHex
        const end = sculptEndHex ?? shapeStartHex
        shapeStartHex = null
        sculptEndHex = null
        shapePreviewHexes = []
        renderer.setPreviewHexes(null)

        const {
          elevationLayer: elevLayer,
          sculptMode: sMode,
          sculptStrength: strength,
          sculptAutoLock: autoLock,
          brushRadius: radius,
        } = stateRef.current
        if (start && end && elevLayer && (sMode === 'ridge' || sMode === 'valley')) {
          const res = sculptAlongPath(store, elevLayer, start, end, {
            mode: sMode,
            width: Math.max(2, radius + 2),
            amplitude: Math.max(100, strength * 4),
            roughness: 0.35,
            wrapX: meta.wrap_x,
            mask: selectionMask,
            autoLock,
            respectLocks: !autoLock,
            seed: (Date.now() & 0xffff) ^ (start.col * 19 + end.row * 37),
          })
          if (res.command) {
            for (let i = 0; i < res.touchedChunks.length; i++) {
              const c = res.touchedChunks[i]
              renderer.invalidateTile(c.layerId, c.cx, c.cy)
            }
            renderer.requestRender()
            stateRef.current.onCommitCommand(res.command, res.changedCount)
          }
        }
        return
      }

      if (prevMode === 'line' || prevMode === 'rect') {
        const hexes = shapePreviewHexes
        shapeStartHex = null
        shapePreviewHexes = []
        renderer.setPreviewHexes(null)

        if (hexes.length > 0) {
          const { activeLayer: layer, paintValue: value } = stateRef.current
          const label = prevMode === 'line' ? `Line (${hexes.length} hexes)` : `Rectangle (${hexes.length} hexes)`
          const res = paintHexList(store, layer, hexes, value, label, selectionMask)
          if (res.command) {
            for (let i = 0; i < res.touchedChunks.length; i++) {
              const c = res.touchedChunks[i]
              renderer.invalidateTile(c.layerId, c.cx, c.cy)
            }
            renderer.requestRender()
            stateRef.current.onCommitCommand(res.command, res.changedCount)
          }
        }
        return
      }

      if (prevMode === 'select-box') {
        const start = selectStartWorld
        selectStartWorld = null
        renderer.setMarqueeRect(null)
        const rect = canvas.getBoundingClientRect()
        const end = renderer.screenToWorld(e.clientX - rect.left, e.clientY - rect.top)
        if (!didDrag) {
          const pick = renderer.pickHex(e.clientX - rect.left, e.clientY - rect.top)
          renderer.setSelected(pick)
          stateRef.current.onSelect(pick)
          if (pick) {
            selectionMask.applyHexes([{ col: pick.col, row: pick.row }], activeSelectMode)
          } else if (activeSelectMode === 'replace') {
            selectionMask.clear()
          }
          renderer.invalidateSelection()
          stateRef.current.onSelectionChange()
          return
        }
        if (start) {
          const minX = Math.min(start.x, end.x)
          const maxX = Math.max(start.x, end.x)
          const minY = Math.min(start.y, end.y)
          const maxY = Math.max(start.y, end.y)
          const range = visibleOffsetRange(minX, minY, maxX, maxY, meta.cols, meta.rows, meta.orientation)
          const matched: OffsetCoord[] = []
          for (let row = range.row0; row <= range.row1; row++) {
            for (let col = range.col0; col <= range.col1; col++) {
              const w = offsetToWorld(col, row, meta.offset_layout)
              if (w.x >= minX && w.x <= maxX && w.y >= minY && w.y <= maxY) {
                matched.push({ col, row })
              }
            }
          }
          selectionMask.applyHexes(matched, activeSelectMode)
          renderer.invalidateSelection()
          stateRef.current.onSelectionChange()
        }
        return
      }

      if (prevMode === 'select-lasso') {
        const poly = lassoPoints
        lassoPoints = []
        renderer.setLassoPolygon(null)
        if (!didDrag || poly.length < 3) {
          const rect = canvas.getBoundingClientRect()
          const pick = renderer.pickHex(e.clientX - rect.left, e.clientY - rect.top)
          renderer.setSelected(pick)
          stateRef.current.onSelect(pick)
          if (pick) {
            selectionMask.applyHexes([{ col: pick.col, row: pick.row }], activeSelectMode)
          } else if (activeSelectMode === 'replace') {
            selectionMask.clear()
          }
          renderer.invalidateSelection()
          stateRef.current.onSelectionChange()
          return
        }
        selectionMask.selectPolygon(poly, meta.offset_layout, meta.orientation, activeSelectMode)
        renderer.invalidateSelection()
        stateRef.current.onSelectionChange()
        return
      }

      if (prevMode === 'edge-draw') {
        lastEdgeKey = null
        return
      }

      if (prevMode === 'select-hex') {
        lastSelectHex = null
        return
      }

      if (prevMode === 'pan' && !didDrag && e.button === 0) {
        const rect = canvas.getBoundingClientRect()
        const pick = renderer.pickHex(e.clientX - rect.left, e.clientY - rect.top)
        renderer.setSelected(pick)
        stateRef.current.onSelect(pick)
      }
    }

    const onPointerLeave = () => {
      if (mode === 'none') {
        renderer.setHovered(null)
        renderer.setHoveredEdge(null)
        renderer.setHoveredVertex(null)
        stateRef.current.onHover(null)
      }
    }

    const onDoubleClick = () => {
      if (stateRef.current.activeTool === 'road') {
        stateRef.current.onRoadFinish()
      }
    }

    canvas.addEventListener('wheel', onWheel, { passive: false })
    canvas.addEventListener('contextmenu', onContextMenu)
    canvas.addEventListener('pointerdown', onPointerDown)
    canvas.addEventListener('pointermove', onPointerMove)
    canvas.addEventListener('pointerup', onPointerUp)
    canvas.addEventListener('pointercancel', onPointerUp)
    canvas.addEventListener('pointerleave', onPointerLeave)
    canvas.addEventListener('dblclick', onDoubleClick)

    return () => {
      ro.disconnect()
      canvas.removeEventListener('wheel', onWheel)
      canvas.removeEventListener('contextmenu', onContextMenu)
      canvas.removeEventListener('pointerdown', onPointerDown)
      canvas.removeEventListener('pointermove', onPointerMove)
      canvas.removeEventListener('pointerup', onPointerUp)
      canvas.removeEventListener('pointercancel', onPointerUp)
      canvas.removeEventListener('pointerleave', onPointerLeave)
      canvas.removeEventListener('dblclick', onDoubleClick)
      renderer.destroy()
      rendererRef.current = null
    }
  }, [meta, store, selectionMask])

  useEffect(() => {
    rendererRef.current?.setRenderLayers(renderLayers, false)
  }, [renderLayers])

  useEffect(() => {
    rendererRef.current?.setShowOutlines(showOutlines)
  }, [showOutlines])

  useEffect(() => {
    rendererRef.current?.setLockOverlay(showLockOverlay, activeLayer.id)
  }, [showLockOverlay, activeLayer.id])

  useEffect(() => {
    rendererRef.current?.setFeatureScene(featureScene)
  }, [featureScene])

  useEffect(() => {
    rendererRef.current?.setDraftPathWaypoints(draftPathWaypoints.length > 0 ? draftPathWaypoints : null)
  }, [draftPathWaypoints])

  useEffect(() => {
    rendererRef.current?.setSelected(selectedHex)
  }, [selectedHex])

  useEffect(() => {
    rendererRef.current?.setSelectedPointId(selectedPointId)
  }, [selectedPointId])

  useEffect(() => {
    const previewR =
      activeTool === 'brush'
        ? brushRadius
        : activeTool === 'erase'
          ? Math.max(0, brushRadius - 1)
          : activeTool === 'elevate' && sculptMode !== 'ridge' && sculptMode !== 'valley'
            ? brushRadius
            : 0
    rendererRef.current?.setBrushPreviewRadius(previewR)
  }, [activeTool, brushRadius, sculptMode])

  const cursorClass = panning
    ? 'cursor-grabbing'
    : spaceHeld
      ? 'cursor-grab'
      : activeTool === 'select' && selectSubMode === 'hex'
        ? 'cursor-default'
        : 'cursor-crosshair'

  return (
    <div ref={containerRef} className={`relative h-full w-full overflow-hidden bg-zinc-950 ${cursorClass}`}>
      <canvas ref={canvasRef} className="block h-full w-full" />
    </div>
  )
})
