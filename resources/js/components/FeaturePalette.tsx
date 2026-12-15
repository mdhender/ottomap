import { PlusIcon, TrashIcon } from '@heroicons/react/20/solid'
import type {
  EdgeKind,
  MapPoint,
  MapSymbol,
  PathKind,
  PathWaypoint,
  VertexKind,
} from '../types/map'
import type { EditorToolId } from './MapCanvas'

interface FeaturePaletteProps {
  tool: EditorToolId
  symbols: MapSymbol[]
  riverWidth: number
  riverName: string
  riverLocked: boolean
  borderKind: Exclude<EdgeKind, 'river'>
  borderName: string
  vertexKind: VertexKind
  vertexName: string
  roadKind: PathKind
  roadName: string
  draftWaypoints: PathWaypoint[]
  pointName: string
  pointSymbolId: number | null
  selectedPoint: MapPoint | null
  onRiverWidthChange: (w: number) => void
  onRiverNameChange: (name: string) => void
  onRiverLockedChange: (locked: boolean) => void
  onBorderKindChange: (kind: Exclude<EdgeKind, 'river'>) => void
  onBorderNameChange: (name: string) => void
  onVertexKindChange: (kind: VertexKind) => void
  onVertexNameChange: (name: string) => void
  onRoadKindChange: (kind: PathKind) => void
  onRoadNameChange: (name: string) => void
  onRoadFinish: () => void
  onRoadCancel: () => void
  onPointNameChange: (name: string) => void
  onPointSymbolChange: (symbolId: number | null) => void
  onOpenSymbolDialog: () => void
  onUpdateSelectedPoint: (name: string, symbolId: number | null) => void
  onDeleteSelectedPoint: (id: number) => void
}

export function FeaturePalette({
  tool,
  symbols,
  riverWidth,
  riverName,
  riverLocked,
  borderKind,
  borderName,
  vertexKind,
  vertexName,
  roadKind,
  roadName,
  draftWaypoints,
  pointName,
  pointSymbolId,
  selectedPoint,
  onRiverWidthChange,
  onRiverNameChange,
  onRiverLockedChange,
  onBorderKindChange,
  onBorderNameChange,
  onVertexKindChange,
  onVertexNameChange,
  onRoadKindChange,
  onRoadNameChange,
  onRoadFinish,
  onRoadCancel,
  onPointNameChange,
  onPointSymbolChange,
  onOpenSymbolDialog,
  onUpdateSelectedPoint,
  onDeleteSelectedPoint,
}: FeaturePaletteProps) {
  if (tool === 'river') {
    return (
      <div className="space-y-3 rounded-lg border border-zinc-800 bg-zinc-950/60 p-3 text-xs">
        <div className="text-[11px] font-medium text-sky-300">Canonical River Edge</div>
        <div className="space-y-1">
          <label className="text-[10px] text-zinc-400">River Name (optional)</label>
          <input
            type="text"
            value={riverName}
            onChange={(e) => onRiverNameChange(e.target.value)}
            placeholder="e.g. Silverstream"
            className="w-full rounded border border-zinc-700 bg-zinc-900 px-2 py-1 text-xs text-zinc-100 focus:border-sky-500 focus:outline-none"
          />
        </div>
        <div className="space-y-1">
          <div className="flex items-center justify-between text-[10px] text-zinc-400">
            <span>Discharge Width</span>
            <span className="font-mono text-zinc-200">{riverWidth.toFixed(1)}×</span>
          </div>
          <input
            type="range"
            min={0.5}
            max={4}
            step={0.5}
            value={riverWidth}
            onChange={(e) => onRiverWidthChange(Number(e.target.value))}
            className="h-1.5 w-full accent-sky-400"
          />
        </div>
        <label className="flex cursor-pointer items-center gap-2 text-[11px] text-zinc-300">
          <input
            type="checkbox"
            checked={riverLocked}
            onChange={(e) => onRiverLockedChange(e.target.checked)}
            className="size-3.5 rounded border-zinc-700 bg-zinc-900 accent-amber-400"
          />
          <span>Lock placed rivers (preserve on regenerate)</span>
        </label>
        <p className="text-[10px] text-zinc-500">
          Click or drag along hex borders to place canonical river edges. Hold <span className="font-mono text-zinc-300">Alt</span> + click/drag to erase.
        </p>
      </div>
    )
  }

  if (tool === 'border') {
    return (
      <div className="space-y-3 rounded-lg border border-zinc-800 bg-zinc-950/60 p-3 text-xs">
        <div className="text-[11px] font-medium text-rose-300">Canonical Edge Feature</div>
        <div className="grid grid-cols-3 gap-1">
          {(['border', 'wall', 'cliff'] as const).map((k) => (
            <button
              key={k}
              type="button"
              onClick={() => onBorderKindChange(k)}
              className={`rounded px-2 py-1 text-[11px] capitalize transition ${
                borderKind === k
                  ? 'bg-zinc-100 font-medium text-zinc-950'
                  : 'bg-zinc-800 text-zinc-300 hover:bg-zinc-700'
              }`}
            >
              {k}
            </button>
          ))}
        </div>
        <div className="space-y-1">
          <label className="text-[10px] text-zinc-400">Label (optional)</label>
          <input
            type="text"
            value={borderName}
            onChange={(e) => onBorderNameChange(e.target.value)}
            placeholder="e.g. Northern Frontier"
            className="w-full rounded border border-zinc-700 bg-zinc-900 px-2 py-1 text-xs text-zinc-100 focus:border-sky-500 focus:outline-none"
          />
        </div>
        <p className="text-[10px] text-zinc-500">
          Adjacent hexes share one canonical edge. Hold <span className="font-mono text-zinc-300">Alt</span> + click/drag to erase.
        </p>
      </div>
    )
  }

  if (tool === 'vertex') {
    return (
      <div className="space-y-3 rounded-lg border border-zinc-800 bg-zinc-950/60 p-3 text-xs">
        <div className="text-[11px] font-medium text-amber-300">Canonical Vertex</div>
        <div className="grid grid-cols-3 gap-1">
          {(['junction', 'outlet', 'marker'] as const).map((k) => (
            <button
              key={k}
              type="button"
              onClick={() => onVertexKindChange(k)}
              className={`rounded px-2 py-1 text-[11px] capitalize transition ${
                vertexKind === k
                  ? 'bg-zinc-100 font-medium text-zinc-950'
                  : 'bg-zinc-800 text-zinc-300 hover:bg-zinc-700'
              }`}
            >
              {k}
            </button>
          ))}
        </div>
        <div className="space-y-1">
          <label className="text-[10px] text-zinc-400">Name (optional)</label>
          <input
            type="text"
            value={vertexName}
            onChange={(e) => onVertexNameChange(e.target.value)}
            placeholder="e.g. Three Forks"
            className="w-full rounded border border-zinc-700 bg-zinc-900 px-2 py-1 text-xs text-zinc-100 focus:border-sky-500 focus:outline-none"
          />
        </div>
        <p className="text-[10px] text-zinc-500">
          Click a hex corner to place a canonical vertex shared by 3 hexes. Hold <span className="font-mono text-zinc-300">Alt</span> + click to erase.
        </p>
      </div>
    )
  }

  if (tool === 'road') {
    return (
      <div className="space-y-3 rounded-lg border border-zinc-800 bg-zinc-950/60 p-3 text-xs">
        <div className="text-[11px] font-medium text-amber-300">Road / Path Tool</div>
        <div className="grid grid-cols-3 gap-1">
          {(
            [
              { id: 'road', label: 'Road' },
              { id: 'trade_route', label: 'Trade' },
              { id: 'trail', label: 'Trail' },
            ] as const
          ).map((k) => (
            <button
              key={k.id}
              type="button"
              onClick={() => onRoadKindChange(k.id)}
              className={`rounded px-2 py-1 text-[11px] transition ${
                roadKind === k.id
                  ? 'bg-zinc-100 font-medium text-zinc-950'
                  : 'bg-zinc-800 text-zinc-300 hover:bg-zinc-700'
              }`}
            >
              {k.label}
            </button>
          ))}
        </div>
        <div className="space-y-1">
          <label className="text-[10px] text-zinc-400">Path Name (optional)</label>
          <input
            type="text"
            value={roadName}
            onChange={(e) => onRoadNameChange(e.target.value)}
            placeholder="e.g. King's Highway"
            className="w-full rounded border border-zinc-700 bg-zinc-900 px-2 py-1 text-xs text-zinc-100 focus:border-sky-500 focus:outline-none"
          />
        </div>
        {draftWaypoints.length > 0 ? (
          <div className="space-y-2 rounded border border-amber-500/30 bg-amber-500/10 p-2">
            <div className="font-mono text-[11px] text-amber-200">
              {draftWaypoints.length} waypoint{draftWaypoints.length === 1 ? '' : 's'} placed
            </div>
            <div className="flex gap-1.5">
              <button
                type="button"
                disabled={draftWaypoints.length < 2}
                onClick={onRoadFinish}
                className="flex-1 rounded bg-amber-500/25 px-2 py-1 text-[11px] font-medium text-amber-100 hover:bg-amber-500/35 disabled:opacity-40"
              >
                Finish (Enter)
              </button>
              <button
                type="button"
                onClick={onRoadCancel}
                className="rounded bg-zinc-800 px-2 py-1 text-[11px] text-zinc-300 hover:bg-zinc-700"
              >
                Cancel
              </button>
            </div>
          </div>
        ) : (
          <p className="text-[10px] text-zinc-500">
            Click hexes on the map to trace waypoints. Double-click or press <span className="font-mono text-zinc-300">Enter</span> to finish.
          </p>
        )}
      </div>
    )
  }

  // Point / Settlement + SVG Symbol Library
  return (
    <div className="flex min-h-0 flex-1 flex-col space-y-2.5 overflow-hidden text-xs">
      <div className="space-y-1">
        <div className="flex items-center justify-between">
          <label className="text-[10px] text-zinc-400">
            {selectedPoint ? 'Edit Selected Point' : 'New Settlement / Label'}
          </label>
          {selectedPoint && (
            <button
              type="button"
              onClick={() => onDeleteSelectedPoint(selectedPoint.id)}
              className="inline-flex items-center gap-0.5 rounded px-1.5 py-0.5 text-[10px] text-red-400 hover:bg-red-500/15"
            >
              <TrashIcon className="size-3" />
              <span>Delete</span>
            </button>
          )}
        </div>
        <div className="flex gap-1.5">
          <input
            type="text"
            value={pointName}
            onChange={(e) => onPointNameChange(e.target.value)}
            placeholder="e.g. Oakhaven"
            className="min-w-0 flex-1 rounded border border-zinc-700 bg-zinc-900 px-2 py-1 text-xs text-zinc-100 focus:border-sky-500 focus:outline-none"
          />
          {selectedPoint && (
            <button
              type="button"
              onClick={() => onUpdateSelectedPoint(pointName, pointSymbolId)}
              className="rounded bg-sky-500/25 px-2 py-1 text-[11px] font-medium text-sky-200 hover:bg-sky-500/35"
            >
              Save
            </button>
          )}
        </div>
      </div>

      <div className="flex items-center justify-between">
        <span className="text-[10px] font-semibold tracking-wider text-zinc-500 uppercase">SVG Symbol Library</span>
        <button
          type="button"
          onClick={onOpenSymbolDialog}
          className="inline-flex items-center gap-0.5 rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] text-zinc-300 hover:bg-zinc-700 hover:text-white"
        >
          <PlusIcon className="size-3" />
          <span>SVG</span>
        </button>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto pr-1">
        <div className="grid grid-cols-2 gap-1">
          {symbols.map((sym) => {
            const active = pointSymbolId === sym.id
            const url = `data:image/svg+xml;charset=utf-8,${encodeURIComponent(sym.svg_content)}`
            return (
              <button
                key={sym.id}
                type="button"
                onClick={() => onPointSymbolChange(sym.id)}
                className={`flex items-center gap-1.5 rounded px-1.5 py-1 text-left text-[11px] transition ${
                  active
                    ? 'bg-sky-500/20 text-white ring-1 ring-sky-500/50'
                    : 'bg-zinc-950/60 text-zinc-300 hover:bg-zinc-800'
                }`}
              >
                <img src={url} alt={sym.name} className="size-4 shrink-0" />
                <span className="truncate">{sym.name}</span>
              </button>
            )
          })}
        </div>
      </div>
      <p className="text-[10px] text-zinc-500">
        Click anywhere on the map to place. Click an existing symbol to select &amp; edit it.
      </p>
    </div>
  )
}
