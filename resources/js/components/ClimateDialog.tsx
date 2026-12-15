import { useState, type FormEvent } from 'react'
import { Button } from './ui/button'
import { Checkbox, CheckboxField } from './ui/checkbox'
import { Dialog, DialogActions, DialogBody, DialogDescription, DialogTitle } from './ui/dialog'
import { ErrorMessage, Field, FieldGroup, Fieldset, Label } from './ui/fieldset'
import { Input } from './ui/input'

export interface ClimateResult {
  mean_temp_c: number
  min_temp_c: number
  max_temp_c: number
  mean_precip_mm: number
  max_precip_mm: number
  distinct_biomes: number
  updated_hexes: number
  locked_skipped_hexes: number
  modified_layer_slugs: string[]
  elapsed_ms: number
}

interface ClimateJobPayload {
  id: string
  map_slug: string
  kind: 'hydrology' | 'climate'
  status: 'queued' | 'running' | 'completed' | 'failed'
  error?: string
  climate?: ClimateResult
}

interface ClimateDialogProps {
  slug: string
  open: boolean
  onClose: () => void
  onBeforeRun: () => Promise<void>
  onCompleted: (result: ClimateResult) => Promise<void>
}

async function pollSimulation(slug: string, jobId: string): Promise<ClimateJobPayload> {
  for (let i = 0; i < 600; i++) {
    await new Promise((resolve) => setTimeout(resolve, 250))
    const res = await fetch(`/api/maps/${slug}/simulations/${jobId}`)
    if (!res.ok) {
      throw new Error(`Simulation status check failed (HTTP ${res.status})`)
    }
    const job = (await res.json()) as ClimateJobPayload
    if (job.status === 'completed' || job.status === 'failed') {
      return job
    }
  }
  throw new Error('Climate simulation timed out waiting for worker')
}

export function ClimateDialog({
  slug,
  open,
  onClose,
  onBeforeRun,
  onCompleted,
}: ClimateDialogProps) {
  const [minLatitude, setMinLatitude] = useState(-65)
  const [maxLatitude, setMaxLatitude] = useState(65)
  const [equatorTempC, setEquatorTempC] = useState(28)
  const [poleTempC, setPoleTempC] = useState(-12)
  const [lapseRate, setLapseRate] = useState(6.5)
  const [basePrecipMm, setBasePrecipMm] = useState(1100)
  const [orographicFactor, setOrographicFactor] = useState(1.0)
  const [usePlanetaryWinds, setUsePlanetaryWinds] = useState(true)
  const [windDirectionDeg, setWindDirectionDeg] = useState(270)
  const [updateNaturalCover, setUpdateNaturalCover] = useState(true)
  const [statusLabel, setStatusLabel] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)

  async function handleSubmit(e: FormEvent) {
    e.preventDefault()
    setSubmitting(true)
    setError(null)
    setStatusLabel('Saving pending edits…')
    try {
      await onBeforeRun()
      setStatusLabel('Running climate & biome job…')
      const res = await fetch(`/api/maps/${slug}/climate`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          min_latitude: minLatitude,
          max_latitude: maxLatitude,
          equator_temp_c: equatorTempC,
          pole_temp_c: poleTempC,
          lapse_rate_c_per_km: lapseRate,
          base_precipitation_mm: basePrecipMm,
          orographic_factor: orographicFactor,
          use_planetary_winds: usePlanetaryWinds,
          wind_direction_deg: windDirectionDeg,
          update_natural_land_cover: updateNaturalCover,
        }),
      })
      const data = (await res.json()) as ClimateJobPayload & { error?: string }
      if (!res.ok && res.status !== 202) {
        throw new Error(data.error || `Climate simulation failed (HTTP ${res.status})`)
      }

      let job = data
      if (job.status === 'queued' || job.status === 'running') {
        setStatusLabel('Waiting for background worker…')
        job = await pollSimulation(slug, job.id)
      }
      if (job.status === 'failed' || !job.climate) {
        throw new Error(job.error || 'Climate simulation failed')
      }

      setStatusLabel('Reloading climate & biome layers…')
      await onCompleted(job.climate)
      onClose()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Climate simulation failed')
    } finally {
      setSubmitting(false)
      setStatusLabel(null)
    }
  }

  return (
    <Dialog open={open} onClose={onClose} size="md">
      <form onSubmit={handleSubmit}>
        <DialogTitle>Generate Rainfall, Temperature &amp; Biomes</DialogTitle>
        <DialogDescription>
          Models latitudinal temperature with elevation lapse rate, orographic rainfall and rain shadows, and classifies terrestrial and marine biomes. Locked hexes on any layer are preserved as fixed boundary conditions.
        </DialogDescription>
        <DialogBody>
          <Fieldset>
            <FieldGroup>
              <div className="grid grid-cols-2 gap-3">
                <Field>
                  <Label>South Latitude (°)</Label>
                  <Input
                    type="number"
                    min={-90}
                    max={90}
                    step={5}
                    value={minLatitude}
                    onChange={(e) => setMinLatitude(Number(e.target.value) || 0)}
                  />
                </Field>
                <Field>
                  <Label>North Latitude (°)</Label>
                  <Input
                    type="number"
                    min={-90}
                    max={90}
                    step={5}
                    value={maxLatitude}
                    onChange={(e) => setMaxLatitude(Number(e.target.value) || 0)}
                  />
                </Field>
              </div>

              <div className="grid grid-cols-2 gap-3">
                <Field>
                  <Label>Equator Sea-Level Temp (°C)</Label>
                  <Input
                    type="number"
                    step={1}
                    value={equatorTempC}
                    onChange={(e) => setEquatorTempC(Number(e.target.value) || 0)}
                  />
                </Field>
                <Field>
                  <Label>Pole Sea-Level Temp (°C)</Label>
                  <Input
                    type="number"
                    step={1}
                    value={poleTempC}
                    onChange={(e) => setPoleTempC(Number(e.target.value) || 0)}
                  />
                </Field>
              </div>

              <div className="grid grid-cols-3 gap-3">
                <Field>
                  <Label>Lapse (°C/km)</Label>
                  <Input
                    type="number"
                    min={1}
                    max={15}
                    step={0.5}
                    value={lapseRate}
                    onChange={(e) => setLapseRate(Number(e.target.value) || 6.5)}
                  />
                </Field>
                <Field>
                  <Label>Base Rain (mm)</Label>
                  <Input
                    type="number"
                    min={100}
                    max={4000}
                    step={100}
                    value={basePrecipMm}
                    onChange={(e) => setBasePrecipMm(Number(e.target.value) || 1100)}
                  />
                </Field>
                <Field>
                  <Label>Orographic</Label>
                  <Input
                    type="number"
                    min={0}
                    max={4}
                    step={0.1}
                    value={orographicFactor}
                    onChange={(e) => setOrographicFactor(Math.max(0, Number(e.target.value) || 0))}
                  />
                </Field>
              </div>

              <div className="space-y-2 pt-1">
                <CheckboxField>
                  <Checkbox checked={usePlanetaryWinds} onChange={setUsePlanetaryWinds} />
                  <Label>Planetary wind belts (trade winds, westerlies, polar easterlies)</Label>
                </CheckboxField>

                {!usePlanetaryWinds && (
                  <Field>
                    <Label>Prevailing Wind From (° — 270 = West, 90 = East)</Label>
                    <Input
                      type="number"
                      min={0}
                      max={360}
                      step={15}
                      value={windDirectionDeg}
                      onChange={(e) => setWindDirectionDeg(Number(e.target.value) || 270)}
                    />
                  </Field>
                )}

                <CheckboxField>
                  <Checkbox checked={updateNaturalCover} onChange={setUpdateNaturalCover} />
                  <Label>Also derive Natural Land Cover layer</Label>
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
          <Button type="submit" color="sky" disabled={submitting}>
            {submitting ? (statusLabel ?? 'Running…') : 'Run Climate & Biomes'}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  )
}
