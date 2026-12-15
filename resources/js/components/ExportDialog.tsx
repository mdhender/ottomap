import { useEffect, useState, type FormEvent } from 'react'
import type { MapMeta, MapView } from '../types/map'
import { Badge } from './ui/badge'
import { Button } from './ui/button'
import { Dialog, DialogActions, DialogBody, DialogDescription, DialogTitle } from './ui/dialog'
import { ErrorMessage, Field, Label } from './ui/fieldset'
import { Input } from './ui/input'
import { Select } from './ui/select'

export type ExportFormat = 'pdf' | 'svg' | 'png' | 'json'

interface ExportPlanResponse {
  format: ExportFormat
  paper_size: string
  orientation: string
  scale_mode: string
  page_width_mm: number
  page_height_mm: number
  margin_mm: number
  overlap_mm: number
  map_width_mm: number
  map_height_mm: number
  effective_hex_mm: number
  tile_cols: number
  tile_rows: number
  total_pages: number
  dpi: number
  pixel_width: number
  pixel_height: number
}

interface ExportDialogProps {
  slug: string
  meta: MapMeta
  views: MapView[]
  activeViewSlug: string
  visibleLayers: string[]
  layerOpacity: Record<string, number>
  open: boolean
  initialFormat: ExportFormat
  dirtyChunkCount: number
  onBeforeExport?: () => Promise<void>
  onClose: () => void
}

const HEX_PRESETS = [
  { label: '1.0" Tabletop (25.4 mm)', mm: 25.4 },
  { label: '0.75" Medium (19.05 mm)', mm: 19.05 },
  { label: '0.5" Compact (12.7 mm)', mm: 12.7 },
  { label: '30 mm Metric', mm: 30 },
]

export function ExportDialog({
  slug,
  meta,
  views,
  activeViewSlug,
  visibleLayers,
  layerOpacity,
  open,
  initialFormat,
  dirtyChunkCount,
  onBeforeExport,
  onClose,
}: ExportDialogProps) {
  const [format, setFormat] = useState<ExportFormat>(initialFormat)
  const [viewSlug, setViewSlug] = useState(activeViewSlug)
  const [paperSize, setPaperSize] = useState<'letter' | 'legal' | 'a4' | 'a3' | 'custom'>('letter')
  const [orientation, setOrientation] = useState<'landscape' | 'portrait'>('landscape')
  const [customWidthMM, setCustomWidthMM] = useState('420')
  const [customHeightMM, setCustomHeightMM] = useState('297')
  const [scaleMode, setScaleMode] = useState<'fit' | 'fixed'>('fit')
  const [hexSizeMM, setHexSizeMM] = useState('25.4')
  const [marginMM, setMarginMM] = useState('12.7')
  const [overlapMM, setOverlapMM] = useState('10')
  const [dpi, setDpi] = useState('150')

  const [showTitle, setShowTitle] = useState(true)
  const [showScaleBar, setShowScaleBar] = useState(true)
  const [showLegend, setShowLegend] = useState(true)
  const [showCropMarks, setShowCropMarks] = useState(true)
  const [showTileLabels, setShowTileLabels] = useState(true)
  const [showHexOutlines, setShowHexOutlines] = useState(true)

  const [tileCol, setTileCol] = useState(0)
  const [tileRow, setTileRow] = useState(0)

  const [plan, setPlan] = useState<ExportPlanResponse | null>(null)
  const [planError, setPlanError] = useState<string | null>(null)
  const [exporting, setExporting] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (open) {
      setFormat(initialFormat)
      setViewSlug(activeViewSlug)
      setError(null)
    }
  }, [open, initialFormat, activeViewSlug])

  function buildPayload() {
    const useLiveView = viewSlug === activeViewSlug
    return {
      format,
      view_slug: viewSlug,
      visible_layers: useLiveView ? visibleLayers : undefined,
      layer_opacity: useLiveView ? layerOpacity : undefined,
      paper_size: paperSize,
      orientation,
      custom_width_mm: Number(customWidthMM) || 297,
      custom_height_mm: Number(customHeightMM) || 210,
      margin_mm: Number(marginMM) || 12.7,
      scale_mode: scaleMode,
      hex_size_mm: Number(hexSizeMM) || 25.4,
      overlap_mm: scaleMode === 'fixed' ? Number(overlapMM) || 0 : 0,
      dpi: Number(dpi) || 150,
      show_title: showTitle,
      show_scale_bar: showScaleBar,
      show_legend: showLegend,
      show_crop_marks: showCropMarks,
      show_tile_labels: showTileLabels,
      show_hex_outlines: showHexOutlines,
      tile_col: format === 'svg' || format === 'png' ? tileCol : undefined,
      tile_row: format === 'svg' || format === 'png' ? tileRow : undefined,
    }
  }

  useEffect(() => {
    if (!open) return
    if (format === 'json') {
      setPlan(null)
      setPlanError(null)
      return
    }

    const controller = new AbortController()
    const timer = window.setTimeout(async () => {
      try {
        const res = await fetch(`/api/maps/${slug}/exports/plan`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(buildPayload()),
          signal: controller.signal,
        })
        const data = (await res.json()) as ExportPlanResponse & { error?: string }
        if (!res.ok) {
          setPlan(null)
          setPlanError(data.error || `Plan failed (HTTP ${res.status})`)
          return
        }
        setPlan(data)
        setPlanError(null)
        setTileCol((c) => Math.min(c, Math.max(0, data.tile_cols - 1)))
        setTileRow((r) => Math.min(r, Math.max(0, data.tile_rows - 1)))
      } catch (err) {
        if ((err as Error).name !== 'AbortError') {
          setPlanError('Could not compute print layout plan.')
        }
      }
    }, 120)

    return () => {
      window.clearTimeout(timer)
      controller.abort()
    }
  }, [
    open,
    slug,
    format,
    viewSlug,
    paperSize,
    orientation,
    customWidthMM,
    customHeightMM,
    scaleMode,
    hexSizeMM,
    marginMM,
    overlapMM,
    dpi,
    showTitle,
    showScaleBar,
    showLegend,
    showCropMarks,
    showTileLabels,
    showHexOutlines,
  ])

  async function handleExport(e: FormEvent) {
    e.preventDefault()
    setExporting(true)
    setError(null)

    try {
      if (dirtyChunkCount > 0 && onBeforeExport) {
        await onBeforeExport()
      }

      const res = await fetch(`/api/maps/${slug}/exports`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(buildPayload()),
      })
      if (!res.ok) {
        const body = (await res.json().catch(() => ({}))) as { error?: string }
        throw new Error(body.error || `Export failed (HTTP ${res.status})`)
      }

      const blob = await res.blob()
      const disp = res.headers.get('Content-Disposition') || ''
      const match = /filename="?([^";]+)"?/i.exec(disp)
      const filename = match?.[1] || `${slug}.${format}`

      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = filename
      document.body.appendChild(a)
      a.click()
      a.remove()
      URL.revokeObjectURL(url)
      onClose()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Export failed')
    } finally {
      setExporting(false)
    }
  }

  const isPrintFormat = format !== 'json'

  return (
    <Dialog open={open} onClose={onClose} size="2xl">
      <DialogTitle>Print &amp; Export — {meta.name}</DialogTitle>
      <DialogDescription>
        Generate exact-scale vector PDFs (with multipage tiling for 1-inch tabletop hexes), SVG sheets, high-DPI PNGs, or game-engine JSON.
      </DialogDescription>

      <form onSubmit={(e) => void handleExport(e)}>
        <DialogBody className="space-y-4">
          <div className="grid grid-cols-2 gap-3">
            <Field>
              <Label>Format</Label>
              <Select value={format} onChange={(e) => setFormat(e.target.value as ExportFormat)}>
                <option value="pdf">Vector PDF (Multipage Print)</option>
                <option value="svg">Vector SVG (Scalable)</option>
                <option value="png">High-DPI PNG (Raster)</option>
                <option value="json">JSON (Game Engine Data)</option>
              </Select>
            </Field>

            <Field>
              <Label>Presentation View</Label>
              <Select value={viewSlug} onChange={(e) => setViewSlug(e.target.value)} disabled={!isPrintFormat}>
                {views.map((v) => (
                  <option key={v.id} value={v.slug}>
                    {v.name}
                  </option>
                ))}
              </Select>
            </Field>
          </div>

          {isPrintFormat && (
            <>
              <div className="grid grid-cols-3 gap-3">
                <Field>
                  <Label>Paper Size</Label>
                  <Select
                    value={paperSize}
                    onChange={(e) => setPaperSize(e.target.value as 'letter' | 'legal' | 'a4' | 'a3' | 'custom')}
                  >
                    <option value="letter">US Letter (8.5 × 11 in)</option>
                    <option value="legal">US Legal (8.5 × 14 in)</option>
                    <option value="a4">ISO A4 (210 × 297 mm)</option>
                    <option value="a3">ISO A3 (297 × 420 mm)</option>
                    <option value="custom">Custom Dimensions</option>
                  </Select>
                </Field>

                <Field>
                  <Label>Orientation</Label>
                  <Select
                    value={orientation}
                    onChange={(e) => setOrientation(e.target.value as 'landscape' | 'portrait')}
                  >
                    <option value="landscape">Landscape</option>
                    <option value="portrait">Portrait</option>
                  </Select>
                </Field>

                <Field>
                  <Label>Margin (mm)</Label>
                  <Input
                    type="number"
                    min="0"
                    max="60"
                    step="any"
                    value={marginMM}
                    onChange={(e) => setMarginMM(e.target.value)}
                  />
                </Field>
              </div>

              {paperSize === 'custom' && (
                <div className="grid grid-cols-2 gap-3">
                  <Field>
                    <Label>Custom Width (mm)</Label>
                    <Input
                      type="number"
                      min="50"
                      max="3000"
                      step="any"
                      value={customWidthMM}
                      onChange={(e) => setCustomWidthMM(e.target.value)}
                    />
                  </Field>
                  <Field>
                    <Label>Custom Height (mm)</Label>
                    <Input
                      type="number"
                      min="50"
                      max="3000"
                      step="any"
                      value={customHeightMM}
                      onChange={(e) => setCustomHeightMM(e.target.value)}
                    />
                  </Field>
                </div>
              )}

              <div className="grid grid-cols-3 gap-3">
                <Field>
                  <Label>Scale Mode</Label>
                  <Select value={scaleMode} onChange={(e) => setScaleMode(e.target.value as 'fit' | 'fixed')}>
                    <option value="fit">Fit to Single Page</option>
                    <option value="fixed">Fixed Physical Hex Size</option>
                  </Select>
                </Field>

                {scaleMode === 'fixed' ? (
                  <>
                    <Field>
                      <Label>Hex Size (mm flat-to-flat)</Label>
                      <Input
                        type="number"
                        min="2"
                        max="200"
                        step="any"
                        value={hexSizeMM}
                        onChange={(e) => setHexSizeMM(e.target.value)}
                      />
                    </Field>
                    <Field>
                      <Label>Tile Overlap (mm)</Label>
                      <Input
                        type="number"
                        min="0"
                        max="40"
                        step="any"
                        value={overlapMM}
                        onChange={(e) => setOverlapMM(e.target.value)}
                      />
                    </Field>
                  </>
                ) : format === 'png' ? (
                  <Field>
                    <Label>Raster DPI</Label>
                    <Select value={dpi} onChange={(e) => setDpi(e.target.value)}>
                      <option value="72">72 DPI (Screen)</option>
                      <option value="150">150 DPI (Draft Print)</option>
                      <option value="300">300 DPI (High-Res Print)</option>
                    </Select>
                  </Field>
                ) : (
                  <div className="col-span-2 flex items-end pb-1 text-xs text-zinc-400">
                    Map scales automatically to fill one sheet with margins and print furniture.
                  </div>
                )}
              </div>

              {scaleMode === 'fixed' && (
                <div className="flex flex-wrap items-center gap-1.5">
                  <span className="text-[11px] text-zinc-400">Presets:</span>
                  {HEX_PRESETS.map((p) => (
                    <button
                      key={p.label}
                      type="button"
                      onClick={() => setHexSizeMM(String(p.mm))}
                      className="rounded border border-zinc-700 bg-zinc-800/80 px-2 py-0.5 text-[11px] text-zinc-200 hover:bg-zinc-700"
                    >
                      {p.label}
                    </button>
                  ))}
                  {format === 'png' && (
                    <div className="ml-auto flex items-center gap-1.5">
                      <span className="text-[11px] text-zinc-400">DPI:</span>
                      <select
                        value={dpi}
                        onChange={(e) => setDpi(e.target.value)}
                        className="rounded border border-zinc-700 bg-zinc-800 px-1.5 py-0.5 text-[11px] text-zinc-200"
                      >
                        <option value="72">72</option>
                        <option value="150">150</option>
                        <option value="300">300</option>
                      </select>
                    </div>
                  )}
                </div>
              )}

              {/* Print Furniture */}
              <div className="rounded-lg border border-zinc-800 bg-zinc-900/60 p-3">
                <div className="mb-2 text-[11px] font-medium tracking-wider text-zinc-400 uppercase">
                  Print Furniture &amp; Overlays
                </div>
                <div className="grid grid-cols-3 gap-2 text-xs text-zinc-200">
                  <label className="flex items-center gap-2">
                    <input
                      type="checkbox"
                      checked={showTitle}
                      onChange={(e) => setShowTitle(e.target.checked)}
                      className="rounded border-zinc-600 bg-zinc-800"
                    />
                    Title Block
                  </label>
                  <label className="flex items-center gap-2">
                    <input
                      type="checkbox"
                      checked={showScaleBar}
                      onChange={(e) => setShowScaleBar(e.target.checked)}
                      className="rounded border-zinc-600 bg-zinc-800"
                    />
                    Scale Bar
                  </label>
                  <label className="flex items-center gap-2">
                    <input
                      type="checkbox"
                      checked={showLegend}
                      onChange={(e) => setShowLegend(e.target.checked)}
                      className="rounded border-zinc-600 bg-zinc-800"
                    />
                    Legend
                  </label>
                  <label className="flex items-center gap-2">
                    <input
                      type="checkbox"
                      checked={showCropMarks}
                      onChange={(e) => setShowCropMarks(e.target.checked)}
                      className="rounded border-zinc-600 bg-zinc-800"
                    />
                    Crop / Reg Marks
                  </label>
                  <label className="flex items-center gap-2">
                    <input
                      type="checkbox"
                      checked={showTileLabels}
                      onChange={(e) => setShowTileLabels(e.target.checked)}
                      className="rounded border-zinc-600 bg-zinc-800"
                    />
                    Tile Index Labels
                  </label>
                  <label className="flex items-center gap-2">
                    <input
                      type="checkbox"
                      checked={showHexOutlines}
                      onChange={(e) => setShowHexOutlines(e.target.checked)}
                      className="rounded border-zinc-600 bg-zinc-800"
                    />
                    Hex Outlines
                  </label>
                </div>
              </div>

              {/* Live Layout & Tiling Summary */}
              {plan && (
                <div className="rounded-lg border border-zinc-800 bg-zinc-950/70 p-3 text-xs">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <span className="font-medium text-zinc-200">Layout Plan</span>
                      <Badge color={plan.total_pages > 1 ? 'sky' : 'zinc'}>
                        {plan.tile_cols} × {plan.tile_rows} = {plan.total_pages}{' '}
                        {plan.total_pages === 1 ? 'page' : 'pages'}
                      </Badge>
                    </div>
                    <div className="font-mono text-[11px] text-zinc-400">
                      Hex: {plan.effective_hex_mm.toFixed(2)} mm ({(plan.effective_hex_mm / 25.4).toFixed(2)} in)
                    </div>
                  </div>

                  <div className="mt-2 grid grid-cols-3 gap-2 font-mono text-[11px] text-zinc-400">
                    <div>
                      Sheet: {plan.page_width_mm.toFixed(1)} × {plan.page_height_mm.toFixed(1)} mm
                    </div>
                    <div>
                      Map: {plan.map_width_mm.toFixed(0)} × {plan.map_height_mm.toFixed(0)} mm
                    </div>
                    <div>
                      {format === 'png'
                        ? `Pixels: ${plan.pixel_width} × ${plan.pixel_height}`
                        : `Overlap: ${plan.overlap_mm.toFixed(1)} mm`}
                    </div>
                  </div>

                  {plan.total_pages > 1 && (format === 'svg' || format === 'png') && (
                    <div className="mt-3 border-t border-zinc-800 pt-2">
                      <div className="mb-1.5 text-[11px] text-zinc-400">
                        {format.toUpperCase()} exports one tile at a time (use PDF for all {plan.total_pages} pages). Select tile to export:
                      </div>
                      <div
                        className="inline-grid gap-1"
                        style={{ gridTemplateColumns: `repeat(${Math.min(plan.tile_cols, 12)}, minmax(28px, 1fr))` }}
                      >
                        {Array.from({ length: Math.min(plan.tile_rows, 8) }, (_, r) =>
                          Array.from({ length: Math.min(plan.tile_cols, 12) }, (_, c) => {
                            const active = r === tileRow && c === tileCol
                            return (
                              <button
                                key={`${r}-${c}`}
                                type="button"
                                onClick={() => {
                                  setTileRow(r)
                                  setTileCol(c)
                                }}
                                className={`rounded border px-1.5 py-1 font-mono text-[10px] ${
                                  active
                                    ? 'border-sky-500 bg-sky-500/20 text-sky-200'
                                    : 'border-zinc-700 bg-zinc-900 text-zinc-400 hover:bg-zinc-800'
                                }`}
                              >
                                {r + 1},{c + 1}
                              </button>
                            )
                          })
                        )}
                      </div>
                    </div>
                  )}
                </div>
              )}

              {planError && <ErrorMessage>{planError}</ErrorMessage>}
            </>
          )}

          {dirtyChunkCount > 0 && (
            <div className="rounded border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs text-amber-200">
              {dirtyChunkCount} unsaved chunk{dirtyChunkCount === 1 ? '' : 's'} will be saved automatically before exporting.
            </div>
          )}

          {error && <ErrorMessage>{error}</ErrorMessage>}
        </DialogBody>

        <DialogActions>
          <Button plain onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" disabled={exporting || (isPrintFormat && Boolean(planError))}>
            {exporting ? 'Generating…' : `Download ${format.toUpperCase()}`}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  )
}
