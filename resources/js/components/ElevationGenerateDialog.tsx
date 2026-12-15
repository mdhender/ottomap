import { useState, type FormEvent } from 'react'
import { Button } from './ui/button'
import { Checkbox, CheckboxField } from './ui/checkbox'
import { Dialog, DialogActions, DialogBody, DialogDescription, DialogTitle } from './ui/dialog'
import { ErrorMessage, Field, FieldGroup, Fieldset, Label } from './ui/fieldset'
import { Input } from './ui/input'
import { Select } from './ui/select'

export interface ElevationGenerateResult {
  mode: string
  modified_layers: number[]
  modified_layer_slugs: string[]
  updated_hexes: number
  locked_skipped_hexes: number
  elapsed_ms: number
  derived?: {
    modified_layers: number[]
    modified_layer_slugs: string[]
    updated_hexes: number
    locked_skipped_hexes: number
    elapsed_ms: number
  }
}

interface ElevationGenerateDialogProps {
  slug: string
  open: boolean
  lockedElevationCount: number
  onClose: () => void
  onBeforeGenerate: () => Promise<void>
  onGenerated: (result: ElevationGenerateResult) => Promise<void>
}

export function ElevationGenerateDialog({
  slug,
  open,
  lockedElevationCount,
  onClose,
  onBeforeGenerate,
  onGenerated,
}: ElevationGenerateDialogProps) {
  const [mode, setMode] = useState<'noise' | 'mountain_range' | 'valley' | 'smooth'>('noise')
  const [seed, setSeed] = useState(42)
  const [amplitude, setAmplitude] = useState(1800)
  const [frequency, setFrequency] = useState(3.5)
  const [octaves, setOctaves] = useState(5)
  const [seaLevelOffset, setSeaLevelOffset] = useState(-150)
  const [islandFalloff, setIslandFalloff] = useState(0)
  const [ridgeWeight, setRidgeWeight] = useState(0.35)
  const [blendMode, setBlendMode] = useState<'replace' | 'add'>('replace')
  const [count, setCount] = useState(2)
  const [width, setWidth] = useState(8)
  const [roughness, setRoughness] = useState(0.45)
  const [profile, setProfile] = useState<'v' | 'u'>('v')
  const [iterations, setIterations] = useState(2)
  const [recomputeDerived, setRecomputeDerived] = useState(true)
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)

  function handleModeChange(next: 'noise' | 'mountain_range' | 'valley' | 'smooth') {
    setMode(next)
    if (next === 'noise') {
      setAmplitude(1800)
      setBlendMode('replace')
    } else if (next === 'mountain_range') {
      setAmplitude(1600)
      setWidth(8)
      setBlendMode('add')
    } else if (next === 'valley') {
      setAmplitude(600)
      setWidth(6)
      setBlendMode('add')
    }
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault()
    setSubmitting(true)
    setError(null)
    try {
      await onBeforeGenerate()
      const res = await fetch(`/api/maps/${slug}/elevations`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          mode,
          seed: Math.round(seed),
          amplitude,
          frequency,
          octaves,
          sea_level_offset: seaLevelOffset,
          island_falloff: islandFalloff,
          ridge_weight: ridgeWeight,
          blend_mode: blendMode,
          count,
          width,
          roughness,
          profile,
          iterations,
          recompute_derived: recomputeDerived,
        }),
      })
      const data = (await res.json()) as ElevationGenerateResult & { error?: string }
      if (!res.ok) {
        throw new Error(data.error || `Elevation generation failed (HTTP ${res.status})`)
      }
      await onGenerated(data)
      onClose()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Elevation generation failed')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Dialog open={open} onClose={onClose} size="lg">
      <form onSubmit={handleSubmit}>
        <DialogTitle>Generate Elevation</DialogTitle>
        <DialogDescription>
          Run server-side Go elevation sculpting and fractal terrain generation.
          {lockedElevationCount > 0 ? (
            <span className="ml-1 text-amber-400">
              {lockedElevationCount.toLocaleString()} locked elevation hex{lockedElevationCount === 1 ? '' : 'es'} will be preserved verbatim.
            </span>
          ) : (
            <span className="ml-1">Per-hex locked cells are automatically preserved.</span>
          )}
        </DialogDescription>
        <DialogBody>
          <Fieldset>
            <FieldGroup>
              <div className="grid grid-cols-2 gap-4">
                <Field>
                  <Label>Generator Mode</Label>
                  <Select
                    value={mode}
                    onChange={(e) => handleModeChange(e.target.value as 'noise' | 'mountain_range' | 'valley' | 'smooth')}
                  >
                    <option value="noise">Fractal Terrain (fBm + Ridges)</option>
                    <option value="mountain_range">Mountain Ranges</option>
                    <option value="valley">Valley &amp; Canyon Carving</option>
                    <option value="smooth">Global Smooth</option>
                  </Select>
                </Field>
                <Field>
                  <Label>Random Seed</Label>
                  <div className="flex gap-2">
                    <Input
                      type="number"
                      value={seed}
                      onChange={(e) => setSeed(Number(e.target.value) || 1)}
                    />
                    <Button
                      type="button"
                      outline
                      onClick={() => setSeed(Math.floor(Math.random() * 99999) + 1)}
                    >
                      Random
                    </Button>
                  </div>
                </Field>
              </div>

              {mode === 'noise' && (
                <>
                  <div className="grid grid-cols-3 gap-3">
                    <Field>
                      <Label>Amplitude (m)</Label>
                      <Input
                        type="number"
                        min={100}
                        max={8000}
                        step={50}
                        value={amplitude}
                        onChange={(e) => setAmplitude(Number(e.target.value) || 1800)}
                      />
                    </Field>
                    <Field>
                      <Label>Frequency</Label>
                      <Input
                        type="number"
                        min={0.5}
                        max={20}
                        step={0.5}
                        value={frequency}
                        onChange={(e) => setFrequency(Number(e.target.value) || 3.5)}
                      />
                    </Field>
                    <Field>
                      <Label>Octaves</Label>
                      <Input
                        type="number"
                        min={1}
                        max={8}
                        value={octaves}
                        onChange={(e) => setOctaves(Number(e.target.value) || 5)}
                      />
                    </Field>
                  </div>
                  <div className="grid grid-cols-3 gap-3">
                    <Field>
                      <Label>Sea Level Offset (m)</Label>
                      <Input
                        type="number"
                        min={-3000}
                        max={3000}
                        step={50}
                        value={seaLevelOffset}
                        onChange={(e) => setSeaLevelOffset(Number(e.target.value) || 0)}
                      />
                    </Field>
                    <Field>
                      <Label>Ridge Weight (0–1)</Label>
                      <Input
                        type="number"
                        min={0}
                        max={1}
                        step={0.05}
                        value={ridgeWeight}
                        onChange={(e) => setRidgeWeight(Number(e.target.value))}
                      />
                    </Field>
                    <Field>
                      <Label>Island Falloff (0–1)</Label>
                      <Input
                        type="number"
                        min={0}
                        max={1}
                        step={0.1}
                        value={islandFalloff}
                        onChange={(e) => setIslandFalloff(Number(e.target.value))}
                      />
                    </Field>
                  </div>
                  <Field>
                    <Label>Blend Mode</Label>
                    <Select value={blendMode} onChange={(e) => setBlendMode(e.target.value as 'replace' | 'add')}>
                      <option value="replace">Replace unlocked elevation</option>
                      <option value="add">Add to existing elevation</option>
                    </Select>
                  </Field>
                </>
              )}

              {(mode === 'mountain_range' || mode === 'valley') && (
                <div className="grid grid-cols-2 gap-3">
                  <Field>
                    <Label>{mode === 'mountain_range' ? 'Peak Height (m)' : 'Carve Depth (m)'}</Label>
                    <Input
                      type="number"
                      min={50}
                      max={6000}
                      step={50}
                      value={amplitude}
                      onChange={(e) => setAmplitude(Number(e.target.value) || 1000)}
                    />
                  </Field>
                  <Field>
                    <Label>{mode === 'mountain_range' ? 'Range Count' : 'Valley Count'}</Label>
                    <Input
                      type="number"
                      min={1}
                      max={16}
                      value={count}
                      onChange={(e) => setCount(Number(e.target.value) || 2)}
                    />
                  </Field>
                  <Field>
                    <Label>Width (hexes)</Label>
                    <Input
                      type="number"
                      min={1}
                      max={64}
                      step={1}
                      value={width}
                      onChange={(e) => setWidth(Number(e.target.value) || 6)}
                    />
                  </Field>
                  <Field>
                    <Label>Roughness (0–1)</Label>
                    <Input
                      type="number"
                      min={0}
                      max={1}
                      step={0.05}
                      value={roughness}
                      onChange={(e) => setRoughness(Number(e.target.value))}
                    />
                  </Field>
                  {mode === 'valley' && (
                    <Field className="col-span-2">
                      <Label>Cross-Section Profile</Label>
                      <Select value={profile} onChange={(e) => setProfile(e.target.value as 'v' | 'u')}>
                        <option value="v">V-Shaped (Fluvial / River Canyon)</option>
                        <option value="u">U-Shaped (Glacial / Broad Valley)</option>
                      </Select>
                    </Field>
                  )}
                </div>
              )}

              {mode === 'smooth' && (
                <Field>
                  <Label>Smoothing Passes (1–10)</Label>
                  <Input
                    type="number"
                    min={1}
                    max={10}
                    value={iterations}
                    onChange={(e) => setIterations(Number(e.target.value) || 2)}
                  />
                </Field>
              )}

              <CheckboxField>
                <Checkbox checked={recomputeDerived} onChange={setRecomputeDerived} />
                <Label>Automatically recompute Local Relief, Slope, and Hillshade</Label>
              </CheckboxField>

              {error && <ErrorMessage>{error}</ErrorMessage>}
            </FieldGroup>
          </Fieldset>
        </DialogBody>
        <DialogActions>
          <Button type="button" plain onClick={onClose} disabled={submitting}>
            Cancel
          </Button>
          <Button type="submit" color="sky" disabled={submitting}>
            {submitting ? 'Generating…' : 'Generate Elevation'}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  )
}
