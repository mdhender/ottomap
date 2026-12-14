import { forwardRef, useEffect, useImperativeHandle, useRef, useState } from 'react'
import { isDenseStorageType, type ChunkStore } from '../editor/chunkStore'
import { axialToOffset, hexDisk, hexLine, offsetToAxial } from '../editor/hexMath'
import {
  CanvasRenderer,
  type BenchmarkReport,
  type FrameStats,
  type HexPick,
  type RenderLayerSpec,
} from '../renderer/CanvasRenderer'
import type { LayerPayload, MapMeta } from '../types/map'

export type EditorToolId = 'select' | 'pencil' | 'brush' | 'fill' | 'erase' | 'sample' | 'measure'

export interface MapCanvasHandle {
  fitToViewport: () => void
  zoomBy: (factor: number) => void
  invalidateAllTiles: () => void
  invalidateLayer: (layerId: number) => void
  refreshPalettes: () => void
  runBenchmark: (seedMs: number) => Promise<BenchmarkReport>
}

interface MapCanvasProps {
  meta: MapMeta
  store: ChunkStore
  activeLayer: LayerPayload
  renderLayers: RenderLayerSpec[]
  activeTool: EditorToolId
  brushRadius: number
  paintValue: number
  showOutlines: boolean
  onHover: (pick: HexPick | null) => void
  onSelect: (pick: HexPick | null) => void
  onSample: (value: number, pick: HexPick) => void
  onStrokeEnd: (paintedHexes: number) => void
  onLockedAttempt: () => void
  onStats: (stats: FrameStats) => void
}

export const MapCanvas = forwardRef<MapCanvasHandle, MapCanvasProps>(function MapCanvas(
  {
    meta,
    store,
    activeLayer,
    renderLayers,
    activeTool,
    brushRadius,
    paintValue,
    showOutlines,
    onHover,
    onSelect,
    onSample,
    onStrokeEnd,
    onLockedAttempt,
    onStats,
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
    renderLayers,
    activeTool,
    brushRadius,
    paintValue,
    spaceHeld,
    onHover,
    onSelect,
    onSample,
    onStrokeEnd,
    onLockedAttempt,
    onStats,
  })
  stateRef.current = {
    activeLayer,
    renderLayers,
    activeTool,
    brushRadius,
    paintValue,
    spaceHeld,
    onHover,
    onSelect,
    onSample,
    onStrokeEnd,
    onLockedAttempt,
    onStats,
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

    let mode: 'none' | 'pan' | 'paint' = 'none'
    let didDrag = false
    let startX = 0
    let startY = 0
    let lastX = 0
    let lastY = 0
    let lastHoverEmit = 0
    let lastPaintHex: HexPick | null = null
    let strokePaintedCount = 0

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
      let changed = 0
      for (let i = 0; i < hexes.length; i++) {
        const h = hexes[i]
        const touched = store.setValue(layer.id, h.col, h.row, value)
        if (touched) {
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
        strokePaintedCount += applyStamp(pick.col, pick.row, stampRadius, targetVal)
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
          strokePaintedCount += applyStamp(off.col, off.row, stampRadius, targetVal)
        }
      }
      lastPaintHex = pick
    }

    const onPointerDown = (e: PointerEvent) => {
      if (e.button !== 0 && e.button !== 1 && e.button !== 2) return
      const rect = canvas.getBoundingClientRect()
      const sx = e.clientX - rect.left
      const sy = e.clientY - rect.top
      const { activeTool: tool, activeLayer: layer, spaceHeld: isSpace } = stateRef.current

      // Middle click, right click, Space+drag, or Select/Measure tools pan.
      const isPaintTool = tool === 'pencil' || tool === 'brush' || tool === 'erase'
      if (e.button === 1 || e.button === 2 || isSpace || !isPaintTool) {
        if (e.button === 0 && tool === 'sample' && !isSpace) {
          const pick = renderer.pickHex(sx, sy)
          if (pick) {
            const sampled = store.getValue(layer.id, pick.col, pick.row)
            renderer.setSelected(pick)
            stateRef.current.onSelect(pick)
            stateRef.current.onSample(sampled, pick)
          }
          return
        }

        mode = 'pan'
        didDrag = false
        startX = lastX = e.clientX
        startY = lastY = e.clientY
        canvas.setPointerCapture(e.pointerId)
        return
      }

      // Painting tool on left click
      if (layer.is_locked || !isDenseStorageType(layer.storage_type)) {
        stateRef.current.onLockedAttempt()
        return
      }

      mode = 'paint'
      lastPaintHex = null
      strokePaintedCount = 0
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

      const pick = renderer.pickHex(sx, sy)
      renderer.setHovered(pick)

      if (mode === 'paint' && pick) {
        paintToPick(pick)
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

      if (prevMode === 'paint') {
        lastPaintHex = null
        if (strokePaintedCount > 0) {
          stateRef.current.onStrokeEnd(strokePaintedCount)
        }
        strokePaintedCount = 0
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
      if (mode !== 'paint') {
        renderer.setHovered(null)
        stateRef.current.onHover(null)
      }
    }

    canvas.addEventListener('wheel', onWheel, { passive: false })
    canvas.addEventListener('contextmenu', onContextMenu)
    canvas.addEventListener('pointerdown', onPointerDown)
    canvas.addEventListener('pointermove', onPointerMove)
    canvas.addEventListener('pointerup', onPointerUp)
    canvas.addEventListener('pointercancel', onPointerUp)
    canvas.addEventListener('pointerleave', onPointerLeave)

    return () => {
      ro.disconnect()
      canvas.removeEventListener('wheel', onWheel)
      canvas.removeEventListener('contextmenu', onContextMenu)
      canvas.removeEventListener('pointerdown', onPointerDown)
      canvas.removeEventListener('pointermove', onPointerMove)
      canvas.removeEventListener('pointerup', onPointerUp)
      canvas.removeEventListener('pointercancel', onPointerUp)
      canvas.removeEventListener('pointerleave', onPointerLeave)
      renderer.destroy()
      rendererRef.current = null
    }
  }, [meta, store])

  useEffect(() => {
    rendererRef.current?.setRenderLayers(renderLayers, false)
  }, [renderLayers])

  useEffect(() => {
    rendererRef.current?.setShowOutlines(showOutlines)
  }, [showOutlines])

  useEffect(() => {
    const previewR =
      activeTool === 'brush'
        ? brushRadius
        : activeTool === 'erase'
          ? Math.max(0, brushRadius - 1)
          : 0
    rendererRef.current?.setBrushPreviewRadius(previewR)
  }, [activeTool, brushRadius])

  const cursorClass = panning
    ? 'cursor-grabbing'
    : spaceHeld
      ? 'cursor-grab'
      : activeTool === 'select'
        ? 'cursor-default'
        : 'cursor-crosshair'

  return (
    <div ref={containerRef} className={`relative h-full w-full overflow-hidden bg-zinc-950 ${cursorClass}`}>
      <canvas ref={canvasRef} className="block h-full w-full" />
    </div>
  )
})
