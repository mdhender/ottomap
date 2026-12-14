import { forwardRef, useEffect, useImperativeHandle, useRef, useState } from 'react'
import type { ChunkStore } from '../editor/chunkStore'
import {
  CanvasRenderer,
  type BenchmarkReport,
  type FrameStats,
  type HexPick,
} from '../renderer/CanvasRenderer'
import type { LayerPayload, MapMeta } from '../types/map'

export interface MapCanvasHandle {
  fitToViewport: () => void
  zoomBy: (factor: number) => void
  invalidateAllTiles: () => void
  runBenchmark: (seedMs: number) => Promise<BenchmarkReport>
}

interface MapCanvasProps {
  meta: MapMeta
  store: ChunkStore
  activeLayer: LayerPayload
  showOutlines: boolean
  onHover: (pick: HexPick | null) => void
  onSelect: (pick: HexPick | null) => void
  onStats: (stats: FrameStats) => void
}

export const MapCanvas = forwardRef<MapCanvasHandle, MapCanvasProps>(function MapCanvas(
  { meta, store, activeLayer, showOutlines, onHover, onSelect, onStats },
  ref
) {
  const containerRef = useRef<HTMLDivElement>(null)
  const canvasRef = useRef<HTMLCanvasElement>(null)
  const rendererRef = useRef<CanvasRenderer | null>(null)
  const [dragging, setDragging] = useState(false)

  // Keep latest callbacks in refs so the canvas lifecycle never tears down on React re-renders.
  const callbacksRef = useRef({ onHover, onSelect, onStats })
  callbacksRef.current = { onHover, onSelect, onStats }

  useImperativeHandle(ref, () => ({
    fitToViewport: () => rendererRef.current?.fitToViewport(),
    zoomBy: (factor: number) => {
      const container = containerRef.current
      if (!container || !rendererRef.current) return
      rendererRef.current.zoomAt(container.clientWidth / 2, container.clientHeight / 2, factor)
    },
    invalidateAllTiles: () => rendererRef.current?.invalidateAllTiles(),
    runBenchmark: async (seedMs: number) => {
      if (!rendererRef.current) {
        throw new Error('Renderer not initialized')
      }
      return rendererRef.current.runBenchmark(seedMs)
    },
  }))

  useEffect(() => {
    const container = containerRef.current
    const canvas = canvasRef.current
    if (!container || !canvas) return

    const renderer = new CanvasRenderer(canvas, meta, store, activeLayer)
    rendererRef.current = renderer

    let lastStatsEmit = 0
    renderer.onFrameStats = (stats) => {
      const now = performance.now()
      if (now - lastStatsEmit > 100) {
        lastStatsEmit = now
        callbacksRef.current.onStats(stats)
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

    let isPointerDown = false
    let didDrag = false
    let startX = 0
    let startY = 0
    let lastX = 0
    let lastY = 0
    let lastHoverEmit = 0

    const onPointerDown = (e: PointerEvent) => {
      if (e.button !== 0 && e.button !== 1) return
      isPointerDown = true
      didDrag = false
      startX = lastX = e.clientX
      startY = lastY = e.clientY
      canvas.setPointerCapture(e.pointerId)
    }

    const onPointerMove = (e: PointerEvent) => {
      const rect = canvas.getBoundingClientRect()
      const sx = e.clientX - rect.left
      const sy = e.clientY - rect.top

      if (isPointerDown) {
        const dx = e.clientX - lastX
        const dy = e.clientY - lastY
        lastX = e.clientX
        lastY = e.clientY
        if (!didDrag && Math.hypot(e.clientX - startX, e.clientY - startY) > 4) {
          didDrag = true
          setDragging(true)
        }
        if (didDrag) {
          renderer.panBy(dx, dy)
          return
        }
      }

      const pick = renderer.pickHex(sx, sy)
      renderer.setHovered(pick)
      const now = performance.now()
      if (now - lastHoverEmit > 32) {
        lastHoverEmit = now
        callbacksRef.current.onHover(pick)
      }
    }

    const onPointerUp = (e: PointerEvent) => {
      if (!isPointerDown) return
      isPointerDown = false
      if (canvas.hasPointerCapture(e.pointerId)) {
        canvas.releasePointerCapture(e.pointerId)
      }
      setDragging(false)

      if (!didDrag && e.button === 0) {
        const rect = canvas.getBoundingClientRect()
        const pick = renderer.pickHex(e.clientX - rect.left, e.clientY - rect.top)
        renderer.setSelected(pick)
        callbacksRef.current.onSelect(pick)
      }
    }

    const onPointerLeave = () => {
      renderer.setHovered(null)
      callbacksRef.current.onHover(null)
    }

    canvas.addEventListener('wheel', onWheel, { passive: false })
    canvas.addEventListener('pointerdown', onPointerDown)
    canvas.addEventListener('pointermove', onPointerMove)
    canvas.addEventListener('pointerup', onPointerUp)
    canvas.addEventListener('pointercancel', onPointerUp)
    canvas.addEventListener('pointerleave', onPointerLeave)

    return () => {
      ro.disconnect()
      canvas.removeEventListener('wheel', onWheel)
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
    rendererRef.current?.setActiveLayer(activeLayer)
  }, [activeLayer])

  useEffect(() => {
    rendererRef.current?.setShowOutlines(showOutlines)
  }, [showOutlines])

  return (
    <div
      ref={containerRef}
      className={`relative h-full w-full overflow-hidden bg-zinc-950 ${dragging ? 'cursor-grabbing' : 'cursor-crosshair'}`}
    >
      <canvas ref={canvasRef} className="block h-full w-full" />
    </div>
  )
})
