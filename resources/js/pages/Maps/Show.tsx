import { Head } from '@inertiajs/react'
import {
  ArrowDownTrayIcon,
  ArrowLeftIcon,
  ArrowUturnLeftIcon,
  ArrowUturnRightIcon,
  BoltIcon,
  CursorArrowRaysIcon,
  EyeDropperIcon,
  EyeIcon,
  EyeSlashIcon,
  FlagIcon,
  FunnelIcon,
  LockClosedIcon,
  LockOpenIcon,
  MagnifyingGlassMinusIcon,
  MagnifyingGlassPlusIcon,
  MapPinIcon,
  MinusIcon,
  PaintBrushIcon,
  PencilIcon,
  PencilSquareIcon,
  PlusIcon,
  ScaleIcon,
  ShareIcon,
  SparklesIcon,
  Squares2X2Icon,
  StopIcon,
  SwatchIcon,
  TrashIcon,
  ViewfinderCircleIcon,
} from '@heroicons/react/20/solid'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Group, Panel, Separator } from 'react-resizable-panels'
import { CategoryDialog } from '../../components/CategoryDialog'
import { ClimateDialog, type ClimateResult } from '../../components/ClimateDialog'
import {
  ElevationGenerateDialog,
  type ElevationGenerateResult,
} from '../../components/ElevationGenerateDialog'
import { ExportDialog, type ExportFormat } from '../../components/ExportDialog'
import { FeaturePalette } from '../../components/FeaturePalette'
import {
  HillshadeDialog,
  type HillshadeDeriveResult,
} from '../../components/HillshadeDialog'
import { HydrologyDialog, type HydrologyResult } from '../../components/HydrologyDialog'
import {
  MapCanvas,
  type EditorToolId,
  type MapCanvasHandle,
  type SelectSubMode,
} from '../../components/MapCanvas'
import { NewLayerDialog } from '../../components/NewLayerDialog'
import { NewMapDialog } from '../../components/NewMapDialog'
import { SelectByAttributeDialog } from '../../components/SelectByAttributeDialog'
import { SymbolDialog } from '../../components/SymbolDialog'
import { ViewDialog } from '../../components/ViewDialog'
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
import { ChunkStore, isDenseStorageType } from '../../editor/chunkStore'
import type { SculptFalloff, SculptMode } from '../../editor/elevationSculpt'
import {
  edgeIncidentHexes,
  vertexIncidentHexes,
  type CanonicalEdge,
  type CanonicalVertex,
} from '../../editor/hexMath'
import { HistoryStack, type HistoryCommand } from '../../editor/history'
import {
  copyFromSelection,
  fillSelection,
  pasteClipboard,
  type HexClipboard,
} from '../../editor/operations'
import {
  SelectionMask,
  computeSelectionStats,
  type AttributeQueryResult,
} from '../../editor/selection'
import type {
  BenchmarkReport,
  FeatureScene,
  FrameStats,
  HexPick,
  RenderLayerSpec,
} from '../../renderer/CanvasRenderer'
import type {
  EdgeKind,
  LayerCategory,
  LayerPayload,
  MapEdge,
  MapMeta,
  MapPath,
  MapPoint,
  MapSymbol,
  MapVertex,
  MapView,
  PathKind,
  PathWaypoint,
  VertexKind,
  ViewConfig,
} from '../../types/map'

interface ShowProps {
  slug: string
  meta: MapMeta
  layers: LayerPayload[]
  views: MapView[]
  symbols: MapSymbol[]
  edges: MapEdge[]
  vertices: MapVertex[]
  points: MapPoint[]
  paths: MapPath[]
}

const CORE_LAYER_SLUGS = new Set([
  'elevation',
  'terrain',
  'biome',
  'land_cover',
  'natural_land_cover',
  'land_cover_composition',
  'land_use',
  'temperature',
  'precipitation',
  'soil_fertility',
  'local_relief',
  'slope',
  'hillshade',
  'coastal_proximity',
  'drainage_dir',
  'flow_accum',
  'drainage_basin',
])

const CORE_VIEW_SLUGS = new Set(['player', 'physical', 'ecological', 'political', 'hydrological', 'gamemaster'])

const FEATURE_OVERLAYS: { slug: string; label: string; hasOpacity?: boolean }[] = [
  { slug: 'rivers', label: 'Rivers (Edges)', hasOpacity: true },
  { slug: 'borders', label: 'Borders & Walls', hasOpacity: true },
  { slug: 'roads', label: 'Roads & Paths', hasOpacity: true },
  { slug: 'vertices', label: 'Vertices (Junctions)', hasOpacity: true },
  { slug: 'settlements', label: 'Settlements & Symbols', hasOpacity: true },
  { slug: 'labels', label: 'Labels', hasOpacity: true },
  { slug: 'hex_outlines', label: 'Hex Outlines', hasOpacity: false },
]

const FEATURE_TOOLS = new Set<EditorToolId>(['river', 'border', 'vertex', 'road', 'point'])

const TOOLS: {
  id: EditorToolId
  label: string
  key: string
  icon: typeof PencilIcon
  disabled?: boolean
}[] = [
  { id: 'select', label: 'Select', key: 'V', icon: CursorArrowRaysIcon },
  { id: 'pencil', label: 'Pencil', key: 'P', icon: PencilIcon },
  { id: 'brush', label: 'Brush', key: 'B', icon: PaintBrushIcon },
  { id: 'fill', label: 'Fill', key: 'G', icon: SwatchIcon },
  { id: 'line', label: 'Line', key: 'L', icon: MinusIcon },
  { id: 'rect', label: 'Rect', key: 'R', icon: StopIcon },
  { id: 'erase', label: 'Eraser', key: 'E', icon: Squares2X2Icon },
  { id: 'sample', label: 'Sample', key: 'I', icon: EyeDropperIcon },
  { id: 'elevate', label: 'Sculpt', key: 'U', icon: SparklesIcon },
  { id: 'river', label: 'River', key: 'W', icon: ShareIcon },
  { id: 'border', label: 'Border', key: 'K', icon: FlagIcon },
  { id: 'vertex', label: 'Vertex', key: 'J', icon: ViewfinderCircleIcon },
  { id: 'road', label: 'Road', key: 'T', icon: MinusIcon },
  { id: 'point', label: 'Point', key: 'O', icon: MapPinIcon },
  { id: 'measure', label: 'Measure', key: 'M', icon: ScaleIcon, disabled: true },
]

const SELECT_SUBMODES: { id: SelectSubMode; label: string; title: string }[] = [
  { id: 'hex', label: 'Hex', title: 'Click or drag to select hexes (Shift: add, Alt: subtract)' },
  { id: 'box', label: 'Box', title: 'Drag a rectangular marquee to select hexes' },
  { id: 'lasso', label: 'Lasso', title: 'Draw a freehand polygon to select hexes' },
  { id: 'contiguous', label: 'Wand', title: 'Click to select contiguous hexes with the same value' },
]

const SCULPT_MODES: { id: SculptMode; label: string; title: string }[] = [
  { id: 'raise', label: 'Raise', title: 'Raise elevation with smooth brush falloff' },
  { id: 'lower', label: 'Lower', title: 'Lower elevation with smooth brush falloff' },
  { id: 'smooth', label: 'Smooth', title: 'Smooth elevation against neighbors' },
  { id: 'noise', label: 'Noise', title: 'Roughen elevation with fractal noise' },
  { id: 'flatten', label: 'Flatten', title: 'Flatten toward elevation sampled at click' },
  { id: 'ridge', label: 'Ridge', title: 'Drag a line to sculpt a mountain range' },
  { id: 'valley', label: 'Valley', title: 'Drag a line to carve a river valley' },
]

function parseViewConfig(view: MapView | undefined): { visible: Set<string>; opacity: Record<string, number> } {
  if (!view) {
    return {
      visible: new Set(['terrain', 'land_cover', 'rivers', 'roads', 'settlements', 'labels', 'hex_outlines']),
      opacity: {},
    }
  }
  try {
    const parsed = JSON.parse(view.config_json) as { visible?: string[]; opacity?: Record<string, number> }
    return {
      visible: new Set(parsed.visible ?? []),
      opacity: parsed.opacity && typeof parsed.opacity === 'object' ? { ...parsed.opacity } : {},
    }
  } catch {
    return { visible: new Set(), opacity: {} }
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

function defaultPaintValue(layer: LayerPayload, meta: MapMeta): number {
  if (layer.slug === 'terrain') {
    const nonDefault = layer.categories.find((c) => c.code !== meta.default_terrain)
    return nonDefault ? nonDefault.code : meta.default_terrain
  }
  if (layer.categories.length > 0) {
    const nonDefault = layer.categories.find((c) => c.code !== layer.default_value)
    return nonDefault ? nonDefault.code : layer.categories[0].code
  }
  return layer.default_value
}

function numericRangeForLayer(layer: LayerPayload): { min: number; max: number; step: number; presets?: number[] } {
  if (layer.slug === 'elevation') {
    return { min: -4000, max: 5000, step: 50, presets: [-500, -10, 100, 450, 900, 1500, 2200] }
  }
  if (layer.slug === 'temperature') {
    return { min: -300, max: 450, step: 10, presets: [-100, 0, 100, 150, 250, 350] }
  }
  if (layer.slug === 'precipitation') {
    return { min: 0, max: 3000, step: 50, presets: [100, 400, 800, 1500, 2400] }
  }
  if (layer.unit === '%' || layer.storage_type === 'uint8') {
    return { min: 0, max: 100, step: 5, presets: [0, 25, 50, 75, 100] }
  }
  return { min: -1000, max: 1000, step: 10 }
}

export default function Show({
  slug,
  meta,
  layers: initialLayers,
  views: initialViews,
  symbols: initialSymbols,
  edges: initialEdges,
  vertices: initialVertices,
  points: initialPoints,
  paths: initialPaths,
}: ShowProps) {
  const [views, setViews] = useState<MapView[]>(initialViews)
  const defaultView = initialViews.find((v) => v.is_default) ?? initialViews[0]
  const initialViewCfg = useMemo(() => parseViewConfig(defaultView), [])
  const [layers, setLayers] = useState<LayerPayload[]>(initialLayers)
  const [activeViewSlug, setActiveViewSlug] = useState(defaultView?.slug ?? 'player')
  const [visibleLayers, setVisibleLayers] = useState<Set<string>>(() => {
    const set = new Set(initialViewCfg.visible)
    if (set.size === 0) set.add('terrain')
    return set
  })
  const [layerOpacity, setLayerOpacity] = useState<Record<string, number>>(() => ({ ...initialViewCfg.opacity }))
  const [symbols, setSymbols] = useState<MapSymbol[]>(initialSymbols)
  const [edges, setEdges] = useState<MapEdge[]>(initialEdges)
  const [vertices, setVertices] = useState<MapVertex[]>(initialVertices)
  const [points, setPoints] = useState<MapPoint[]>(initialPoints)
  const [paths, setPaths] = useState<MapPath[]>(initialPaths)

  // Feature tool parameters
  const [riverWidth, setRiverWidth] = useState(1.5)
  const [riverName, setRiverName] = useState('')
  const [riverLocked, setRiverLocked] = useState(false)
  const [borderKind, setBorderKind] = useState<Exclude<EdgeKind, 'river'>>('border')
  const [borderName, setBorderName] = useState('')
  const [vertexKind, setVertexKind] = useState<VertexKind>('junction')
  const [vertexName, setVertexName] = useState('')
  const [roadKind, setRoadKind] = useState<PathKind>('road')
  const [roadName, setRoadName] = useState('')
  const [draftPathWaypoints, setDraftPathWaypoints] = useState<PathWaypoint[]>([])
  const [pointName, setPointName] = useState('')
  const [pointSymbolId, setPointSymbolId] = useState<number | null>(initialSymbols[0]?.id ?? null)
  const [selectedPointId, setSelectedPointId] = useState<number | null>(null)

  const [viewDialogOpen, setViewDialogOpen] = useState(false)
  const [symbolDialogOpen, setSymbolDialogOpen] = useState(false)
  const [exportDialogOpen, setExportDialogOpen] = useState(false)
  const [exportInitialFormat, setExportInitialFormat] = useState<ExportFormat>('pdf')
  const [elevGenOpen, setElevGenOpen] = useState(false)
  const [hillshadeOpen, setHillshadeOpen] = useState(false)
  const [hydrologyOpen, setHydrologyOpen] = useState(false)
  const [climateOpen, setClimateOpen] = useState(false)

  const [activeLayerSlug, setActiveLayerSlug] = useState<string>(
    initialLayers.find((l) => l.slug === 'terrain')?.slug ?? initialLayers[0]?.slug ?? ''
  )
  const [activeTool, setActiveTool] = useState<EditorToolId>('brush')
  const [selectSubMode, setSelectSubMode] = useState<SelectSubMode>('hex')
  const [sculptMode, setSculptMode] = useState<SculptMode>('raise')
  const [sculptStrength, setSculptStrength] = useState(120)
  const [sculptFalloff, setSculptFalloff] = useState<SculptFalloff>('smooth')
  const [sculptAutoLock, setSculptAutoLock] = useState(false)
  const [showLockOverlay, setShowLockOverlay] = useState(false)
  const [brushRadius, setBrushRadius] = useState(2)
  const [rectOutlineOnly, setRectOutlineOnly] = useState(false)
  const [paintValues, setPaintValues] = useState<Record<number, number>>(() => {
    const init: Record<number, number> = {}
    for (const l of initialLayers) {
      init[l.id] = defaultPaintValue(l, meta)
    }
    return init
  })
  const [showOutlines, setShowOutlines] = useState(() => initialViewCfg.visible.has('hex_outlines'))
  const [newMapOpen, setNewMapOpen] = useState(false)
  const [newLayerOpen, setNewLayerOpen] = useState(false)
  const [categoryDialogOpen, setCategoryDialogOpen] = useState(false)
  const [editingCategory, setEditingCategory] = useState<LayerCategory | null>(null)
  const [attributeDialogOpen, setAttributeDialogOpen] = useState(false)

  const [hoveredHex, setHoveredHex] = useState<HexPick | null>(null)
  const [selectedHex, setSelectedHex] = useState<HexPick | null>(null)
  const [clipboard, setClipboard] = useState<HexClipboard | null>(null)
  const [historyRev, setHistoryRev] = useState(0)
  const [selectionRev, setSelectionRev] = useState(0)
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
  const [dirtyChunkCount, setDirtyChunkCount] = useState(0)
  const [saving, setSaving] = useState(false)
  const [statusNotice, setStatusNotice] = useState<string | null>(null)

  const canvasRef = useRef<MapCanvasHandle>(null)
  const noticeTimerRef = useRef<number | null>(null)

  const showNotice = useCallback((message: string) => {
    setStatusNotice(message)
    if (noticeTimerRef.current !== null) {
      window.clearTimeout(noticeTimerRef.current)
    }
    noticeTimerRef.current = window.setTimeout(() => {
      setStatusNotice(null)
    }, 2800)
  }, [])

  // Stable ChunkStore, HistoryStack, and SelectionMask per map document.
  const store = useMemo(() => new ChunkStore(meta.cols, meta.rows, initialLayers), [slug, meta.cols, meta.rows])
  const history = useMemo(() => new HistoryStack(100), [slug])
  const selectionMask = useMemo(() => new SelectionMask(meta.cols, meta.rows), [slug, meta.cols, meta.rows])

  const activeLayer = useMemo(
    () => layers.find((l) => l.slug === activeLayerSlug) ?? layers[0],
    [layers, activeLayerSlug]
  )

  const reloadLayersBySlugs = useCallback(
    async (slugs: string[]) => {
      const unique = Array.from(new Set(slugs))
      const targets = layers.filter((l) => unique.includes(l.slug) && isDenseStorageType(l.storage_type))
      await Promise.all(targets.map((l) => store.loadLayer(slug, l)))
      for (const l of targets) {
        canvasRef.current?.invalidateLayer(l.id)
      }
      setDataRevision((r) => r + 1)
    },
    [layers, slug, store]
  )

  const handleElevationGenerated = useCallback(
    async (res: ElevationGenerateResult) => {
      await reloadLayersBySlugs(res.modified_layer_slugs ?? ['elevation', 'local_relief', 'slope', 'hillshade'])
      const lockNote =
        res.locked_skipped_hexes > 0
          ? ` (${res.locked_skipped_hexes.toLocaleString()} locked preserved)`
          : ''
      showNotice(
        `Generated ${res.mode.replace('_', ' ')}: ${res.updated_hexes.toLocaleString()} hexes in ${res.elapsed_ms.toFixed(0)} ms${lockNote}`
      )
    },
    [reloadLayersBySlugs, showNotice]
  )

  const handleHillshadeDerived = useCallback(
    async (res: HillshadeDeriveResult) => {
      await reloadLayersBySlugs(res.modified_layer_slugs ?? ['local_relief', 'slope', 'hillshade'])
      const lockNote =
        res.locked_skipped_hexes > 0
          ? ` (${res.locked_skipped_hexes.toLocaleString()} locked preserved)`
          : ''
      showNotice(
        `Recomputed derived layers in ${res.elapsed_ms.toFixed(0)} ms${lockNote}`
      )
    },
    [reloadLayersBySlugs, showNotice]
  )

  const handleHydrologyCompleted = useCallback(
    async (res: HydrologyResult) => {
      await reloadLayersBySlugs(
        res.modified_layer_slugs?.length
          ? res.modified_layer_slugs
          : ['coastal_proximity', 'drainage_dir', 'flow_accum', 'drainage_basin']
      )
      const [edgesRes, vertsRes] = await Promise.all([
        fetch(`/api/maps/${slug}/edges`),
        fetch(`/api/maps/${slug}/vertices`),
      ])
      if (edgesRes.ok) {
        const nextEdges = (await edgesRes.json()) as MapEdge[]
        setEdges(nextEdges)
      }
      if (vertsRes.ok) {
        const nextVerts = (await vertsRes.json()) as MapVertex[]
        setVertices(nextVerts)
      }
      const lockNote =
        res.locked_skipped_hexes > 0 || res.locked_rivers_kept > 0
          ? ` (${res.locked_skipped_hexes.toLocaleString()} locked hexes, ${res.locked_rivers_kept} locked rivers preserved)`
          : ''
      showNotice(
        `Hydrology complete: ${res.basin_count.toLocaleString()} basins, ${res.river_edges_written.toLocaleString()} river edges in ${res.elapsed_ms.toFixed(0)} ms${lockNote}`
      )
    },
    [reloadLayersBySlugs, slug, showNotice]
  )

  const handleClimateCompleted = useCallback(
    async (res: ClimateResult) => {
      await reloadLayersBySlugs(
        res.modified_layer_slugs?.length
          ? res.modified_layer_slugs
          : ['temperature', 'precipitation', 'biome', 'natural_land_cover']
      )
      const lockNote =
        res.locked_skipped_hexes > 0
          ? ` (${res.locked_skipped_hexes.toLocaleString()} locked preserved)`
          : ''
      showNotice(
        `Climate complete: ${res.distinct_biomes} biomes, mean ${res.mean_temp_c.toFixed(1)}°C / ${Math.round(res.mean_precip_mm)} mm in ${res.elapsed_ms.toFixed(0)} ms${lockNote}`
      )
    },
    [reloadLayersBySlugs, showNotice]
  )

  const handleToggleHexLock = useCallback(
    (layer: LayerPayload, col: number, row: number) => {
      if (!isDenseStorageType(layer.storage_type)) return
      const next = !store.isHexLocked(layer.id, col, row)
      const changed = store.setHexLocked(layer.id, col, row, next)
      if (changed) {
        setDirtyChunkCount(store.dirtyChunkCount())
        setDataRevision((r) => r + 1)
        canvasRef.current?.requestRender()
        showNotice(`${next ? 'Locked' : 'Unlocked'} (${col}, ${row}) on ${layer.name}`)
      }
    },
    [store, showNotice]
  )

  const handleLockSelection = useCallback(
    (locked: boolean) => {
      if (!activeLayer || !isDenseStorageType(activeLayer.storage_type)) return
      if (selectionMask.isEmpty() || !selectionMask.bounds) {
        showNotice('Select hexes first to lock or unlock them')
        return
      }
      const { minCol, maxCol, minRow, maxRow } = selectionMask.bounds
      let changed = 0
      for (let row = minRow; row <= maxRow; row++) {
        for (let col = minCol; col <= maxCol; col++) {
          if (!selectionMask.has(col, row)) continue
          if (store.setHexLocked(activeLayer.id, col, row, locked)) {
            changed++
          }
        }
      }
      if (changed > 0) {
        setDirtyChunkCount(store.dirtyChunkCount())
        setDataRevision((r) => r + 1)
        setShowLockOverlay(true)
        canvasRef.current?.requestRender()
        showNotice(`${locked ? 'Locked' : 'Unlocked'} ${changed.toLocaleString()} hexes on ${activeLayer.name}`)
      } else {
        showNotice(`Selected hexes are already ${locked ? 'locked' : 'unlocked'}`)
      }
    },
    [activeLayer, selectionMask, store, showNotice]
  )

  const handleUnlockAllOnLayer = useCallback(() => {
    if (!activeLayer || !isDenseStorageType(activeLayer.storage_type)) return
    const res = store.unlockAllOnLayer(activeLayer.id)
    if (res.changed > 0) {
      setDirtyChunkCount(store.dirtyChunkCount())
      setDataRevision((r) => r + 1)
      canvasRef.current?.requestRender()
      showNotice(`Unlocked all ${res.changed.toLocaleString()} locked hexes on ${activeLayer.name}`)
    } else {
      showNotice(`No locked hexes on ${activeLayer.name}`)
    }
  }, [activeLayer, store, showNotice])

  const elevationLayer = useMemo(() => layers.find((l) => l.slug === 'elevation'), [layers])
  const terrainLayer = useMemo(() => layers.find((l) => l.slug === 'terrain'), [layers])
  const landCoverLayer = useMemo(() => layers.find((l) => l.slug === 'land_cover'), [layers])

  const activePaintValue = activeLayer
    ? (paintValues[activeLayer.id] ?? defaultPaintValue(activeLayer, meta))
    : 0

  const setActivePaintValue = useCallback(
    (value: number) => {
      if (!activeLayer) return
      setPaintValues((prev) => ({ ...prev, [activeLayer.id]: value }))
    },
    [activeLayer]
  )

  // Load all persisted dense layers in parallel on map open so Hex Inspector and painting have full data.
  useEffect(() => {
    let cancelled = false
    async function loadAllDenseLayers() {
      const dense = initialLayers.filter((l) => isDenseStorageType(l.storage_type))
      const counts = await Promise.all(dense.map((layer) => store.loadLayer(slug, layer)))
      const total = counts.reduce((a, b) => a + b, 0)
      if (!cancelled && total > 0) {
        canvasRef.current?.invalidateAllTiles()
        setDataRevision((r) => r + 1)
      }
    }
    void loadAllDenseLayers()
    return () => {
      cancelled = true
    }
  }, [slug, store, initialLayers])

  // Build ordered render stack: visible dense layers, with the active layer on top when visible.
  const renderLayers: RenderLayerSpec[] = useMemo(() => {
    const visibleDense = layers.filter((l) => isDenseStorageType(l.storage_type) && visibleLayers.has(l.slug))
    const others = visibleDense.filter((l) => l.id !== activeLayer?.id)
    const ordered =
      activeLayer && isDenseStorageType(activeLayer.storage_type) && visibleLayers.has(activeLayer.slug)
        ? [...others, activeLayer]
        : others

    if (ordered.length === 0 && activeLayer && isDenseStorageType(activeLayer.storage_type)) {
      return [{ layer: activeLayer, opacity: 1 }]
    }

    return ordered.map((layer) => ({
      layer,
      opacity: (layerOpacity[layer.slug] ?? 100) / 100,
    }))
  }, [layers, visibleLayers, activeLayer, layerOpacity])

  const handleSave = useCallback(async () => {
    if (saving || !store.hasDirtyChunks()) return
    setSaving(true)
    try {
      const { savedChunks, savedLayers } = await store.saveDirtyChunks(slug)
      setDirtyChunkCount(store.dirtyChunkCount())
      showNotice(`Saved ${savedChunks} chunk${savedChunks === 1 ? '' : 's'} across ${savedLayers} layer${savedLayers === 1 ? '' : 's'}`)
    } catch (err) {
      showNotice(err instanceof Error ? err.message : 'Save failed')
    } finally {
      setSaving(false)
    }
  }, [saving, store, slug, showNotice])

  const handleCompact = useCallback(async () => {
    try {
      if (store.hasDirtyChunks()) {
        await handleSave()
      }
      const res = await fetch(`/api/maps/${slug}/compact`, { method: 'POST' })
      if (!res.ok) throw new Error(`Compact failed (HTTP ${res.status})`)
      const body = (await res.json()) as { file_bytes?: number }
      const kb = body.file_bytes ? `${Math.max(1, Math.round(body.file_bytes / 1024))} KB` : 'done'
      showNotice(`Compacted ${slug}.ottomap (${kb})`)
    } catch (err) {
      showNotice(err instanceof Error ? err.message : 'Compact failed')
    }
  }, [store, handleSave, slug, showNotice])

  const handleDownloadOttomap = useCallback(async () => {
    try {
      if (store.hasDirtyChunks()) {
        await handleSave()
      }
      const a = document.createElement('a')
      a.href = `/maps/${slug}/download`
      a.download = `${slug}.ottomap`
      document.body.appendChild(a)
      a.click()
      a.remove()
      showNotice(`Downloading ${slug}.ottomap`)
    } catch (err) {
      showNotice(err instanceof Error ? err.message : 'Download failed')
    }
  }, [store, handleSave, slug, showNotice])

  const handleQuickHillshade = useCallback(async () => {
    try {
      if (store.hasDirtyChunks()) {
        await handleSave()
      }
      const res = await fetch(`/api/maps/${slug}/hillshades`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ azimuth: 315, altitude: 45, z_factor: 2.5, relief_radius: 1 }),
      })
      const body = (await res.json()) as HillshadeDeriveResult & { error?: string }
      if (!res.ok) {
        throw new Error(body.error || `Hillshade failed (HTTP ${res.status})`)
      }
      await handleHillshadeDerived(body)
    } catch (err) {
      showNotice(err instanceof Error ? err.message : 'Hillshade computation failed')
    }
  }, [store, handleSave, slug, handleHillshadeDerived, showNotice])

  // Warn before closing tab with unsaved dirty chunks.
  useEffect(() => {
    const onBeforeUnload = (e: BeforeUnloadEvent) => {
      if (store.hasDirtyChunks()) {
        e.preventDefault()
      }
    }
    window.addEventListener('beforeunload', onBeforeUnload)
    return () => window.removeEventListener('beforeunload', onBeforeUnload)
  }, [store])

  const handleCommitCommand = useCallback(
    (command: HistoryCommand, changedCount: number) => {
      history.push(command)
      setHistoryRev((r) => r + 1)
      setDirtyChunkCount(store.dirtyChunkCount())
      setDataRevision((r) => r + 1)
      if (changedCount >= 100) {
        showNotice(`${command.label}: ${changedCount.toLocaleString()} hexes`)
      }
    },
    [history, store, showNotice]
  )

  const handleUndo = useCallback(() => {
    const res = history.undo(store)
    if (!res) return
    canvasRef.current?.invalidateChunks(res.touchedChunks)
    setHistoryRev((r) => r + 1)
    setDirtyChunkCount(store.dirtyChunkCount())
    setDataRevision((r) => r + 1)
    showNotice(`Undid ${res.command.label}`)
  }, [history, store, showNotice])

  const handleRedo = useCallback(() => {
    const res = history.redo(store)
    if (!res) return
    canvasRef.current?.invalidateChunks(res.touchedChunks)
    setHistoryRev((r) => r + 1)
    setDirtyChunkCount(store.dirtyChunkCount())
    setDataRevision((r) => r + 1)
    showNotice(`Redid ${res.command.label}`)
  }, [history, store, showNotice])

  const handleSelectionChange = useCallback(() => {
    setSelectionRev((r) => r + 1)
  }, [])

  const handleClearSelection = useCallback(() => {
    const hadMask = selectionMask.clear()
    if (hadMask) {
      canvasRef.current?.invalidateSelection()
      setSelectionRev((r) => r + 1)
    }
    setSelectedHex(null)
    setSelectedPointId(null)
  }, [selectionMask])

  const handleSelectAll = useCallback(() => {
    selectionMask.selectAll()
    canvasRef.current?.invalidateSelection()
    setSelectionRev((r) => r + 1)
    showNotice(`Selected all ${selectionMask.count.toLocaleString()} hexes`)
  }, [selectionMask, showNotice])

  const handleInvertSelection = useCallback(() => {
    selectionMask.invert()
    canvasRef.current?.invalidateSelection()
    setSelectionRev((r) => r + 1)
    showNotice(`Inverted selection (${selectionMask.count.toLocaleString()} hexes)`)
  }, [selectionMask, showNotice])

  const handleFillSelection = useCallback(
    (value: number, label: string) => {
      if (!activeLayer) return
      if (activeLayer.is_locked || !isDenseStorageType(activeLayer.storage_type)) {
        showNotice(`${activeLayer.name} is locked or non-grid`)
        return
      }
      if (selectionMask.isEmpty()) return
      const res = fillSelection(store, activeLayer, selectionMask, value, label)
      if (res.command) {
        canvasRef.current?.invalidateChunks(res.touchedChunks)
        history.push(res.command)
        setHistoryRev((r) => r + 1)
        setDirtyChunkCount(store.dirtyChunkCount())
        setDataRevision((r) => r + 1)
        showNotice(
          `${label}: ${res.changedCount.toLocaleString()} hexes in ${res.elapsedMs.toFixed(1)} ms`
        )
      } else {
        showNotice('Selection already has that value')
      }
    },
    [activeLayer, selectionMask, store, history, showNotice]
  )

  const handleCopy = useCallback(() => {
    if (!activeLayer) return
    const clip = copyFromSelection(store, activeLayer, selectionMask, selectedHex)
    if (!clip) {
      showNotice('Nothing selected to copy')
      return
    }
    setClipboard(clip)
    showNotice(`Copied ${clip.count.toLocaleString()} hex${clip.count === 1 ? '' : 'es'} from ${activeLayer.name}`)
  }, [activeLayer, store, selectionMask, selectedHex, showNotice])

  const handleCut = useCallback(() => {
    if (!activeLayer) return
    if (activeLayer.is_locked || !isDenseStorageType(activeLayer.storage_type)) {
      showNotice(`${activeLayer.name} is locked — unlock it to cut`)
      return
    }
    const clip = copyFromSelection(store, activeLayer, selectionMask, selectedHex)
    if (!clip) {
      showNotice('Nothing selected to cut')
      return
    }
    setClipboard(clip)
    if (!selectionMask.isEmpty()) {
      const res = fillSelection(store, activeLayer, selectionMask, activeLayer.default_value, 'Cut')
      if (res.command) {
        canvasRef.current?.invalidateChunks(res.touchedChunks)
        history.push(res.command)
        setHistoryRev((r) => r + 1)
        setDirtyChunkCount(store.dirtyChunkCount())
        setDataRevision((r) => r + 1)
      }
    } else if (selectedHex) {
      const before = store.getValue(activeLayer.id, selectedHex.col, selectedHex.row)
      if (before !== activeLayer.default_value) {
        const ch = store.setValue(activeLayer.id, selectedHex.col, selectedHex.row, activeLayer.default_value)
        if (ch) {
          canvasRef.current?.invalidateChunks([{ layerId: activeLayer.id, cx: ch.cx, cy: ch.cy }])
          const beforeArr = new Float32Array([before])
          const afterArr = new Float32Array([activeLayer.default_value])
          history.push({
            label: 'Cut',
            diffs: [
              {
                layerId: activeLayer.id,
                storageType: activeLayer.storage_type,
                indices: new Uint32Array([selectedHex.row * meta.cols + selectedHex.col]),
                before: beforeArr,
                after: afterArr,
              },
            ],
          })
          setHistoryRev((r) => r + 1)
          setDirtyChunkCount(store.dirtyChunkCount())
          setDataRevision((r) => r + 1)
        }
      }
    }
    showNotice(`Cut ${clip.count.toLocaleString()} hex${clip.count === 1 ? '' : 'es'} from ${activeLayer.name}`)
  }, [activeLayer, store, selectionMask, selectedHex, history, meta.cols, showNotice])

  const handlePaste = useCallback(() => {
    if (!activeLayer || !clipboard) {
      showNotice('Clipboard is empty')
      return
    }
    if (activeLayer.is_locked || !isDenseStorageType(activeLayer.storage_type)) {
      showNotice(`${activeLayer.name} is locked — unlock it to paste`)
      return
    }
    const anchor = hoveredHex ?? selectedHex ?? { col: clipboard.originCol + 1, row: clipboard.originRow + 1 }
    const res = pasteClipboard(
      store,
      activeLayer,
      clipboard,
      anchor.col,
      anchor.row,
      meta.wrap_x,
      meta.wrap_y,
      selectionMask
    )
    canvasRef.current?.invalidateSelection()
    setSelectionRev((r) => r + 1)
    if (res.command) {
      canvasRef.current?.invalidateChunks(res.touchedChunks)
      history.push(res.command)
      setHistoryRev((r) => r + 1)
      setDirtyChunkCount(store.dirtyChunkCount())
      setDataRevision((r) => r + 1)
      showNotice(`Pasted ${clipboard.count.toLocaleString()} hexes at (${anchor.col}, ${anchor.row})`)
    } else {
      showNotice(`Pasted at (${anchor.col}, ${anchor.row}) (no value changes)`)
    }
  }, [activeLayer, clipboard, hoveredHex, selectedHex, store, meta.wrap_x, meta.wrap_y, selectionMask, history, showNotice])

  const handleAttributeSelectionApplied = useCallback(
    (result: AttributeQueryResult) => {
      canvasRef.current?.invalidateSelection()
      setSelectionRev((r) => r + 1)
      showNotice(
        `Selected ${result.selectedCount.toLocaleString()} hexes (${result.matchedCount.toLocaleString()} matched in ${result.elapsedMs.toFixed(1)} ms)`
      )
    },
    [showNotice]
  )

  const handleAttributeSelectAndFill = useCallback(
    (result: AttributeQueryResult) => {
      canvasRef.current?.invalidateSelection()
      setSelectionRev((r) => r + 1)
      if (!activeLayer || selectionMask.isEmpty()) return
      const res = fillSelection(store, activeLayer, selectionMask, activePaintValue, 'Attribute Fill')
      if (res.command) {
        canvasRef.current?.invalidateChunks(res.touchedChunks)
        history.push(res.command)
        setHistoryRev((r) => r + 1)
        setDirtyChunkCount(store.dirtyChunkCount())
        setDataRevision((r) => r + 1)
        showNotice(
          `Query (${result.elapsedMs.toFixed(1)} ms) + filled ${res.changedCount.toLocaleString()} hexes (${res.elapsedMs.toFixed(1)} ms)`
        )
      }
    },
    [activeLayer, selectionMask, store, activePaintValue, history, showNotice]
  )

  // Keyboard shortcuts for tools, undo/redo, clipboard, selection, brush size, and save.
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement | null)?.tagName
      const inTextInput = tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT'
      const mod = e.metaKey || e.ctrlKey
      const key = e.key.toLowerCase()

      if (mod && key === 's') {
        e.preventDefault()
        void handleSave()
        return
      }

      if (inTextInput) return

      if (mod && key === 'z') {
        e.preventDefault()
        if (e.shiftKey) handleRedo()
        else handleUndo()
        return
      }
      if (mod && key === 'y') {
        e.preventDefault()
        handleRedo()
        return
      }
      if (mod && key === 'c') {
        e.preventDefault()
        handleCopy()
        return
      }
      if (mod && key === 'x') {
        e.preventDefault()
        handleCut()
        return
      }
      if (mod && key === 'v') {
        e.preventDefault()
        handlePaste()
        return
      }
      if (mod && key === 'a') {
        e.preventDefault()
        if (e.shiftKey) setAttributeDialogOpen(true)
        else handleSelectAll()
        return
      }

      if (e.key === 'Enter' && activeTool === 'road' && draftPathWaypoints.length >= 2) {
        e.preventDefault()
        void handleRoadFinish()
        return
      }

      if (e.key === 'Escape') {
        if (draftPathWaypoints.length > 0) {
          e.preventDefault()
          setDraftPathWaypoints([])
          showNotice('Cancelled road draft')
          return
        }
        if (!selectionMask.isEmpty() || selectedHex !== null || selectedPointId !== null) {
          e.preventDefault()
          handleClearSelection()
        }
        return
      }

      if ((e.key === 'Backspace' || e.key === 'Delete') && !selectionMask.isEmpty() && activeLayer) {
        e.preventDefault()
        handleFillSelection(activeLayer.default_value, 'Erase Selection')
        return
      }

      if (mod || e.altKey) return

      switch (key) {
        case 'v':
          setActiveTool('select')
          break
        case 'p':
          setActiveTool('pencil')
          break
        case 'b':
          setActiveTool('brush')
          break
        case 'g':
          setActiveTool('fill')
          break
        case 'l':
          setActiveTool('line')
          break
        case 'r':
          setActiveTool('rect')
          break
        case 'e':
          setActiveTool('erase')
          break
        case 'i':
          setActiveTool('sample')
          break
        case 'u':
          setActiveTool('elevate')
          break
        case 'w':
          setActiveTool('river')
          break
        case 'k':
          setActiveTool('border')
          break
        case 'j':
          setActiveTool('vertex')
          break
        case 't':
          setActiveTool('road')
          break
        case 'o':
          setActiveTool('point')
          break
        case '[':
          setBrushRadius((r) => Math.max(1, r - 1))
          break
        case ']':
          setBrushRadius((r) => Math.min(12, r + 1))
          break
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [
    handleSave,
    handleUndo,
    handleRedo,
    handleCopy,
    handleCut,
    handlePaste,
    handleSelectAll,
    handleClearSelection,
    handleFillSelection,
    selectionMask,
    activeLayer,
    activeTool,
    draftPathWaypoints,
    selectedHex,
    selectedPointId,
    showNotice,
  ])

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
    const cfg = parseViewConfig(view)
    setActiveViewSlug(view.slug)
    setVisibleLayers(cfg.visible)
    setLayerOpacity(cfg.opacity)
    setShowOutlines(cfg.visible.has('hex_outlines'))
    showNotice(`Switched to "${view.name}" view`)
  }

  const currentView = useMemo(
    () => views.find((v) => v.slug === activeViewSlug) ?? null,
    [views, activeViewSlug]
  )

  const currentViewConfig: ViewConfig = useMemo(() => {
    const vis = Array.from(visibleLayers).filter((s) => s !== 'hex_outlines')
    if (showOutlines) vis.push('hex_outlines')
    return {
      visible: vis,
      opacity: layerOpacity,
    }
  }, [visibleLayers, showOutlines, layerOpacity])

  async function handleSaveCurrentView() {
    if (!currentView) return
    try {
      const configJson = JSON.stringify(currentViewConfig)
      const res = await fetch(`/api/maps/${slug}/views/${currentView.id}`, {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ config_json: configJson }),
      })
      if (!res.ok) throw new Error(`HTTP ${res.status}`)
      const updated = (await res.json()) as MapView
      setViews((prev) => prev.map((v) => (v.id === updated.id ? updated : v)))
      showNotice(`Saved "${updated.name}" view`)
    } catch {
      showNotice('Failed to save view')
    }
  }

  async function handleDeleteView(view: MapView) {
    if (CORE_VIEW_SLUGS.has(view.slug)) return
    try {
      const res = await fetch(`/api/maps/${slug}/views/${view.id}`, { method: 'DELETE' })
      if (!res.ok) throw new Error(`HTTP ${res.status}`)
      setViews((prev) => {
        const next = prev.filter((v) => v.id !== view.id)
        if (activeViewSlug === view.slug && next[0]) {
          applyView(next[0])
        }
        return next
      })
      showNotice(`Deleted view "${view.name}"`)
    } catch {
      showNotice('Failed to delete view')
    }
  }

  function handleViewCreated(created: MapView) {
    setViews((prev) => [...prev, created])
    setActiveViewSlug(created.slug)
    showNotice(`Created view "${created.name}"`)
  }

  function handleSymbolCreated(created: MapSymbol) {
    setSymbols((prev) => [...prev, created])
    setPointSymbolId(created.id)
    showNotice(`Added SVG symbol "${created.name}"`)
  }

  const featureScene: FeatureScene = useMemo(
    () => ({
      edges,
      vertices,
      points,
      paths,
      symbols,
      visibility: {
        rivers: visibleLayers.has('rivers'),
        borders: visibleLayers.has('borders'),
        roads: visibleLayers.has('roads'),
        vertices: visibleLayers.has('vertices'),
        settlements: visibleLayers.has('settlements'),
        labels: visibleLayers.has('labels'),
        riversOpacity: (layerOpacity['rivers'] ?? 100) / 100,
        bordersOpacity: (layerOpacity['borders'] ?? 100) / 100,
        roadsOpacity: (layerOpacity['roads'] ?? 100) / 100,
        verticesOpacity: (layerOpacity['vertices'] ?? 100) / 100,
        settlementsOpacity: (layerOpacity['settlements'] ?? 100) / 100,
        labelsOpacity: (layerOpacity['labels'] ?? 100) / 100,
      },
    }),
    [edges, vertices, points, paths, symbols, visibleLayers, layerOpacity]
  )

  const handleEdgeAction = useCallback(
    async (edge: CanonicalEdge, remove: boolean) => {
      const kind: EdgeKind = activeTool === 'river' ? 'river' : borderKind
      const existing = edges.find(
        (e) => e.q === edge.q && e.r === edge.r && e.dir === edge.dir && (activeTool === 'river' ? e.kind === 'river' : e.kind !== 'river')
      )
      if (remove) {
        if (!existing) return
        try {
          const res = await fetch(`/api/maps/${slug}/edges/${existing.id}`, { method: 'DELETE' })
          if (!res.ok) return
          setEdges((prev) => prev.filter((e) => e.id !== existing.id))
        } catch {
          showNotice('Failed to delete edge')
        }
        return
      }
      try {
        const res = await fetch(`/api/maps/${slug}/edges`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            q: edge.q,
            r: edge.r,
            dir: edge.dir,
            kind,
            name: activeTool === 'river' ? riverName.trim() : borderName.trim(),
            width: activeTool === 'river' ? riverWidth : 1.2,
            is_locked: activeTool === 'river' ? riverLocked : false,
          }),
        })
        if (!res.ok) return
        const saved = (await res.json()) as MapEdge
        setEdges((prev) => {
          const idx = prev.findIndex((e) => e.id === saved.id)
          if (idx >= 0) {
            const copy = [...prev]
            copy[idx] = saved
            return copy
          }
          return [...prev, saved]
        })
        // Auto-show the relevant overlay if hidden.
        const overlaySlug = kind === 'river' ? 'rivers' : 'borders'
        setVisibleLayers((prev) => (prev.has(overlaySlug) ? prev : new Set(prev).add(overlaySlug)))
      } catch {
        showNotice('Failed to save edge')
      }
    },
    [activeTool, borderKind, edges, slug, riverName, borderName, riverWidth, riverLocked, showNotice]
  )

  const handleVertexAction = useCallback(
    async (vertex: CanonicalVertex, remove: boolean) => {
      const existing = vertices.find(
        (v) => v.q === vertex.q && v.r === vertex.r && v.corner === vertex.corner
      )
      if (remove) {
        if (!existing) return
        try {
          const res = await fetch(`/api/maps/${slug}/vertices/${existing.id}`, { method: 'DELETE' })
          if (!res.ok) return
          setVertices((prev) => prev.filter((v) => v.id !== existing.id))
        } catch {
          showNotice('Failed to delete vertex')
        }
        return
      }
      try {
        const res = await fetch(`/api/maps/${slug}/vertices`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            q: vertex.q,
            r: vertex.r,
            corner: vertex.corner,
            canonical: true,
            kind: vertexKind,
            name: vertexName.trim(),
          }),
        })
        if (!res.ok) return
        const saved = (await res.json()) as MapVertex
        setVertices((prev) => {
          const idx = prev.findIndex((v) => v.id === saved.id)
          if (idx >= 0) {
            const copy = [...prev]
            copy[idx] = saved
            return copy
          }
          return [...prev, saved]
        })
        setVisibleLayers((prev) => (prev.has('vertices') ? prev : new Set(prev).add('vertices')))
      } catch {
        showNotice('Failed to save vertex')
      }
    },
    [vertices, slug, vertexKind, vertexName, showNotice]
  )

  const handleRoadWaypointAdd = useCallback((wp: PathWaypoint) => {
    setDraftPathWaypoints((prev) => [...prev, wp])
  }, [])

  const handleRoadFinish = useCallback(async () => {
    if (draftPathWaypoints.length < 2) {
      setDraftPathWaypoints([])
      return
    }
    try {
      const res = await fetch(`/api/maps/${slug}/paths`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          kind: roadKind,
          name: roadName.trim(),
          waypoints_json: JSON.stringify(draftPathWaypoints),
        }),
      })
      if (!res.ok) throw new Error(`HTTP ${res.status}`)
      const saved = (await res.json()) as MapPath
      setPaths((prev) => [...prev, saved])
      setDraftPathWaypoints([])
      setVisibleLayers((prev) => (prev.has('roads') ? prev : new Set(prev).add('roads')))
      showNotice(`Added ${roadKind.replace('_', ' ')}${saved.name ? ` "${saved.name}"` : ''}`)
    } catch {
      showNotice('Failed to save path')
    }
  }, [draftPathWaypoints, slug, roadKind, roadName, showNotice])

  const handlePointClick = useCallback(
    async (pick: HexPick, offsetX: number, offsetY: number, hitPoint: MapPoint | null) => {
      if (hitPoint) {
        setSelectedPointId(hitPoint.id)
        setPointName(hitPoint.name)
        setPointSymbolId(hitPoint.symbol_id)
        return
      }
      const sym = symbols.find((s) => s.id === pointSymbolId)
      const label = pointName.trim() || `${sym?.name ?? 'Settlement'} ${points.length + 1}`
      try {
        const res = await fetch(`/api/maps/${slug}/points`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            q: pick.q,
            r: pick.r,
            offset_x: offsetX,
            offset_y: offsetY,
            kind: sym?.category ?? 'settlement',
            name: label,
            symbol_id: pointSymbolId,
          }),
        })
        if (!res.ok) throw new Error(`HTTP ${res.status}`)
        const saved = (await res.json()) as MapPoint
        setPoints((prev) => [...prev, saved])
        setSelectedPointId(saved.id)
        setVisibleLayers((prev) => {
          const next = new Set(prev)
          next.add('settlements')
          next.add('labels')
          return next
        })
        showNotice(`Placed "${saved.name}" at (${pick.col}, ${pick.row})`)
      } catch {
        showNotice('Failed to place point')
      }
    },
    [symbols, pointSymbolId, pointName, points.length, slug, showNotice]
  )

  const handleUpdateSelectedPoint = useCallback(
    async (nextName: string, nextSymbolId: number | null) => {
      const existing = points.find((p) => p.id === selectedPointId)
      if (!existing || !nextName.trim()) return
      try {
        const res = await fetch(`/api/maps/${slug}/points/${existing.id}`, {
          method: 'PATCH',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            offset_x: existing.offset_x,
            offset_y: existing.offset_y,
            kind: existing.kind,
            name: nextName.trim(),
            symbol_id: nextSymbolId,
          }),
        })
        if (!res.ok) throw new Error(`HTTP ${res.status}`)
        const saved = (await res.json()) as MapPoint
        setPoints((prev) => prev.map((p) => (p.id === saved.id ? saved : p)))
        showNotice(`Updated "${saved.name}"`)
      } catch {
        showNotice('Failed to update point')
      }
    },
    [points, selectedPointId, slug, showNotice]
  )

  const handleDeletePoint = useCallback(
    async (id: number) => {
      try {
        const res = await fetch(`/api/maps/${slug}/points/${id}`, { method: 'DELETE' })
        if (!res.ok) return
        setPoints((prev) => prev.filter((p) => p.id !== id))
        if (selectedPointId === id) setSelectedPointId(null)
        showNotice('Deleted point')
      } catch {
        showNotice('Failed to delete point')
      }
    },
    [slug, selectedPointId, showNotice]
  )

  const handleDeleteEdgeById = useCallback(
    async (id: number) => {
      try {
        const res = await fetch(`/api/maps/${slug}/edges/${id}`, { method: 'DELETE' })
        if (!res.ok) return
        setEdges((prev) => prev.filter((e) => e.id !== id))
        showNotice('Deleted edge')
      } catch {
        showNotice('Failed to delete edge')
      }
    },
    [slug, showNotice]
  )

  const handleToggleEdgeLock = useCallback(
    async (edge: MapEdge) => {
      try {
        const nextLocked = !edge.is_locked
        const res = await fetch(`/api/maps/${slug}/edges/${edge.id}`, {
          method: 'PATCH',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ is_locked: nextLocked }),
        })
        if (!res.ok) return
        const updated = (await res.json()) as MapEdge
        setEdges((prev) => prev.map((e) => (e.id === updated.id ? updated : e)))
        showNotice(nextLocked ? `Locked ${edge.kind} edge` : `Unlocked ${edge.kind} edge`)
      } catch {
        showNotice('Failed to update edge lock')
      }
    },
    [slug, showNotice]
  )

  const handleDeleteVertexById = useCallback(
    async (id: number) => {
      try {
        const res = await fetch(`/api/maps/${slug}/vertices/${id}`, { method: 'DELETE' })
        if (!res.ok) return
        setVertices((prev) => prev.filter((v) => v.id !== id))
        showNotice('Deleted vertex')
      } catch {
        showNotice('Failed to delete vertex')
      }
    },
    [slug, showNotice]
  )

  const handleDeletePathById = useCallback(
    async (id: number) => {
      try {
        const res = await fetch(`/api/maps/${slug}/paths/${id}`, { method: 'DELETE' })
        if (!res.ok) return
        setPaths((prev) => prev.filter((p) => p.id !== id))
        showNotice('Deleted path')
      } catch {
        showNotice('Failed to delete path')
      }
    },
    [slug, showNotice]
  )

  const selectedPoint = useMemo(
    () => points.find((p) => p.id === selectedPointId) ?? null,
    [points, selectedPointId]
  )

  // Incident features on the currently inspected hex (showing shared canonical edges & vertices).
  const inspectedFeatures = useMemo(() => {
    if (!selectedHex) {
      return { edges: [] as MapEdge[], vertices: [] as MapVertex[], points: [] as MapPoint[], paths: [] as MapPath[] }
    }
    const { q, r } = selectedHex
    const incEdges = edges.filter((e) => {
      const [h0, h1] = edgeIncidentHexes(e)
      return (h0.q === q && h0.r === r) || (h1.q === q && h1.r === r)
    })
    const incVertices = vertices.filter((v) => {
      const [h0, h1, h2] = vertexIncidentHexes(v)
      return (h0.q === q && h0.r === r) || (h1.q === q && h1.r === r) || (h2.q === q && h2.r === r)
    })
    const incPoints = points.filter((p) => p.q === q && p.r === r)
    const incPaths = paths.filter((p) => {
      try {
        const wps = JSON.parse(p.waypoints_json) as PathWaypoint[]
        return wps.some((wp) => wp.q === q && wp.r === r)
      } catch {
        return false
      }
    })
    return { edges: incEdges, vertices: incVertices, points: incPoints, paths: incPaths }
  }, [selectedHex, edges, vertices, points, paths])

  function selectLayer(layerSlug: string) {
    setActiveLayerSlug(layerSlug)
    setVisibleLayers((prev) => {
      if (prev.has(layerSlug)) return prev
      const next = new Set(prev)
      next.add(layerSlug)
      return next
    })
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

  async function toggleLayerLock(layer: LayerPayload) {
    const nextLocked = !layer.is_locked
    try {
      const res = await fetch(`/api/maps/${slug}/layers/${layer.id}`, {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ is_locked: nextLocked }),
      })
      if (!res.ok) throw new Error(`HTTP ${res.status}`)
      setLayers((prev) => prev.map((l) => (l.id === layer.id ? { ...l, is_locked: nextLocked } : l)))
      showNotice(`${layer.name} ${nextLocked ? 'locked' : 'unlocked'}`)
    } catch {
      showNotice(`Failed to update lock for ${layer.name}`)
    }
  }

  async function deleteCustomLayer(layer: LayerPayload) {
    if (CORE_LAYER_SLUGS.has(layer.slug)) return
    if (!window.confirm(`Delete custom layer "${layer.name}" and all of its painted data?`)) return
    try {
      const res = await fetch(`/api/maps/${slug}/layers/${layer.id}`, { method: 'DELETE' })
      if (!res.ok) throw new Error(`HTTP ${res.status}`)
      store.removeLayer(layer.id)
      canvasRef.current?.invalidateLayer(layer.id)
      setLayers((prev) => prev.filter((l) => l.id !== layer.id))
      if (activeLayerSlug === layer.slug) {
        setActiveLayerSlug('terrain')
      }
      setDirtyChunkCount(store.dirtyChunkCount())
      showNotice(`Deleted layer "${layer.name}"`)
    } catch {
      showNotice(`Failed to delete ${layer.name}`)
    }
  }

  function handleLayerCreated(created: LayerPayload) {
    store.registerLayer(created)
    setLayers((prev) => [...prev, created])
    setPaintValues((prev) => ({ ...prev, [created.id]: defaultPaintValue(created, meta) }))
    setActiveLayerSlug(created.slug)
    setVisibleLayers((prev) => new Set(prev).add(created.slug))
    showNotice(`Created layer "${created.name}"`)
  }

  function handleCategorySaved(saved: LayerCategory, isNew: boolean) {
    if (!activeLayer) return
    const layerId = activeLayer.id
    setLayers((prev) =>
      prev.map((l) => {
        if (l.id !== layerId) return l
        const nextCats = isNew
          ? [...l.categories, saved].sort((a, b) => a.code - b.code)
          : l.categories.map((c) => (c.code === saved.code ? saved : c))
        const updated = { ...l, categories: nextCats }
        store.registerLayer(updated)
        return updated
      })
    )
    if (isNew) {
      setActivePaintValue(saved.code)
    }
    window.setTimeout(() => canvasRef.current?.refreshPalettes(), 0)
    showNotice(isNew ? `Added category "${saved.label}"` : `Updated "${saved.label}"`)
  }

  function handleCategoryDeleted(code: number) {
    if (!activeLayer) return
    const layerId = activeLayer.id
    setLayers((prev) =>
      prev.map((l) => {
        if (l.id !== layerId) return l
        const updated = { ...l, categories: l.categories.filter((c) => c.code !== code) }
        store.registerLayer(updated)
        return updated
      })
    )
    window.setTimeout(() => canvasRef.current?.refreshPalettes(), 0)
    showNotice('Deleted category')
  }

  function handleSeedSynthetic() {
    store.seedSyntheticWorld(terrainLayer, landCoverLayer, elevationLayer)
    canvasRef.current?.invalidateAllTiles()
    setDirtyChunkCount(store.dirtyChunkCount())
    setDataRevision((r) => r + 1)
  }

  async function handleRunBenchmark() {
    if (benchmarkRunning || !canvasRef.current) return
    setBenchmarkRunning(true)
    setBenchmarkReport(null)
    try {
      const seedMs = store.seedSyntheticWorld(terrainLayer, landCoverLayer, elevationLayer)
      canvasRef.current.invalidateAllTiles()
      setDirtyChunkCount(store.dirtyChunkCount())
      setDataRevision((r) => r + 1)
      const report = await canvasRef.current.runBenchmark(seedMs)
      setBenchmarkReport(report)
    } finally {
      setBenchmarkRunning(false)
    }
  }

  const handleSample = useCallback(
    (value: number) => {
      if (!activeLayer) return
      setActivePaintValue(value)
      showNotice(`Sampled ${activeLayer.name}: ${formatLayerValue(activeLayer, value)}`)
    },
    [activeLayer, setActivePaintValue, showNotice]
  )

  const handleLockedAttempt = useCallback(() => {
    if (!activeLayer) return
    if (activeLayer.is_locked) {
      showNotice(`${activeLayer.name} is locked — unlock it in the Layers panel to paint`)
    } else {
      showNotice(`${activeLayer.name} (${activeLayer.storage_type}) cannot be painted with a brush`)
    }
  }, [activeLayer, showNotice])

  const hoveredElevation = useMemo(() => {
    if (!hoveredHex || !elevationLayer) return meta.default_elevation
    return store.getValue(elevationLayer.id, hoveredHex.col, hoveredHex.row)
  }, [hoveredHex, elevationLayer, store, meta.default_elevation, dataRevision])

  const hoveredActiveLabel = useMemo(() => {
    if (!hoveredHex || !activeLayer || !isDenseStorageType(activeLayer.storage_type)) return '—'
    const val = store.getValue(activeLayer.id, hoveredHex.col, hoveredHex.row)
    return formatLayerValue(activeLayer, val)
  }, [hoveredHex, activeLayer, store, dataRevision])

  const selectionStats = useMemo(() => {
    void selectionRev
    void dataRevision
    return computeSelectionStats(store, selectionMask, elevationLayer?.id)
  }, [store, selectionMask, elevationLayer?.id, selectionRev, dataRevision])

  // Read history state derived from historyRev so undo/redo UI stays reactive.
  const canUndo = useMemo(() => {
    void historyRev
    return history.canUndo()
  }, [history, historyRev])
  const canRedo = useMemo(() => {
    void historyRev
    return history.canRedo()
  }, [history, historyRev])
  const undoLabel = useMemo(() => {
    void historyRev
    return history.undoLabel()
  }, [history, historyRev])
  const redoLabel = useMemo(() => {
    void historyRev
    return history.redoLabel()
  }, [history, historyRev])

  const canManageCategories =
    Boolean(activeLayer) &&
    (activeLayer.storage_type === 'uint16' || activeLayer.storage_type === 'uint8') &&
    (activeLayer.categories.length > 0 || activeLayer.slug === 'terrain' || activeLayer.slug === 'land_cover')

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
              <DropdownItem disabled={dirtyChunkCount === 0 || saving} onClick={() => void handleSave()}>
                Save Changes
                <DropdownShortcut keys="⌘S" />
              </DropdownItem>
              <DropdownItem onClick={() => void handleCompact()}>Compact .ottomap</DropdownItem>
              <DropdownItem onClick={() => void handleDownloadOttomap()}>Download .ottomap</DropdownItem>
            </DropdownMenu>
          </Dropdown>

          <Dropdown>
            <DropdownButton plain className="px-2 py-1 text-xs font-normal text-zinc-300">
              Edit
            </DropdownButton>
            <DropdownMenu anchor="bottom start">
              <DropdownItem disabled={!canUndo} onClick={handleUndo}>
                {undoLabel ? `Undo ${undoLabel}` : 'Undo'}
                <DropdownShortcut keys="⌘Z" />
              </DropdownItem>
              <DropdownItem disabled={!canRedo} onClick={handleRedo}>
                {redoLabel ? `Redo ${redoLabel}` : 'Redo'}
                <DropdownShortcut keys="⇧⌘Z" />
              </DropdownItem>
              <DropdownDivider />
              <DropdownItem disabled={selectionStats.count === 0 && !selectedHex} onClick={handleCut}>
                Cut
                <DropdownShortcut keys="⌘X" />
              </DropdownItem>
              <DropdownItem disabled={selectionStats.count === 0 && !selectedHex} onClick={handleCopy}>
                Copy
                <DropdownShortcut keys="⌘C" />
              </DropdownItem>
              <DropdownItem disabled={!clipboard} onClick={handlePaste}>
                Paste
                <DropdownShortcut keys="⌘V" />
              </DropdownItem>
              <DropdownDivider />
              <DropdownItem
                disabled={selectionStats.count === 0 || !activeLayer}
                onClick={() => handleFillSelection(activePaintValue, 'Fill Selection')}
              >
                Fill Selection
              </DropdownItem>
              <DropdownItem
                disabled={selectionStats.count === 0 || !activeLayer}
                onClick={() => activeLayer && handleFillSelection(activeLayer.default_value, 'Erase Selection')}
              >
                Erase Selection
              </DropdownItem>
              <DropdownDivider />
              <DropdownItem onClick={handleSelectAll}>
                Select All
                <DropdownShortcut keys="⌘A" />
              </DropdownItem>
              <DropdownItem onClick={handleInvertSelection}>Invert Selection</DropdownItem>
              <DropdownItem disabled={selectionStats.count === 0} onClick={handleClearSelection}>
                Clear Selection
                <DropdownShortcut keys="Esc" />
              </DropdownItem>
              <DropdownDivider />
              <DropdownItem onClick={() => setAttributeDialogOpen(true)}>
                Select by Attribute…
                <DropdownShortcut keys="⇧⌘A" />
              </DropdownItem>
              <DropdownDivider />
              <DropdownItem disabled={selectionStats.count === 0} onClick={() => handleLockSelection(true)}>
                Lock Selected Hexes ({activeLayer?.name})
              </DropdownItem>
              <DropdownItem disabled={selectionStats.count === 0} onClick={() => handleLockSelection(false)}>
                Unlock Selected Hexes ({activeLayer?.name})
              </DropdownItem>
              <DropdownItem onClick={handleUnlockAllOnLayer}>
                Unlock All Hexes on {activeLayer?.name}
              </DropdownItem>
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
              <DropdownItem onClick={() => setShowLockOverlay((v) => !v)}>
                {showLockOverlay ? 'Hide Hex Lock Overlay' : 'Show Hex Lock Overlay'}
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
              <DropdownDivider />
              <DropdownItem onClick={() => void handleSaveCurrentView()}>
                Save Current View ({currentView?.name})
              </DropdownItem>
              <DropdownItem onClick={() => setViewDialogOpen(true)}>Save as New View…</DropdownItem>
            </DropdownMenu>
          </Dropdown>

          <Dropdown>
            <DropdownButton plain className="px-2 py-1 text-xs font-normal text-zinc-300">
              Map
            </DropdownButton>
            <DropdownMenu anchor="bottom start">
              <DropdownItem onClick={() => setNewLayerOpen(true)}>New Custom Layer…</DropdownItem>
              {canManageCategories && (
                <DropdownItem
                  onClick={() => {
                    setEditingCategory(null)
                    setCategoryDialogOpen(true)
                  }}
                >
                  Add Category to {activeLayer?.name}…
                </DropdownItem>
              )}
            </DropdownMenu>
          </Dropdown>

          <Dropdown>
            <DropdownButton plain className="px-2 py-1 text-xs font-normal text-zinc-300">
              Generate
            </DropdownButton>
            <DropdownMenu anchor="bottom start">
              <DropdownItem onClick={() => setElevGenOpen(true)}>Generate Elevation Terrain…</DropdownItem>
              <DropdownItem onClick={() => setHillshadeOpen(true)}>
                Recalculate Slope, Relief &amp; Hillshade…
              </DropdownItem>
              <DropdownItem onClick={() => void handleQuickHillshade()}>Quick Recompute Hillshade</DropdownItem>
              <DropdownDivider />
              <DropdownItem onClick={handleSeedSynthetic}>Seed Synthetic Preview</DropdownItem>
              <DropdownItem onClick={() => void handleRunBenchmark()}>Run 120-Frame Render Benchmark</DropdownItem>
              <DropdownDivider />
              <DropdownItem onClick={() => setHydrologyOpen(true)}>Drainage &amp; Basins…</DropdownItem>
              <DropdownItem onClick={() => setClimateOpen(true)}>Rainfall &amp; Biomes…</DropdownItem>
            </DropdownMenu>
          </Dropdown>

          <Dropdown>
            <DropdownButton plain className="px-2 py-1 text-xs font-normal text-zinc-300">
              Export
            </DropdownButton>
            <DropdownMenu anchor="bottom start">
              <DropdownItem
                onClick={() => {
                  setExportInitialFormat('pdf')
                  setExportDialogOpen(true)
                }}
              >
                Print / Export PDF…
              </DropdownItem>
              <DropdownItem
                onClick={() => {
                  setExportInitialFormat('svg')
                  setExportDialogOpen(true)
                }}
              >
                Export SVG…
              </DropdownItem>
              <DropdownItem
                onClick={() => {
                  setExportInitialFormat('png')
                  setExportDialogOpen(true)
                }}
              >
                Export PNG…
              </DropdownItem>
              <DropdownDivider />
              <DropdownItem
                onClick={() => {
                  setExportInitialFormat('json')
                  setExportDialogOpen(true)
                }}
              >
                Export Game Data (JSON)…
              </DropdownItem>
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
                disabled={tool.disabled}
                onClick={() => setActiveTool(tool.id)}
                title={tool.disabled ? `${tool.label} (Coming in Milestone 5)` : `${tool.label} (${tool.key})`}
                className={`flex items-center gap-1.5 rounded px-2.5 py-1 transition disabled:cursor-not-allowed disabled:opacity-35 ${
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

          {(activeTool === 'brush' || activeTool === 'erase') && (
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

          {activeTool === 'select' && (
            <div className="ml-2 flex items-center gap-1 border-l border-zinc-800 pl-3">
              {SELECT_SUBMODES.map((m) => (
                <button
                  key={m.id}
                  type="button"
                  onClick={() => setSelectSubMode(m.id)}
                  title={m.title}
                  className={`rounded px-2 py-0.5 text-[11px] transition ${
                    selectSubMode === m.id
                      ? 'bg-zinc-100 font-medium text-zinc-950'
                      : 'bg-zinc-800/80 text-zinc-300 hover:bg-zinc-700'
                  }`}
                >
                  {m.label}
                </button>
              ))}
              <button
                type="button"
                onClick={() => setAttributeDialogOpen(true)}
                title="Select by Attribute (⇧⌘A)"
                className="ml-1 flex items-center gap-1 rounded bg-sky-500/15 px-2 py-0.5 text-[11px] text-sky-300 ring-1 ring-sky-500/30 hover:bg-sky-500/25"
              >
                <FunnelIcon className="size-3" />
                <span>Query</span>
              </button>
            </div>
          )}

          {activeTool === 'rect' && (
            <div className="ml-2 flex items-center gap-1.5 border-l border-zinc-800 pl-3 text-zinc-400">
              <button
                type="button"
                onClick={() => setRectOutlineOnly(false)}
                className={`rounded px-2 py-0.5 text-[11px] ${
                  !rectOutlineOnly ? 'bg-zinc-100 font-medium text-zinc-950' : 'bg-zinc-800 text-zinc-300 hover:bg-zinc-700'
                }`}
              >
                Filled
              </button>
              <button
                type="button"
                onClick={() => setRectOutlineOnly(true)}
                className={`rounded px-2 py-0.5 text-[11px] ${
                  rectOutlineOnly ? 'bg-zinc-100 font-medium text-zinc-950' : 'bg-zinc-800 text-zinc-300 hover:bg-zinc-700'
                }`}
              >
                Outline
              </button>
            </div>
          )}

          {activeTool === 'elevate' && (
            <div className="ml-2 flex items-center gap-2 border-l border-zinc-800 pl-3 text-zinc-400">
              <div className="flex items-center gap-0.5">
                {SCULPT_MODES.map((m) => (
                  <button
                    key={m.id}
                    type="button"
                    onClick={() => setSculptMode(m.id)}
                    title={m.title}
                    className={`rounded px-1.5 py-0.5 text-[11px] transition ${
                      sculptMode === m.id
                        ? 'bg-zinc-100 font-medium text-zinc-950'
                        : 'bg-zinc-800/80 text-zinc-300 hover:bg-zinc-700'
                    }`}
                  >
                    {m.label}
                  </button>
                ))}
              </div>
              <span className="text-[11px]">R</span>
              <input
                type="range"
                min={0}
                max={12}
                value={brushRadius}
                onChange={(e) => setBrushRadius(Number(e.target.value))}
                className="h-1.5 w-14 accent-sky-400"
                title={`Radius: ${brushRadius} hexes`}
              />
              <span className="text-[11px]">Str</span>
              <input
                type="range"
                min={25}
                max={500}
                step={25}
                value={sculptStrength}
                onChange={(e) => setSculptStrength(Number(e.target.value))}
                className="h-1.5 w-16 accent-sky-400"
                title={`Strength: ${sculptStrength} m`}
              />
              <span className="w-11 font-mono text-[11px] text-zinc-200">{sculptStrength}m</span>
              <button
                type="button"
                onClick={() =>
                  setSculptFalloff((f) => (f === 'smooth' ? 'linear' : f === 'linear' ? 'flat' : 'smooth'))
                }
                className="rounded bg-zinc-800 px-1.5 py-0.5 text-[11px] text-zinc-300 capitalize hover:bg-zinc-700"
                title="Cycle brush falloff curve (Smooth / Linear / Flat)"
              >
                {sculptFalloff}
              </button>
              <label className="flex cursor-pointer items-center gap-1 text-[11px] text-zinc-300" title="Auto-lock sculpted hexes against future regeneration">
                <input
                  type="checkbox"
                  checked={sculptAutoLock}
                  onChange={(e) => setSculptAutoLock(e.target.checked)}
                  className="size-3 accent-amber-400"
                />
                Lock
              </label>
              <button
                type="button"
                onClick={() => void handleQuickHillshade()}
                className="rounded bg-sky-500/15 px-2 py-0.5 text-[11px] font-medium text-sky-300 ring-1 ring-sky-500/30 hover:bg-sky-500/25"
                title="Save elevation and recompute Slope, Local Relief & Hillshade"
              >
                Hillshade
              </button>
            </div>
          )}
        </div>

        <div className="flex items-center gap-1.5">
          <button
            type="button"
            disabled={!canUndo}
            onClick={handleUndo}
            title={undoLabel ? `Undo ${undoLabel} (⌘Z)` : 'Undo (⌘Z)'}
            className="rounded p-1 text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100 disabled:cursor-not-allowed disabled:opacity-30"
          >
            <ArrowUturnLeftIcon className="size-4" />
          </button>
          <button
            type="button"
            disabled={!canRedo}
            onClick={handleRedo}
            title={redoLabel ? `Redo ${redoLabel} (⇧⌘Z)` : 'Redo (⇧⌘Z)'}
            className="rounded p-1 text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100 disabled:cursor-not-allowed disabled:opacity-30"
          >
            <ArrowUturnRightIcon className="size-4" />
          </button>

          <div className="mx-1 h-4 w-px bg-zinc-800" />
          <button
            type="button"
            disabled={dirtyChunkCount === 0 || saving}
            onClick={() => void handleSave()}
            className={`flex items-center gap-1 rounded px-2.5 py-1 font-medium transition ${
              dirtyChunkCount > 0
                ? 'bg-emerald-500/20 text-emerald-300 ring-1 ring-emerald-500/40 hover:bg-emerald-500/30'
                : 'bg-zinc-800/60 text-zinc-500'
            } disabled:cursor-not-allowed`}
            title="Save dirty chunks to SQLite (⌘S)"
          >
            <ArrowDownTrayIcon className="size-3.5" />
            <span>{saving ? 'Saving…' : dirtyChunkCount > 0 ? `Save (${dirtyChunkCount})` : 'Saved'}</span>
          </button>

          <div className="mx-1 h-4 w-px bg-zinc-800" />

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
                <div className="mb-1.5 flex items-center justify-between">
                  <span className="text-[11px] font-semibold tracking-wider text-zinc-400 uppercase">
                    Named View
                  </span>
                  <div className="flex items-center gap-1">
                    {currentView && (
                      <button
                        type="button"
                        onClick={() => void handleSaveCurrentView()}
                        className="rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] text-zinc-300 hover:bg-zinc-700 hover:text-white"
                        title={`Save current visibility & opacity to "${currentView.name}"`}
                      >
                        Save
                      </button>
                    )}
                    <button
                      type="button"
                      onClick={() => setViewDialogOpen(true)}
                      className="inline-flex items-center gap-0.5 rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] font-medium text-zinc-300 hover:bg-zinc-700 hover:text-white"
                      title="Save current visibility & opacity as a new Named View"
                    >
                      <PlusIcon className="size-3" />
                      <span>New</span>
                    </button>
                  </div>
                </div>
                <div className="flex flex-wrap gap-1">
                  {views.map((view) => {
                    const isCustom = !CORE_VIEW_SLUGS.has(view.slug)
                    return (
                      <div key={view.slug} className="group inline-flex items-center">
                        <button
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
                        {isCustom && (
                          <button
                            type="button"
                            onClick={() => void handleDeleteView(view)}
                            className="-ml-0.5 rounded p-0.5 text-zinc-500 hover:text-red-400"
                            title={`Delete view "${view.name}"`}
                          >
                            <TrashIcon className="size-3" />
                          </button>
                        )}
                      </div>
                    )
                  })}
                </div>
              </div>

              <div className="min-h-0 flex-1 overflow-y-auto p-2.5">
                {/* Feature Overlays */}
                <div className="mb-4">
                  <div className="mb-1.5 text-[11px] font-semibold tracking-wider text-zinc-400 uppercase">
                    Features &amp; Presentation
                  </div>
                  <div className="space-y-1">
                    {FEATURE_OVERLAYS.map((ov) => {
                      const isHexOutlines = ov.slug === 'hex_outlines'
                      const visible = isHexOutlines ? showOutlines : visibleLayers.has(ov.slug)
                      const opacity = layerOpacity[ov.slug] ?? 100
                      return (
                        <div key={ov.slug} className="rounded px-2 py-1 hover:bg-zinc-800/70">
                          <div className="flex items-center gap-1.5 text-xs">
                            <button
                              type="button"
                              onClick={() => {
                                if (isHexOutlines) setShowOutlines((v) => !v)
                                else toggleLayerVisibility(ov.slug)
                              }}
                              className="text-zinc-400 hover:text-white"
                              title={visible ? `Hide ${ov.label}` : `Show ${ov.label}`}
                            >
                              {visible ? (
                                <EyeIcon className="size-3.5 text-sky-400" />
                              ) : (
                                <EyeSlashIcon className="size-3.5" />
                              )}
                            </button>
                            <span className={`flex-1 truncate ${visible ? 'text-zinc-200' : 'text-zinc-500'}`}>
                              {ov.label}
                            </span>
                            {ov.hasOpacity && visible && (
                              <input
                                type="range"
                                min={10}
                                max={100}
                                value={opacity}
                                onChange={(e) =>
                                  setLayerOpacity((p) => ({ ...p, [ov.slug]: Number(e.target.value) }))
                                }
                                title={`${ov.label} opacity: ${opacity}%`}
                                className="h-1 w-14 accent-sky-400"
                              />
                            )}
                          </div>
                        </div>
                      )
                    })}
                  </div>
                </div>
                <LayerGroup
                  title="Data Layers"
                  layers={dataLayers}
                  activeSlug={activeLayerSlug}
                  visibleLayers={visibleLayers}
                  layerOpacity={layerOpacity}
                  onSelect={selectLayer}
                  onToggleVisible={toggleLayerVisibility}
                  onToggleLock={(l) => void toggleLayerLock(l)}
                  onDelete={(l) => void deleteCustomLayer(l)}
                  onOpacityChange={(s, val) => setLayerOpacity((p) => ({ ...p, [s]: val }))}
                  headerAction={
                    <button
                      type="button"
                      onClick={() => setNewLayerOpen(true)}
                      className="inline-flex items-center gap-0.5 rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] font-medium text-zinc-300 hover:bg-zinc-700 hover:text-white"
                      title="Add custom data layer"
                    >
                      <PlusIcon className="size-3" />
                      <span>New</span>
                    </button>
                  }
                />

                <div className="mt-4">
                  <LayerGroup
                    title="Derived Layers"
                    layers={derivedLayers}
                    activeSlug={activeLayerSlug}
                    visibleLayers={visibleLayers}
                    layerOpacity={layerOpacity}
                    onSelect={selectLayer}
                    onToggleVisible={toggleLayerVisibility}
                    onToggleLock={(l) => void toggleLayerLock(l)}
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
              {activeLayer && (
                <MapCanvas
                  ref={canvasRef}
                  meta={meta}
                  store={store}
                  selectionMask={selectionMask}
                  activeLayer={activeLayer}
                  elevationLayer={elevationLayer ?? null}
                  renderLayers={renderLayers}
                  activeTool={activeTool}
                  selectSubMode={selectSubMode}
                  sculptMode={sculptMode}
                  sculptStrength={sculptStrength}
                  sculptFalloff={sculptFalloff}
                  sculptAutoLock={sculptAutoLock}
                  showLockOverlay={showLockOverlay}
                  brushRadius={brushRadius}
                  rectOutlineOnly={rectOutlineOnly}
                  paintValue={activePaintValue}
                  showOutlines={showOutlines}
                  featureScene={featureScene}
                  draftPathWaypoints={draftPathWaypoints}
                  selectedHex={selectedHex}
                  selectedPointId={selectedPointId}
                  onHover={setHoveredHex}
                  onSelect={setSelectedHex}
                  onSelectionChange={handleSelectionChange}
                  onSample={handleSample}
                  onCommitCommand={handleCommitCommand}
                  onLockedAttempt={handleLockedAttempt}
                  onStats={setFrameStats}
                  onEdgeAction={(edge, remove) => void handleEdgeAction(edge, remove)}
                  onVertexAction={(vertex, remove) => void handleVertexAction(vertex, remove)}
                  onRoadWaypointAdd={handleRoadWaypointAdd}
                  onRoadFinish={() => void handleRoadFinish()}
                  onPointClick={(pick, ox, oy, hit) => void handlePointClick(pick, ox, oy, hit)}
                />
              )}

              {/* Selection Action Bar */}
              {selectionStats.count > 0 && (
                <div className="absolute top-2.5 left-1/2 flex -translate-x-1/2 items-center gap-2 rounded-md border border-sky-500/40 bg-zinc-900/95 px-2.5 py-1 text-xs shadow-lg backdrop-blur-xs">
                  <span className="font-mono text-sky-300">
                    {selectionStats.count.toLocaleString()} selected
                  </span>
                  <div className="h-3.5 w-px bg-zinc-700" />
                  <button
                    type="button"
                    onClick={() => handleFillSelection(activePaintValue, 'Fill Selection')}
                    className="rounded bg-sky-500/20 px-2 py-0.5 text-[11px] font-medium text-sky-200 hover:bg-sky-500/35"
                    title="Fill selected hexes on active layer with current paint value"
                  >
                    Fill
                  </button>
                  <button
                    type="button"
                    onClick={() => activeLayer && handleFillSelection(activeLayer.default_value, 'Erase Selection')}
                    className="rounded bg-zinc-800 px-2 py-0.5 text-[11px] text-zinc-200 hover:bg-zinc-700"
                    title="Reset selected hexes to layer default (Backspace)"
                  >
                    Erase
                  </button>
                  <button
                    type="button"
                    onClick={() => handleLockSelection(true)}
                    className="rounded bg-amber-500/15 px-2 py-0.5 text-[11px] text-amber-300 hover:bg-amber-500/25"
                    title="Lock selected hexes on active layer against regeneration"
                  >
                    Lock
                  </button>
                  <button
                    type="button"
                    onClick={() => handleLockSelection(false)}
                    className="rounded bg-zinc-800 px-2 py-0.5 text-[11px] text-zinc-300 hover:bg-zinc-700"
                    title="Unlock selected hexes on active layer"
                  >
                    Unlock
                  </button>
                  <button
                    type="button"
                    onClick={handleInvertSelection}
                    className="rounded bg-zinc-800 px-2 py-0.5 text-[11px] text-zinc-300 hover:bg-zinc-700"
                  >
                    Invert
                  </button>
                  <button
                    type="button"
                    onClick={handleClearSelection}
                    className="rounded px-1.5 py-0.5 text-[11px] text-zinc-400 hover:bg-zinc-800 hover:text-white"
                    title="Clear selection (Esc)"
                  >
                    Clear
                  </button>
                </div>
              )}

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

              {/* Transient status notice */}
              {statusNotice && (
                <div className="pointer-events-none absolute bottom-3 left-1/2 -translate-x-1/2 rounded-md border border-zinc-700 bg-zinc-900/95 px-3 py-1.5 text-xs text-zinc-100 shadow-lg backdrop-blur-xs">
                  {statusNotice}
                </div>
              )}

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
                <div className="mb-2 flex items-center justify-between gap-2">
                  <span className="truncate text-[11px] font-semibold tracking-wider text-zinc-400 uppercase">
                    {FEATURE_TOOLS.has(activeTool) ? `Feature · ${activeTool}` : `Palette · ${activeLayer?.name}`}
                  </span>
                  <div className="flex items-center gap-1.5">
                    {!FEATURE_TOOLS.has(activeTool) && canManageCategories && (
                      <button
                        type="button"
                        onClick={() => {
                          setEditingCategory(null)
                          setCategoryDialogOpen(true)
                        }}
                        className="inline-flex items-center gap-0.5 rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] font-medium text-zinc-300 hover:bg-zinc-700 hover:text-white"
                        title="Add custom category"
                      >
                        <PlusIcon className="size-3" />
                        <span>Add</span>
                      </button>
                    )}
                    {!FEATURE_TOOLS.has(activeTool) && (
                      <span className="font-mono text-[10px] text-zinc-500">{activeLayer?.storage_type}</span>
                    )}
                  </div>
                </div>

                {FEATURE_TOOLS.has(activeTool) ? (
                  <FeaturePalette
                    tool={activeTool}
                    symbols={symbols}
                    riverWidth={riverWidth}
                    riverName={riverName}
                    riverLocked={riverLocked}
                    borderKind={borderKind}
                    borderName={borderName}
                    vertexKind={vertexKind}
                    vertexName={vertexName}
                    roadKind={roadKind}
                    roadName={roadName}
                    draftWaypoints={draftPathWaypoints}
                    pointName={pointName}
                    pointSymbolId={pointSymbolId}
                    selectedPoint={selectedPoint}
                    onRiverWidthChange={setRiverWidth}
                    onRiverNameChange={setRiverName}
                    onRiverLockedChange={setRiverLocked}
                    onBorderKindChange={setBorderKind}
                    onBorderNameChange={setBorderName}
                    onVertexKindChange={setVertexKind}
                    onVertexNameChange={setVertexName}
                    onRoadKindChange={setRoadKind}
                    onRoadNameChange={setRoadName}
                    onRoadFinish={() => void handleRoadFinish()}
                    onRoadCancel={() => setDraftPathWaypoints([])}
                    onPointNameChange={setPointName}
                    onPointSymbolChange={setPointSymbolId}
                    onOpenSymbolDialog={() => setSymbolDialogOpen(true)}
                    onUpdateSelectedPoint={(n, sid) => void handleUpdateSelectedPoint(n, sid)}
                    onDeleteSelectedPoint={(id) => void handleDeletePoint(id)}
                  />
                ) : activeLayer && activeLayer.categories.length > 0 ? (
                  <div className="min-h-0 flex-1 space-y-3 overflow-y-auto pr-1">
                    {Array.from(groupedCategories.entries()).map(([domain, cats]) => (
                      <div key={domain}>
                        <div className="mb-1 text-[10px] font-medium tracking-wider text-zinc-500 uppercase">
                          {domain.replace('_', ' ')}
                        </div>
                        <div className="grid grid-cols-1 gap-1">
                          {cats.map((cat) => {
                            const selected = activePaintValue === cat.code
                            return (
                              <div
                                key={cat.code}
                                className={`group flex items-center gap-1 rounded pr-1 transition ${
                                  selected
                                    ? 'bg-sky-500/20 text-white ring-1 ring-sky-500/50'
                                    : 'text-zinc-300 hover:bg-zinc-800'
                                }`}
                              >
                                <button
                                  type="button"
                                  onClick={() => setActivePaintValue(cat.code)}
                                  className="flex min-w-0 flex-1 items-center gap-2 px-2 py-1 text-left text-xs"
                                >
                                  <span
                                    className="size-3.5 shrink-0 rounded-xs border border-white/15"
                                    style={{ backgroundColor: cat.color_hex }}
                                  />
                                  <span className="truncate">{cat.label}</span>
                                </button>
                                <button
                                  type="button"
                                  onClick={() => {
                                    setEditingCategory(cat)
                                    setCategoryDialogOpen(true)
                                  }}
                                  className="rounded p-1 text-zinc-500 opacity-0 transition group-hover:opacity-100 hover:text-zinc-200"
                                  title={`Edit ${cat.label}`}
                                >
                                  <PencilSquareIcon className="size-3.5" />
                                </button>
                              </div>
                            )
                          })}
                        </div>
                      </div>
                    ))}
                  </div>
                ) : activeLayer && isDenseStorageType(activeLayer.storage_type) ? (
                  <NumericPaintControl
                    layer={activeLayer}
                    value={activePaintValue}
                    onChange={setActivePaintValue}
                  />
                ) : (
                  <div className="rounded-lg border border-zinc-800 bg-zinc-950/60 p-3 text-xs text-zinc-400">
                    <div>
                      Non-grid layer ({activeLayer?.storage_type}). Brush painting applies to dense grid layers.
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
                    {selectedHex ? `(${selectedHex.col}, ${selectedHex.row})` : 'Click a hex (V)'}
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
                  {selectedHex &&
                    (inspectedFeatures.edges.length > 0 ||
                      inspectedFeatures.vertices.length > 0 ||
                      inspectedFeatures.points.length > 0 ||
                      inspectedFeatures.paths.length > 0) && (
                      <div className="mb-2 space-y-1 rounded border border-zinc-800 bg-zinc-950/70 p-2">
                        <div className="text-[10px] font-semibold tracking-wider text-zinc-500 uppercase">
                          Features on Hex
                        </div>
                        {inspectedFeatures.points.map((pt) => (
                          <div key={`pt-${pt.id}`} className="flex items-center justify-between gap-1 text-[11px]">
                            <span className="truncate text-amber-300">● {pt.name}</span>
                            <button
                              type="button"
                              onClick={() => void handleDeletePoint(pt.id)}
                              className="text-zinc-500 hover:text-red-400"
                              title="Delete point"
                            >
                              <TrashIcon className="size-3" />
                            </button>
                          </div>
                        ))}
                        {inspectedFeatures.edges.map((e) => (
                          <div key={`edge-${e.id}`} className="flex items-center justify-between gap-1 text-[11px]">
                            <span className="truncate text-sky-300">
                              ━ {e.kind}
                              {e.name ? ` · ${e.name}` : ` (${e.q},${e.r}:${e.dir})`}
                            </span>
                            <div className="flex shrink-0 items-center gap-1">
                              <button
                                type="button"
                                onClick={() => void handleToggleEdgeLock(e)}
                                className={
                                  e.is_locked
                                    ? 'text-amber-400 hover:text-amber-300'
                                    : 'text-zinc-500 hover:text-zinc-200'
                                }
                                title={e.is_locked ? 'Unlock edge (allow regeneration)' : 'Lock edge (preserve on regeneration)'}
                              >
                                {e.is_locked ? (
                                  <LockClosedIcon className="size-3" />
                                ) : (
                                  <LockOpenIcon className="size-3" />
                                )}
                              </button>
                              <button
                                type="button"
                                onClick={() => void handleDeleteEdgeById(e.id)}
                                className="text-zinc-500 hover:text-red-400"
                                title="Delete canonical edge"
                              >
                                <TrashIcon className="size-3" />
                              </button>
                            </div>
                          </div>
                        ))}
                        {inspectedFeatures.vertices.map((v) => (
                          <div key={`vtx-${v.id}`} className="flex items-center justify-between gap-1 text-[11px]">
                            <span className="truncate text-teal-300">
                              ◆ {v.kind}
                              {v.name ? ` · ${v.name}` : ` (${v.q},${v.r}#${v.corner})`}
                            </span>
                            <button
                              type="button"
                              onClick={() => void handleDeleteVertexById(v.id)}
                              className="text-zinc-500 hover:text-red-400"
                              title="Delete canonical vertex"
                            >
                              <TrashIcon className="size-3" />
                            </button>
                          </div>
                        ))}
                        {inspectedFeatures.paths.map((p) => (
                          <div key={`path-${p.id}`} className="flex items-center justify-between gap-1 text-[11px]">
                            <span className="truncate text-amber-200">
                              〰 {p.kind.replace('_', ' ')}
                              {p.name ? ` · ${p.name}` : ''}
                            </span>
                            <button
                              type="button"
                              onClick={() => void handleDeletePathById(p.id)}
                              className="text-zinc-500 hover:text-red-400"
                              title="Delete path"
                            >
                              <TrashIcon className="size-3" />
                            </button>
                          </div>
                        ))}
                      </div>
                    )}
                  {layers.map((l) => {
                    const isDense = isDenseStorageType(l.storage_type)
                    const val =
                      selectedHex && isDense
                        ? store.getValue(l.id, selectedHex.col, selectedHex.row)
                        : l.default_value
                    const hexLocked = selectedHex && isDense ? store.isHexLocked(l.id, selectedHex.col, selectedHex.row) : false
                    const cat = l.categories.length > 0 ? l.categories.find((c) => c.code === val) : undefined
                    const isActive = l.slug === activeLayerSlug
                    return (
                      <div
                        key={l.slug}
                        className={`flex w-full items-center justify-between gap-1 rounded px-2 py-1 text-[11px] transition ${
                          isActive
                            ? 'bg-sky-500/15 text-white ring-1 ring-sky-500/30'
                            : 'bg-zinc-950/50 hover:bg-zinc-800/70'
                        }`}
                      >
                        <button
                          type="button"
                          onClick={() => selectLayer(l.slug)}
                          className="flex min-w-0 flex-1 items-center justify-between gap-2 text-left"
                        >
                          <span className="truncate text-zinc-400">{l.name}</span>
                          <span className="flex shrink-0 items-center gap-1.5 font-mono text-zinc-200">
                            {cat && (
                              <span
                                className="size-2.5 rounded-xs border border-white/15"
                                style={{ backgroundColor: cat.color_hex }}
                              />
                            )}
                            <span>{formatLayerValue(l, val)}</span>
                          </span>
                        </button>
                        {selectedHex && isDense && (
                          <button
                            type="button"
                            onClick={() => handleToggleHexLock(l, selectedHex.col, selectedHex.row)}
                            title={
                              hexLocked
                                ? `Hex (${selectedHex.col},${selectedHex.row}) is locked on ${l.name} — click to unlock`
                                : `Lock hex (${selectedHex.col},${selectedHex.row}) on ${l.name} against regeneration`
                            }
                            className={`ml-0.5 rounded p-0.5 transition ${
                              hexLocked
                                ? 'text-amber-400 hover:bg-amber-500/15'
                                : 'text-zinc-600 hover:bg-zinc-800 hover:text-zinc-300'
                            }`}
                          >
                            {hexLocked ? <LockClosedIcon className="size-3" /> : <LockOpenIcon className="size-3" />}
                          </button>
                        )}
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
          <span>Axial: {hoveredHex ? `${hoveredHex.q}, ${hoveredHex.r}` : '—'}</span>
          <span>Offset: {hoveredHex ? `${hoveredHex.col}, ${hoveredHex.row}` : '—'}</span>
          <span>
            {activeLayer?.name}: <span className="text-zinc-200">{hoveredActiveLabel}</span>
          </span>
          <span>Elev: {Math.round(hoveredElevation)} m</span>
          <span>
            Wrap: {meta.wrap_x ? 'X' : '—'} / {meta.wrap_y ? 'Y' : '—'}
          </span>
          {selectionStats.count > 0 && (
            <span className="text-sky-400">
              Sel: {selectionStats.count.toLocaleString()}
              {selectionStats.avgElevation !== null && ` (avg ${Math.round(selectionStats.avgElevation)} m)`}
            </span>
          )}
        </div>
        <div className="flex items-center gap-4">
          <span>Space+Drag to pan</span>
          <span>Scale: {((meta.apothem_meters * 2) / 1000).toFixed(1)} km</span>
          <span>Zoom: {frameStats.zoomPercent}%</span>
          {saving ? (
            <span className="text-sky-400">Saving…</span>
          ) : dirtyChunkCount > 0 ? (
            <span className="text-amber-400">
              {dirtyChunkCount} unsaved chunk{dirtyChunkCount === 1 ? '' : 's'}
            </span>
          ) : (
            <span className="text-emerald-400">Saved</span>
          )}
        </div>
      </footer>

      <NewMapDialog open={newMapOpen} onClose={() => setNewMapOpen(false)} />
      <NewLayerDialog
        slug={slug}
        open={newLayerOpen}
        onClose={() => setNewLayerOpen(false)}
        onCreated={handleLayerCreated}
      />
      {activeLayer && (
        <CategoryDialog
          slug={slug}
          layer={activeLayer}
          editing={editingCategory}
          open={categoryDialogOpen}
          onClose={() => setCategoryDialogOpen(false)}
          onSaved={handleCategorySaved}
          onDeleted={handleCategoryDeleted}
        />
      )}
      <SelectByAttributeDialog
        open={attributeDialogOpen}
        onClose={() => setAttributeDialogOpen(false)}
        layers={layers}
        store={store}
        selectionMask={selectionMask}
        activeLayer={activeLayer}
        onSelectionApplied={handleAttributeSelectionApplied}
        onSelectAndFill={handleAttributeSelectAndFill}
      />
      <ViewDialog
        slug={slug}
        open={viewDialogOpen}
        currentConfig={currentViewConfig}
        onClose={() => setViewDialogOpen(false)}
        onCreated={handleViewCreated}
      />
      <SymbolDialog
        slug={slug}
        open={symbolDialogOpen}
        onClose={() => setSymbolDialogOpen(false)}
        onCreated={handleSymbolCreated}
      />
      <ExportDialog
        slug={slug}
        meta={meta}
        views={views}
        activeViewSlug={activeViewSlug}
        visibleLayers={Array.from(visibleLayers)}
        layerOpacity={layerOpacity}
        open={exportDialogOpen}
        initialFormat={exportInitialFormat}
        dirtyChunkCount={dirtyChunkCount}
        onBeforeExport={handleSave}
        onClose={() => setExportDialogOpen(false)}
      />
      <ElevationGenerateDialog
        slug={slug}
        open={elevGenOpen}
        lockedElevationCount={elevationLayer ? store.lockedHexCount(elevationLayer.id) : 0}
        onClose={() => setElevGenOpen(false)}
        onBeforeGenerate={handleSave}
        onGenerated={handleElevationGenerated}
      />
      <HillshadeDialog
        slug={slug}
        open={hillshadeOpen}
        onClose={() => setHillshadeOpen(false)}
        onBeforeDerive={handleSave}
        onDerived={handleHillshadeDerived}
      />
      <HydrologyDialog
        slug={slug}
        open={hydrologyOpen}
        onClose={() => setHydrologyOpen(false)}
        onBeforeRun={handleSave}
        onCompleted={handleHydrologyCompleted}
      />
      <ClimateDialog
        slug={slug}
        open={climateOpen}
        onClose={() => setClimateOpen(false)}
        onBeforeRun={handleSave}
        onCompleted={handleClimateCompleted}
      />
    </div>
  )
}

interface NumericPaintControlProps {
  layer: LayerPayload
  value: number
  onChange: (value: number) => void
}

function NumericPaintControl({ layer, value, onChange }: NumericPaintControlProps) {
  const cfg = numericRangeForLayer(layer)
  return (
    <div className="space-y-3 rounded-lg border border-zinc-800 bg-zinc-950/60 p-3 text-xs">
      <div className="flex items-center justify-between">
        <span className="text-zinc-400">Paint value</span>
        <span className="font-mono text-zinc-100">{formatLayerValue(layer, value)}</span>
      </div>

      <input
        type="range"
        min={cfg.min}
        max={cfg.max}
        step={cfg.step}
        value={Math.max(cfg.min, Math.min(cfg.max, value))}
        onChange={(e) => onChange(Number(e.target.value))}
        className="h-1.5 w-full accent-sky-400"
      />

      <div className="flex items-center gap-2">
        <input
          type="number"
          step={cfg.step}
          value={value}
          onChange={(e) => onChange(Number(e.target.value))}
          className="w-full rounded border border-zinc-700 bg-zinc-900 px-2 py-1 font-mono text-xs text-zinc-100 focus:border-sky-500 focus:outline-none"
        />
        {layer.unit && <span className="shrink-0 font-mono text-zinc-500">{layer.unit}</span>}
      </div>

      {cfg.presets && (
        <div className="flex flex-wrap gap-1 pt-1">
          {cfg.presets.map((p) => (
            <button
              key={p}
              type="button"
              onClick={() => onChange(p)}
              className={`rounded px-1.5 py-0.5 font-mono text-[10px] transition ${
                value === p ? 'bg-sky-500/25 text-sky-300 ring-1 ring-sky-500/40' : 'bg-zinc-800 text-zinc-300 hover:bg-zinc-700'
              }`}
            >
              {formatLayerValue(layer, p)}
            </button>
          ))}
        </div>
      )}

      <div className="font-mono text-[10px] text-zinc-500">
        Eraser resets to default ({formatLayerValue(layer, layer.default_value)})
      </div>
    </div>
  )
}

interface LayerGroupProps {
  title: string
  layers: LayerPayload[]
  activeSlug: string
  visibleLayers: Set<string>
  layerOpacity: Record<string, number>
  headerAction?: React.ReactNode
  onSelect: (slug: string) => void
  onToggleVisible: (slug: string) => void
  onToggleLock: (layer: LayerPayload) => void
  onDelete?: (layer: LayerPayload) => void
  onOpacityChange: (slug: string, opacity: number) => void
}

function LayerGroup({
  title,
  layers,
  activeSlug,
  visibleLayers,
  layerOpacity,
  headerAction,
  onSelect,
  onToggleVisible,
  onToggleLock,
  onDelete,
  onOpacityChange,
}: LayerGroupProps) {
  return (
    <div>
      <div className="mb-1.5 flex items-center justify-between">
        <span className="text-[11px] font-semibold tracking-wider text-zinc-400 uppercase">{title}</span>
        {headerAction}
      </div>
      <div className="space-y-1">
        {layers.map((layer) => {
          const active = layer.slug === activeSlug
          const visible = visibleLayers.has(layer.slug)
          const opacity = layerOpacity[layer.slug] ?? 100
          const isCustom = !CORE_LAYER_SLUGS.has(layer.slug)

          return (
            <div
              key={layer.slug}
              className={`group rounded px-2 py-1.5 transition ${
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
                {isCustom && onDelete && (
                  <button
                    type="button"
                    onClick={() => onDelete(layer)}
                    className="text-zinc-500 opacity-0 transition group-hover:opacity-100 hover:text-red-400"
                    title={`Delete ${layer.name}`}
                  >
                    <TrashIcon className="size-3" />
                  </button>
                )}
                <button
                  type="button"
                  onClick={() => onToggleLock(layer)}
                  className="hover:opacity-80"
                  title={layer.is_locked ? 'Unlock layer' : 'Lock layer'}
                >
                  {layer.is_locked ? (
                    <LockClosedIcon className="size-3 text-amber-400" />
                  ) : (
                    <LockOpenIcon className="size-3 text-zinc-600 hover:text-zinc-400" />
                  )}
                </button>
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
