import { Head } from '@inertiajs/react'
import {
  ArrowLeftIcon,
  CursorArrowRaysIcon,
  EyeIcon,
  EyeSlashIcon,
  EyeDropperIcon,
  LockClosedIcon,
  LockOpenIcon,
  PaintBrushIcon,
  PencilIcon,
  ScaleIcon,
  Squares2X2Icon,
  SwatchIcon,
} from '@heroicons/react/20/solid'
import { useMemo, useState } from 'react'
import { Group, Panel, Separator } from 'react-resizable-panels'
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
  const [newMapOpen, setNewMapOpen] = useState(false)

  const activeLayer = useMemo(
    () => layers.find((l) => l.slug === activeLayerSlug) ?? layers[0],
    [layers, activeLayerSlug]
  )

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

  const chunkCountX = Math.ceil(meta.cols / meta.chunk_size)
  const chunkCountY = Math.ceil(meta.rows / meta.chunk_size)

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
              <DropdownItem disabled>Elevation &amp; Relief</DropdownItem>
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
        </div>

        {activeTool === 'brush' && (
          <div className="flex items-center gap-2 text-zinc-400">
            <span>Radius</span>
            <input
              type="range"
              min={1}
              max={12}
              value={brushRadius}
              onChange={(e) => setBrushRadius(Number(e.target.value))}
              className="h-1.5 w-24 accent-sky-400"
            />
            <span className="w-10 font-mono text-zinc-200">{brushRadius} hex</span>
          </div>
        )}
      </div>

      {/* Main dockable workspace */}
      <div className="min-h-0 flex-1">
        <Group orientation="horizontal">
          {/* Left Panel: Views & Layers */}
          <Panel defaultSize="20%" minSize="14%" maxSize="35%">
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

          {/* Center Panel: Map Canvas Host */}
          <Panel defaultSize="58%" minSize="30%">
            <main className="relative flex h-full w-full items-center justify-center bg-zinc-950">
              <div className="max-w-md rounded-xl border border-zinc-800 bg-zinc-900/80 p-6 text-center shadow-lg">
                <div className="text-xs font-semibold tracking-wider text-sky-400 uppercase">
                  Canvas Viewport Ready
                </div>
                <h2 className="mt-1 text-base font-semibold text-white">{meta.name}</h2>
                <p className="mt-2 text-xs text-zinc-400">
                  {meta.cols.toLocaleString()} × {meta.rows.toLocaleString()} hexes (
                  {(meta.cols * meta.rows).toLocaleString()} total) · {chunkCountX} × {chunkCountY} chunks (64×64)
                </p>
                <div className="mt-4 grid grid-cols-2 gap-2 text-left text-[11px] text-zinc-400">
                  <div className="rounded bg-zinc-950/70 p-2">
                    <div className="text-zinc-500">Layout</div>
                    <div className="font-mono text-zinc-200">
                      {meta.orientation} / {meta.offset_layout}
                    </div>
                  </div>
                  <div className="rounded bg-zinc-950/70 p-2">
                    <div className="text-zinc-500">Scale</div>
                    <div className="font-mono text-zinc-200">
                      {((meta.apothem_meters * 2) / 1000).toFixed(1)} km / hex
                    </div>
                  </div>
                  <div className="rounded bg-zinc-950/70 p-2">
                    <div className="text-zinc-500">Active Layer</div>
                    <div className="font-mono text-zinc-200">{activeLayer?.name}</div>
                  </div>
                  <div className="rounded bg-zinc-950/70 p-2">
                    <div className="text-zinc-500">Active Tool</div>
                    <div className="font-mono text-zinc-200 capitalize">{activeTool}</div>
                  </div>
                </div>
                <p className="mt-4 text-[11px] text-zinc-500">
                  Milestone 3 mounts the Canvas 2D renderer, viewport culling, and 1M-hex benchmark here.
                </p>
              </div>
            </main>
          </Panel>

          <Separator className="w-1 bg-zinc-800 transition hover:bg-sky-500/60" />

          {/* Right Panel: Palette & Hex Inspector */}
          <Panel defaultSize="22%" minSize="15%" maxSize="35%">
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
                  <span className="font-mono text-[10px] text-zinc-500">No hex selected</span>
                </div>

                <div className="min-h-0 flex-1 space-y-1 overflow-y-auto pr-1 text-xs">
                  {layers.map((l) => (
                    <div
                      key={l.slug}
                      className="flex items-center justify-between rounded bg-zinc-950/50 px-2 py-1 text-[11px]"
                    >
                      <span className="truncate text-zinc-400">{l.name}</span>
                      <span className="font-mono text-zinc-300">
                        {l.categories.find((c) => c.code === l.default_value)?.label ??
                          `${l.default_value}${l.unit ? ` ${l.unit}` : ''}`}
                      </span>
                    </div>
                  ))}
                </div>
              </div>
            </aside>
          </Panel>
        </Group>
      </div>

      {/* Bottom Status Bar */}
      <footer className="flex h-7 shrink-0 items-center justify-between border-t border-zinc-800 bg-zinc-900 px-3 font-mono text-[11px] text-zinc-400">
        <div className="flex items-center gap-4">
          <span>Hex: —</span>
          <span>Offset: —</span>
          <span>Elev: {meta.default_elevation} m</span>
          <span>
            Wrap: {meta.wrap_x ? 'X' : '—'} / {meta.wrap_y ? 'Y' : '—'}
          </span>
        </div>
        <div className="flex items-center gap-4">
          <span>Scale: {((meta.apothem_meters * 2) / 1000).toFixed(1)} km</span>
          <span>Zoom: 100%</span>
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
