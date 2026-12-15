import { useState, type FormEvent } from 'react'
import { Button } from './ui/button'
import { Checkbox, CheckboxField } from './ui/checkbox'
import { Dialog, DialogActions, DialogBody, DialogDescription, DialogTitle } from './ui/dialog'
import { ErrorMessage, Field, FieldGroup, Fieldset, Label } from './ui/fieldset'
import { Input } from './ui/input'

export interface HillshadeDeriveResult {
  modified_layers: number[]
  modified_layer_slugs: string[]
  updated_hexes: number
  locked_skipped_hexes: number
  elapsed_ms: number
}

interface HillshadeDialogProps {
  slug: string
  open: boolean
  onClose: () => void
  onBeforeDerive: () => Promise<void>
  onDerived: (result: HillshadeDeriveResult) => Promise<void>
}

export function HillshadeDialog({
  slug,
  open,
  onClose,
  onBeforeDerive,
  onDerived,
}: HillshadeDialogProps) {
  const [azimuth, setAzimuth] = useState(315)
  const [altitude, setAltitude] = useState(45)
  const [zFactor, setZFactor] = useState(2.5)
  const [reliefRadius, setReliefRadius] = useState(1)
  const [computeRelief, setComputeRelief] = useState(true)
  const [computeSlope, setComputeSlope] = useState(true)
  const [computeHillshade, setComputeHillshade] = useState(true)
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)

  async function handleSubmit(e: FormEvent) {
    e.preventDefault()
    setSubmitting(true)
    setError(null)
    try {
      await onBeforeDerive()
      const res = await fetch(`/api/maps/${slug}/hillshades`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          azimuth,
          altitude,
          z_factor: zFactor,
          relief_radius: reliefRadius,
          compute_local_relief: computeRelief,
          compute_slope: computeSlope,
          compute_hillshade: computeHillshade,
        }),
      })
      const data = (await res.json()) as HillshadeDeriveResult & { error?: string }
      if (!res.ok) {
        throw new Error(data.error || `Derived layer calculation failed (HTTP ${res.status})`)
      }
      await onDerived(data)
      onClose()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Derived layer calculation failed')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Dialog open={open} onClose={onClose} size="md">
      <form onSubmit={handleSubmit}>
        <DialogTitle>Recalculate Slope, Relief &amp; Hillshade</DialogTitle>
        <DialogDescription>
          Derive local relief, physical slope (degrees), and shaded relief from the Elevation layer. Locked hexes on any derived layer are preserved.
        </DialogDescription>
        <DialogBody>
          <Fieldset>
            <FieldGroup>
              <div className="grid grid-cols-2 gap-3">
                <Field>
                  <Label>Light Azimuth (°)</Label>
                  <Input
                    type="number"
                    min={0}
                    max={360}
                    step={5}
                    value={azimuth}
                    onChange={(e) => setAzimuth(Number(e.target.value) || 0)}
                  />
                </Field>
                <Field>
                  <Label>Light Altitude (°)</Label>
                  <Input
                    type="number"
                    min={5}
                    max={89}
                    step={5}
                    value={altitude}
                    onChange={(e) => setAltitude(Number(e.target.value) || 45)}
                  />
                </Field>
              </div>

              <div className="flex flex-wrap gap-1.5">
                {[
                  { label: 'NW (315°)', az: 315 },
                  { label: 'N (0°)', az: 0 },
                  { label: 'NE (45°)', az: 45 },
                  { label: 'W (270°)', az: 270 },
                  { label: 'SW (225°)', az: 225 },
                ].map((p) => (
                  <button
                    key={p.az}
                    type="button"
                    onClick={() => setAzimuth(p.az)}
                    className={`rounded px-2 py-0.5 text-[11px] font-medium transition ${
                      azimuth === p.az
                        ? 'bg-sky-500/20 text-sky-300 ring-1 ring-sky-500/40'
                        : 'bg-zinc-800 text-zinc-400 hover:bg-zinc-700 hover:text-zinc-200'
                    }`}
                  >
                    {p.label}
                  </button>
                ))}
              </div>

              <div className="grid grid-cols-2 gap-3">
                <Field>
                  <Label>Vertical Exaggeration (Z-Factor)</Label>
                  <Input
                    type="number"
                    min={0.5}
                    max={20}
                    step={0.5}
                    value={zFactor}
                    onChange={(e) => setZFactor(Number(e.target.value) || 2)}
                  />
                </Field>
                <Field>
                  <Label>Local Relief Radius (rings)</Label>
                  <Input
                    type="number"
                    min={1}
                    max={4}
                    value={reliefRadius}
                    onChange={(e) => setReliefRadius(Number(e.target.value) || 1)}
                  />
                </Field>
              </div>

              <div className="space-y-2 pt-1">
                <CheckboxField>
                  <Checkbox checked={computeHillshade} onChange={setComputeHillshade} />
                  <Label>Hillshade (shaded relief)</Label>
                </CheckboxField>
                <CheckboxField>
                  <Checkbox checked={computeSlope} onChange={setComputeSlope} />
                  <Label>Slope (degrees)</Label>
                </CheckboxField>
                <CheckboxField>
                  <Checkbox checked={computeRelief} onChange={setComputeRelief} />
                  <Label>Local Relief (elevation range in meters)</Label>
                </CheckboxField>
              </div>

              {error && <ErrorMessage>{error}</ErrorMessage>}
            </FieldGroup>
          </Fieldset>
        </DialogBody>
        <DialogActions>
          <Button type="button" plain onClick={onClose} disabled={submitting}>
            Cancel
          </Button>
          <Button
            type="submit"
            color="sky"
            disabled={submitting || (!computeHillshade && !computeSlope && !computeRelief)}
          >
            {submitting ? 'Computing…' : 'Compute Derived Layers'}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  )
}
