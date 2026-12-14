import { Head } from '@inertiajs/react'
import {
  ArrowLeftIcon,
  BoltIcon,
  CursorArrowRaysIcon,
  EyeDropperIcon,
  EyeIcon,
  EyeSlashIcon,
  LockClosedIcon,
  LockOpenIcon,
  MagnifyingGlassMinusIcon,
  MagnifyingGlassPlusIcon,
  PaintBrushIcon,
  PencilIcon,
  ScaleIcon,
  SparklesIcon,
  Squares2X2Icon,
  SwatchIcon,
  ViewfinderCircleIcon,
} from '@heroicons/react/20/solid'
import { useEffect, useMemo, useRef, useState } from 'react'
import { Group, Panel, Separator } from 'react-resizable-panels'
import { MapCanvas, type MapCanvasHandle } from '../../components/MapCanvas'
import { NewMapDialog } from '../../components/NewMapDialog'
import { Badge } from '../../components/ui/badge'
import {
  Dropdown,
  DropdownButton,
  DropdownDivider,
  DropdownHeader,
  DropdownItem,
  DropdownMenu,
  DropdownSection,
  DropdownShortcut,
} from '../../components/ui/dropdown'
import { Link } from '../../components/ui/link'
import { ChunkStore } from '../../editor/chunkStore'
import type { BenchmarkReport, FrameStats, HexPick } from '../../renderer/CanvasRenderer'
import type { LayerCategory, LayerPayload, MapMeta, MapView } from '../../types/map'

interface ShowProps {
  slug: string
  meta: MapMeta
  layers: LayerPayload[]
  views: MapView[]
}

type ToolId = 'select' | 'pencil' | 'brush' | 'fill' | 'erase' | 'sample' | 'measure'

const TOOLS: { id: ToolId; label: string; key: string; icon: typeof PencilIcon }[] = [
  { id: 'select', label: 'Select', key: 'V', icon: CursorArrowRaysIcon },
  { id: 'pencil', label: 'Pencil', key: 'P', icon: PencilIcon },
  { id: 'brush', label: 'Brush', key: 'B', icon: PaintBrushIcon },
  { id: 'fill', label: 'Flood Fill', key: 'G', icon: SwatchIcon },
  { id: 'erase', label: 'Eraser', key: 'E', icon: Squares2X2Icon },
  { id: 'sample', label: 'Eyedropper', key: 'I', icon: EyeDropperIcon },
  { id: 'measure', label: 'Measure', key: 'M', icon: ScaleIcon },
]

function parseViewVisible(view: MapView | undefined): Set<string> {
  if (!view) return new Set(['land_cover', 'terrain'])
  try {
    const parsed = JSON.parse(view.config_json) as { visible?: string[] }
    return new Set(parsed.visible ?? [])
  } catch {
    return new Set()
  }
}

function formatLayerValue(layer: LayerPayload, rawValue: number): string {
  if (layer.categories.length > 0) {
    const cat = layer.categories.find((c) => c.code === rawValue)
    return cat ? cat.label : `#${rawValue}`
  }
  const scaled = layer.scale_factor !== 1 ? rawValue * layer.scale_factor : rawValue
  const formatted = Number.isInteger(scaled) ? scaled.toLocaleString() : scaled.toFixed(1)
  return layer.unit ? `${formatted} ${layer.unit}` : formatted
}

export default function Show({ slug, meta, layers, views }: ShowProps) {
  const defaultView = views.find((v) => v.is_default) ?? views[0]
  const [activeViewSlug, setActiveViewSlug] = useState(defaultView?.slug ?? 'player')
  const [visibleLayers, setVisibleLayers] = useState<Set<string>>(() => parseViewVisible(defaultView))
  const [layerOpacity, setLayerOpacity] = useState<Record<string, number>>({})
  const [activeLayerSlug, setActiveLayerSlug] = useState<string>(
    layers.find((l) => l.slug === 'terrain')?.slug ?? layers[0]?.slug ?? ''
  )
  const [activeTool, setActiveTool] = useState<ToolId>('select')
  const [brushRadius, setBrushRadius] = useState(2)
  const [selectedCategoryCode, setSelectedCategoryCode] = useState<number>(meta.default_terrain)
  const [showOutlines, setShowOutlines] = useState(true)
  const [newMapOpen, setNewMapOpen] = useState(false)

  const [hoveredHex, setHoveredHex] = useState<HexPick | null>(null)
  const [selectedHex, setSelectedHex] = useState<HexPick | null>(null)
  const [frameStats, setFrameStats] = useState<FrameStats>({
    renderMs: 0,
    fps: 60,
    visibleHexes: 0,
    lod: 'vector',
    zoomPercent: 100,
  })
  const [benchmarkRunning, setBenchmarkRunning] = useState(false)
  const [benchmarkReport, setBenchmarkReport] = useState<BenchmarkReport | null>(null)
  const [benchmarkCopied, setBenchmarkCopied] = useState(false)
  const [dataRevision, setDataRevision] = useState(0)

  const canvasRef = useRef<MapCanvasHandle>(null)

  const store = useMemo(() => new ChunkStore(meta.cols, meta.rows, layers), [meta.cols, meta.rows, layers])

  const activeLayer = useMemo(
    () => layers.find((l) => l.slug === activeLayerSlug) ?? layers[0],
    [layers, activeLayerSlug]
  )

  const elevationLayer = useMemo(() => layers.find((l) => l.slug === 'elevation'), [layers])
  const terrainLayer = useMemo(() => layers.find((l) => l.slug === 'terrain'), [layers])
  const landCoverLayer = useMemo(() => layers.find((l) => l.slug === 'land_cover'), [layers])

  useEffect(() => {
    let cancelled = false
    async function loadInitialChunks() {
      const toLoad = [terrainLayer, landCoverLayer, elevationLayer].filter((l): l is LayerPayload => Boolean(l))
      let loadedCount = 0
      for (const layer of toLoad) {
        loadedCount += await store.loadLayer(slug, layer)
      }
      if (!cancelled && loadedCount > 0) {
        canvasRef.current?.invalidateAllTiles()
        setDataRevision((r) => r + 1)
      }
    }
    void loadInitialChunks()
    return () => {
      cancelled = true
    }
  }, [slug, store, terrainLayer, landCoverLayer, elevationLayer])

  const dataLayers = useMemo(() => layers.filter((l) => l.kind === 'data'), [layers])
  const derivedLayers = useMemo(() => layers.filter((l) => l.kind === 'derived'), [layers])

  const groupedCategories = useMemo(() => {
    const groups = new Map<string, LayerCategory[]>()
    for (const cat of activeLayer?.categories ?? []) {
      const list = groups.get(cat.domain) ?? []
      list.push(cat)
      groups.set(cat.domain, list)
    }
    return groups
  }, [activeLayer])

  function applyView(view: MapView) {
    setActiveViewSlug(view.slug)
    setVisibleLayers(parseViewVisible(view))
  }

  function toggleLayerVisibility(layerSlug: string) {
    setVisibleLayers((prev) => {
      const next = new Set(prev)
      if (next.has(layerSlug)) {
        next.delete(layerSlug)
      } else {
        next.add(layerSlug)
      }
      return next
    })
  }

  function handleSeedSynthetic() {
    store.seedSyntheticWorld(terrainLayer, landCoverLayer, elevationLayer)
    canvasRef.current?.invalidateAllTiles()
    setDataRevision((r) => r + 1)
  }

  async function handleRunBenchmark() {
    if (benchmarkRunning || !canvasRef.current) return
    setBenchmarkRunning(true)
    setBenchmarkReport(null)
    try {
      const seedMs = store.seedSyntheticWorld(terrainLayer, landCoverLayer, elevationLayer)
      canvasRef.current.invalidateAllTiles()
      setDataRevision((r) => r + 1)
      const report = await canvasRef.current.runBenchmark(seedMs)
      setBenchmarkReport(report)
    } finally {
      setBenchmarkRunning(false)
    }
  }

  const hoveredElevation = useMemo(() => {
    if (!hoveredHex || !elevationLayer) return meta.default_elevation
    return store.getValue(elevationLayer.id, hoveredHex.col, hoveredHex.row)
  }, [hoveredHex, elevationLayer, store, meta.default_elevation, dataRevision])

  return (
    <div className="flex h-screen flex-col overflow-hidden bg-zinc-950 text-zinc-100 select-none">
      <Head title={`${meta.name} — Ottomap`} />

      {/* Menu bar */}
      <header className="flex h-10 shrink-0 items-center justify-between border-b border-zinc-800 bg-zinc-900 px-3 text-xs">
        <div className="flex items-center gap-1">
          <Link
            href="/"
            className="mr-2 flex items-center gap-1.5 rounded px-2 py-1 text-zinc-300 hover:bg-zinc-800 hover:text-white"
            title="Back to Maps"
          >
            <ArrowLeftIcon className="size-3.5" />
            <span className="font-semibold text-white">Ottomap</span>
          </Link>

          <Dropdown>
            <DropdownButton plain className="px-2 py-1 text-xs font-normal text-zinc-300">
              File
            </DropdownButton>
            <DropdownMenu anchor="bottom start">
              <DropdownItem onClick={() => setNewMapOpen(true)}>
                New Map…
                <DropdownShortcut keys="⌘N" />
              </DropdownItem>
              <DropdownItem href="/">Open Map…</DropdownItem>
              <DropdownDivider />
              <DropdownItem disabled>Compact .ottomap</DropdownItem>
            </DropdownMenu>
          </Dropdown>

          <Dropdown>
            <DropdownButton plain className="px-2 py-1 text-xs font-normal text-zinc-300">
              Edit
            </DropdownButton>
            <DropdownMenu anchor="bottom start">
              <DropdownItem disabled>
                Undo
                <DropdownShortcut keys="⌘Z" />
              </DropdownItem>
              <DropdownItem disabled>
                Redo
                <DropdownShortcut keys="⇧⌘Z" />
              </DropdownItem>
              <DropdownDivider />
              <DropdownItem disabled>Select by Attribute…</DropdownItem>
            </DropdownMenu>
          </Dropdown>

          <Dropdown>
            <DropdownButton plain className="px-2 py-1 text-xs font-normal text-zinc-300">
              View
            </DropdownButton>
            <DropdownMenu anchor="bottom start">
              <DropdownItem onClick={() => canvasRef.current?.fitToViewport()}>Fit Map to Viewport</DropdownItem>
              <DropdownItem onClick={() => setShowOutlines((v) => !v)}>
                {showOutlines ? 'Hide Hex Outlines' : 'Show Hex Outlines'}
              </DropdownItem>
              <DropdownDivider />
              <DropdownSection>
                <DropdownHeader>Named Views</DropdownHeader>
                {views.map((v) => (
                  <DropdownItem key={v.slug} onClick={() => applyView(v)}>
                    {v.name}
                    {v.slug === activeViewSlug && <span className="ml-auto text-emerald-400">●</span>}
                  </DropdownItem>
                ))}
              </DropdownSection>
            </DropdownMenu>
          </Dropdown>

          <Dropdown>
            <DropdownButton plain className="px-2 py-1 text-xs font-normal text-zinc-300">
              Generate
            </DropdownButton>
            <DropdownMenu anchor="bottom start">
              <DropdownItem onClick={handleSeedSynthetic}>Seed Synthetic Preview</DropdownItem>
              <DropdownItem onClick={() => void handleRunBenchmark()}>Run 120-Frame Render Benchmark</DropdownItem>
              <DropdownDivider />
              <DropdownItem disabled>Drainage &amp; Basins</DropdownItem>
              <DropdownItem disabled>Rainfall &amp; Biomes</DropdownItem>
            </DropdownMenu>
          </Dropdown>

          <Dropdown>
            <DropdownButton plain className="px-2 py-1 text-xs font-normal text-zinc-300">
              Export
            </DropdownButton>
            <DropdownMenu anchor="bottom start">
              <DropdownItem disabled>Print / Export PDF…</DropdownItem>
              <DropdownItem disabled>Export SVG…</DropdownItem>
              <DropdownItem disabled>Export PNG…</DropdownItem>
            </DropdownMenu>
          </Dropdown>
        </div>

        <div className="flex items-center gap-2">
          <span className="font-medium text-zinc-100">{meta.name}</span>
          <span className="font-mono text-[11px] text-zinc-500">{slug}.ottomap</span>
          <Badge color="zinc">{meta.orientation === 'flat' ? 'Flat top' : 'Pointy top'}</Badge>
        </div>
      </header>

      {/* Toolbar */}
      <div className="flex h-10 shrink-0 items-center justify-between border-b border-zinc-800 bg-zinc-900/70 px-3 text-xs">
        <div className="flex items-center gap-1">
          {TOOLS.map((tool) => {
            const Icon = tool.icon
            const active = activeTool === tool.id
            return (
              <button
                key={tool.id}
                type="button"
                onClick={() => setActiveTool(tool.id)}
                title={`${tool.label} (${tool.key})`}
                className={`flex items-center gap-1.5 rounded px-2.5 py-1 transition ${
                  active
                    ? 'bg-sky-500/20 text-sky-300 ring-1 ring-sky-500/40'
                    : 'text-zinc-400 hover:bg-zinc-800 hover:text-zinc-200'
                }`}
              >
                <Icon className="size-3.5" />
                <span>{tool.label}</span>
              </button>
            )
          })}

          {activeTool === 'brush' && (
            <div className="ml-2 flex items-center gap-2 border-l border-zinc-800 pl-3 text-zinc-400">
              <span>Radius</span>
              <input
                type="range"
                min={1}
                max={12}
                value={brushRadius}
                onChange={(e) => setBrushRadius(Number(e.target.value))}
                className="h-1.5 w-20 accent-sky-400"
              />
              <span className="w-10 font-mono text-zinc-200">{brushRadius} hex</span>
            </div>
          )}
        </div>

        <div className="flex items-center gap-1.5">
          <button
            type="button"
            onClick={() => canvasRef.current?.zoomBy(1 / 1.35)}
            className="rounded p-1 text-zinc-400 hover:bg-zinc-800 hover:text-zinc-200"
            title="Zoom Out"
          >
            <MagnifyingGlassMinusIcon className="size-4" />
          </button>
          <button
            type="button"
            onClick={() => canvasRef.current?.fitToViewport()}
            className="flex items-center gap-1 rounded px-2 py-1 text-zinc-300 hover:bg-zinc-800"
            title="Fit Map to Viewport"
          >
            <ViewfinderCircleIcon className="size-3.5" />
            <span>Fit</span>
          </button>
          <button
            type="button"
            onClick={() => canvasRef.current?.zoomBy(1.35)}
            className="rounded p-1 text-zinc-400 hover:bg-zinc-800 hover:text-zinc-200"
            title="Zoom In"
          >
            <MagnifyingGlassPlusIcon className="size-4" />
          </button>

          <div className="mx-1 h-4 w-px bg-zinc-800" />

          <button
            type="button"
            onClick={handleSeedSynthetic}
            className="flex items-center gap-1 rounded bg-zinc-800 px-2.5 py-1 text-zinc-200 hover:bg-zinc-700"
            title="Populate all chunks with synthetic terrain & elevation"
          >
            <SparklesIcon className="size-3.5 text-amber-400" />
            <span>Seed Preview</span>
          </button>

          <button
            type="button"
            disabled={benchmarkRunning}
            onClick={() => void handleRunBenchmark()}
            className="flex items-center gap-1 rounded bg-sky-500/20 px-2.5 py-1 text-sky-300 ring-1 ring-sky-500/40 hover:bg-sky-500/30 disabled:opacity-50"
            title="Run 120-frame pan & zoom benchmark"
          >
            <BoltIcon className="size-3.5" />
            <span>{benchmarkRunning ? 'Benchmarking…' : 'Benchmark'}</span>
          </button>
        </div>
      </div>

      {/* Main dockable workspace */}
      <div className="min-h-0 flex-1">
        <Group orientation="horizontal">
          {/* Left Panel: Views & Layers */}
          <Panel defaultSize="19%" minSize="14%" maxSize="35%">
            <aside className="flex h-full flex-col border-r border-zinc-800 bg-zinc-900/60">
              <div className="border-b border-zinc-800 p-2.5">
                <div className="mb-1.5 text-[11px] font-semibold tracking-wider text-zinc-400 uppercase">
                  Named View
                </div>
                <div className="flex flex-wrap gap-1">
                  {views.map((view) => (
                    <button
                      key={view.slug}
                      type="button"
                      onClick={() => applyView(view)}
                      className={`rounded px-2 py-0.5 text-[11px] transition ${
                        activeViewSlug === view.slug
                          ? 'bg-zinc-100 font-medium text-zinc-950'
                          : 'bg-zinc-800 text-zinc-300 hover:bg-zinc-700'
                      }`}
                    >
                      {view.name}
                    </button>
                  ))}
                </div>
              </div>

              <div className="min-h-0 flex-1 overflow-y-auto p-2.5">
                <LayerGroup
                  title="Data Layers"
                  layers={dataLayers}
                  activeSlug={activeLayerSlug}
                  visibleLayers={visibleLayers}
                  layerOpacity={layerOpacity}
                  onSelect={setActiveLayerSlug}
                  onToggleVisible={toggleLayerVisibility}
                  onOpacityChange={(s, val) => setLayerOpacity((p) => ({ ...p, [s]: val }))}
                />

                <div className="mt-4">
                  <LayerGroup
                    title="Derived Layers"
                    layers={derivedLayers}
                    activeSlug={activeLayerSlug}
                    visibleLayers={visibleLayers}
                    layerOpacity={layerOpacity}
                    onSelect={setActiveLayerSlug}
                    onToggleVisible={toggleLayerVisibility}
                    onOpacityChange={(s, val) => setLayerOpacity((p) => ({ ...p, [s]: val }))}
                  />
                </div>
              </div>
            </aside>
          </Panel>

          <Separator className="w-1 bg-zinc-800 transition hover:bg-sky-500/60" />

          {/* Center Panel: Live Canvas 2D Map Viewport */}
          <Panel defaultSize="60%" minSize="30%">
            <main className="relative h-full w-full bg-zinc-950">
              <MapCanvas
                ref={canvasRef}
                meta={meta}
                store={store}
                activeLayer={activeLayer}
                showOutlines={showOutlines}
                onHover={setHoveredHex}
                onSelect={setSelectedHex}
                onStats={setFrameStats}
              />

              {/* Subtle performance HUD */}
              <div className="pointer-events-none absolute top-2.5 left-2.5 flex items-center gap-2 rounded-md border border-zinc-800/80 bg-zinc-950/80 px-2.5 py-1 font-mono text-[11px] text-zinc-300 backdrop-blur-xs">
                <span>{Math.round(frameStats.fps)} fps</span>
                <span className="text-zinc-600">·</span>
                <span>{frameStats.renderMs.toFixed(2)} ms</span>
                <span className="text-zinc-600">·</span>
                <span className="text-sky-400 uppercase">{frameStats.lod}</span>
                <span className="text-zinc-600">·</span>
                <span>{frameStats.visibleHexes.toLocaleString()} hexes</span>
              </div>

              {/* Benchmark Results Overlay */}
              {benchmarkReport && (
                <div className="absolute top-2.5 right-2.5 w-72 select-text rounded-lg border border-sky-500/40 bg-zinc-900/95 p-3.5 text-xs shadow-xl backdrop-blur-xs">
                  <div className="flex items-center justify-between">
                    <span className="font-semibold text-sky-300">Canvas 2D Benchmark</span>
                    <div className="flex items-center gap-2">
                      <button
                        type="button"
                        onClick={() => {
                          const text = [
                            `Map size: ${benchmarkReport.totalHexes.toLocaleString()} hexes`,
                            `Seed time: ${benchmarkReport.seedMs.toFixed(1)} ms`,
                            `Avg render: ${benchmarkReport.avgRenderMs.toFixed(2)} ms`,
                            `P95 render: ${benchmarkReport.p95RenderMs.toFixed(2)} ms`,
                            `Avg FPS: ${benchmarkReport.avgFps.toFixed(1)} fps`,
                            `Chunk RAM: ${benchmarkReport.memoryMB.toFixed(1)} MB`,
                          ].join('\n')
                          void navigator.clipboard.writeText(text).then(() => {
                            setBenchmarkCopied(true)
                            window.setTimeout(() => setBenchmarkCopied(false), 1500)
                          })
                        }}
                        className="rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] text-zinc-300 hover:bg-zinc-700 hover:text-white"
                      >
                        {benchmarkCopied ? 'Copied' : 'Copy'}
                      </button>
                      <button
                        type="button"
                        onClick={() => setBenchmarkReport(null)}
                        className="text-zinc-400 hover:text-white"
                      >
                        ✕
                      </button>
                    </div>
                  </div>
                  <dl className="mt-2.5 grid grid-cols-2 gap-y-1.5 font-mono text-[11px]">
                    <dt className="text-zinc-400">Map size</dt>
                    <dd className="text-right text-zinc-100">{benchmarkReport.totalHexes.toLocaleString()} hexes</dd>
                    <dt className="text-zinc-400">Seed time</dt>
                    <dd className="text-right text-zinc-100">{benchmarkReport.seedMs.toFixed(1)} ms</dd>
                    <dt className="text-zinc-400">Avg render</dt>
                    <dd className="text-right text-emerald-400">{benchmarkReport.avgRenderMs.toFixed(2)} ms</dd>
                    <dt className="text-zinc-400">P95 render</dt>
                    <dd className="text-right text-emerald-400">{benchmarkReport.p95RenderMs.toFixed(2)} ms</dd>
                    <dt className="text-zinc-400">Avg FPS</dt>
                    <dd className="text-right text-zinc-100">{benchmarkReport.avgFps.toFixed(1)} fps</dd>
                    <dt className="text-zinc-400">Chunk RAM</dt>
                    <dd className="text-right text-zinc-100">{benchmarkReport.memoryMB.toFixed(1)} MB</dd>
                  </dl>
                </div>
              )}
            </main>
          </Panel>

          <Separator className="w-1 bg-zinc-800 transition hover:bg-sky-500/60" />

          {/* Right Panel: Palette & Hex Inspector */}
          <Panel defaultSize="21%" minSize="15%" maxSize="35%">
            <aside className="flex h-full flex-col border-l border-zinc-800 bg-zinc-900/60">
              {/* Editing Palette */}
              <div className="flex min-h-0 flex-1 flex-col border-b border-zinc-800 p-2.5">
                <div className="mb-2 flex items-center justify-between">
                  <span className="text-[11px] font-semibold tracking-wider text-zinc-400 uppercase">
                    Palette · {activeLayer?.name}
                  </span>
                  <span className="font-mono text-[10px] text-zinc-500">{activeLayer?.storage_type}</span>
                </div>

                {activeLayer && activeLayer.categories.length > 0 ? (
                  <div className="min-h-0 flex-1 space-y-3 overflow-y-auto pr-1">
                    {Array.from(groupedCategories.entries()).map(([domain, cats]) => (
                      <div key={domain}>
                        <div className="mb-1 text-[10px] font-medium tracking-wider text-zinc-500 uppercase">
                          {domain.replace('_', ' ')}
                        </div>
                        <div className="grid grid-cols-1 gap-1">
                          {cats.map((cat) => {
                            const selected = selectedCategoryCode === cat.code
                            return (
                              <button
                                key={cat.code}
                                type="button"
                                onClick={() => setSelectedCategoryCode(cat.code)}
                                className={`flex items-center gap-2 rounded px-2 py-1 text-left text-xs transition ${
                                  selected
                                    ? 'bg-sky-500/20 text-white ring-1 ring-sky-500/50'
                                    : 'text-zinc-300 hover:bg-zinc-800'
                                }`}
                              >
                                <span
                                  className="size-3.5 shrink-0 rounded-xs border border-white/15"
                                  style={{ backgroundColor: cat.color_hex }}
                                />
                                <span className="truncate">{cat.label}</span>
                              </button>
                            )
                          })}
                        </div>
                      </div>
                    ))}
                  </div>
                ) : (
                  <div className="rounded-lg border border-zinc-800 bg-zinc-950/60 p-3 text-xs text-zinc-400">
                    <div>
                      Numeric / continuous layer ({activeLayer?.unit || activeLayer?.storage_type}).
                    </div>
                    <div className="mt-1 font-mono text-[11px] text-zinc-500">
                      Default: {activeLayer?.default_value}
                      {activeLayer?.unit ? ` ${activeLayer.unit}` : ''}
                    </div>
                  </div>
                )}
              </div>

              {/* Hex Inspector (all layers regardless of visibility) */}
              <div className="flex min-h-0 flex-1 flex-col p-2.5">
                <div className="mb-2 flex items-center justify-between">
                  <span className="text-[11px] font-semibold tracking-wider text-zinc-400 uppercase">
                    Hex Inspector
                  </span>
                  <span className="font-mono text-[10px] text-sky-400">
                    {selectedHex ? `(${selectedHex.col}, ${selectedHex.row})` : 'Click a hex'}
                  </span>
                </div>

                <div className="min-h-0 flex-1 space-y-1 overflow-y-auto pr-1 text-xs">
                  {selectedHex && (
                    <div className="mb-1.5 flex items-center justify-between rounded bg-sky-500/10 px-2 py-1 font-mono text-[11px] text-sky-300">
                      <span>Axial (q, r)</span>
                      <span>
                        {selectedHex.q}, {selectedHex.r}
                      </span>
                    </div>
                  )}
                  {layers.map((l) => {
                    const val = selectedHex
                      ? store.getValue(l.id, selectedHex.col, selectedHex.row)
                      : l.default_value
                    return (
                      <div
                        key={l.slug}
                        className="flex items-center justify-between rounded bg-zinc-950/50 px-2 py-1 text-[11px]"
                      >
                        <span className="truncate text-zinc-400">{l.name}</span>
                        <span className="font-mono text-zinc-200">{formatLayerValue(l, val)}</span>
                      </div>
                    )
                  })}
                </div>
              </div>
            </aside>
          </Panel>
        </Group>
      </div>

      {/* Bottom Status Bar */}
      <footer className="flex h-7 shrink-0 items-center justify-between border-t border-zinc-800 bg-zinc-900 px-3 font-mono text-[11px] text-zinc-400">
        <div className="flex items-center gap-4">
          <span>
            Axial: {hoveredHex ? `${hoveredHex.q}, ${hoveredHex.r}` : '—'}
          </span>
          <span>
            Offset: {hoveredHex ? `${hoveredHex.col}, ${hoveredHex.row}` : '—'}
          </span>
          <span>Elev: {Math.round(hoveredElevation)} m</span>
          <span>
            Wrap: {meta.wrap_x ? 'X' : '—'} / {meta.wrap_y ? 'Y' : '—'}
          </span>
        </div>
        <div className="flex items-center gap-4">
          <span>Scale: {((meta.apothem_meters * 2) / 1000).toFixed(1)} km</span>
          <span>Zoom: {frameStats.zoomPercent}%</span>
          <span className="text-emerald-400">SQLite Ready</span>
        </div>
      </footer>

      <NewMapDialog open={newMapOpen} onClose={() => setNewMapOpen(false)} />
    </div>
  )
}

interface LayerGroupProps {
  title: string
  layers: LayerPayload[]
  activeSlug: string
  visibleLayers: Set<string>
  layerOpacity: Record<string, number>
  onSelect: (slug: string) => void
  onToggleVisible: (slug: string) => void
  onOpacityChange: (slug: string, opacity: number) => void
}

function LayerGroup({
  title,
  layers,
  activeSlug,
  visibleLayers,
  layerOpacity,
  onSelect,
  onToggleVisible,
  onOpacityChange,
}: LayerGroupProps) {
  return (
    <div>
      <div className="mb-1.5 text-[11px] font-semibold tracking-wider text-zinc-400 uppercase">{title}</div>
      <div className="space-y-1">
        {layers.map((layer) => {
          const active = layer.slug === activeSlug
          const visible = visibleLayers.has(layer.slug)
          const opacity = layerOpacity[layer.slug] ?? 100

          return (
            <div
              key={layer.slug}
              className={`rounded px-2 py-1.5 transition ${
                active ? 'bg-sky-500/15 ring-1 ring-sky-500/40' : 'hover:bg-zinc-800/70'
              }`}
            >
              <div className="flex items-center gap-1.5 text-xs">
                <button
                  type="button"
                  onClick={() => onToggleVisible(layer.slug)}
                  className="text-zinc-400 hover:text-white"
                  title={visible ? 'Hide layer' : 'Show layer'}
                >
                  {visible ? <EyeIcon className="size-3.5 text-sky-400" /> : <EyeSlashIcon className="size-3.5" />}
                </button>
                <button
                  type="button"
                  onClick={() => onSelect(layer.slug)}
                  className={`flex-1 truncate text-left ${active ? 'font-medium text-white' : 'text-zinc-300'}`}
                >
                  {layer.name}
                </button>
                {layer.is_locked ? (
                  <LockClosedIcon className="size-3 text-amber-400" title="Locked" />
                ) : (
                  <LockOpenIcon className="size-3 text-zinc-600" title="Unlocked" />
                )}
              </div>

              {active && visible && (
                <div className="mt-1.5 flex items-center gap-2 pl-5 text-[10px] text-zinc-400">
                  <span>Opacity</span>
                  <input
                    type="range"
                    min={0}
                    max={100}
                    value={opacity}
                    onChange={(e) => onOpacityChange(layer.slug, Number(e.target.value))}
                    className="h-1 flex-1 accent-sky-400"
                  />
                  <span className="w-7 text-right font-mono">{opacity}%</span>
                </div>
              )}
            </div>
          )
        })}
      </div>
    </div>
  )
}
