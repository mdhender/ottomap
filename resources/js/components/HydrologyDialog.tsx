import { useState, type FormEvent } from 'react'
import { Button } from './ui/button'
import { Checkbox, CheckboxField } from './ui/checkbox'
import { Dialog, DialogActions, DialogBody, DialogDescription, DialogTitle } from './ui/dialog'
import { ErrorMessage, Field, FieldGroup, Fieldset, Label } from './ui/fieldset'
import { Input } from './ui/input'

export interface HydrologyResult {
  ocean_hexes: number
  land_hexes: number
  endorheic_hexes: number
  basin_count: number
  max_flow_accum: number
  river_edges_written: number
  locked_rivers_kept: number
  junctions_written: number
  outlets_written: number
  updated_hexes: number
  locked_skipped_hexes: number
  modified_layer_slugs: string[]
  elapsed_ms: number
}

export interface SimulationJobPayload {
  id: string
  map_slug: string
  kind: 'hydrology' | 'climate'
  status: 'queued' | 'running' | 'completed' | 'failed'
  error?: string
  hydrology?: HydrologyResult
}

interface HydrologyDialogProps {
  slug: string
  open: boolean
  onClose: () => void
  onBeforeRun: () => Promise<void>
  onCompleted: (result: HydrologyResult) => Promise<void>
}

async function pollSimulation(slug: string, jobId: string): Promise<SimulationJobPayload> {
  for (let i = 0; i < 600; i++) {
    await new Promise((resolve) => setTimeout(resolve, 250))
    const res = await fetch(`/api/maps/${slug}/simulations/${jobId}`)
    if (!res.ok) {
      throw new Error(`Simulation status check failed (HTTP ${res.status})`)
    }
    const job = (await res.json()) as SimulationJobPayload
    if (job.status === 'completed' || job.status === 'failed') {
      return job
    }
  }
  throw new Error('Hydrology simulation timed out waiting for worker')
}

export function HydrologyDialog({
  slug,
  open,
  onClose,
  onBeforeRun,
  onCompleted,
}: HydrologyDialogProps) {
  const [seaLevel, setSeaLevel] = useState(0)
  const [fillPits, setFillPits] = useState(true)
  const [maxFillDepth, setMaxFillDepth] = useState(0)
  const [weightByPrecip, setWeightByPrecip] = useState(false)
  const [extractRivers, setExtractRivers] = useState(true)
  const [riverThreshold, setRiverThreshold] = useState(0)
  const [extractVertices, setExtractVertices] = useState(true)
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
      setStatusLabel('Running hydrology job…')
      const res = await fetch(`/api/maps/${slug}/hydrology`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          sea_level: seaLevel,
          fill_pits: fillPits,
          max_fill_depth: maxFillDepth,
          weight_by_precipitation: weightByPrecip,
          extract_rivers: extractRivers,
          river_threshold: riverThreshold,
          extract_vertices: extractVertices,
        }),
      })
      const data = (await res.json()) as SimulationJobPayload & { error?: string }
      if (!res.ok && res.status !== 202) {
        throw new Error(data.error || `Hydrology failed (HTTP ${res.status})`)
      }

      let job = data
      if (job.status === 'queued' || job.status === 'running') {
        setStatusLabel('Waiting for background worker…')
        job = await pollSimulation(slug, job.id)
      }
      if (job.status === 'failed' || !job.hydrology) {
        throw new Error(job.error || 'Hydrology simulation failed')
      }

      setStatusLabel('Reloading layers & rivers…')
      await onCompleted(job.hydrology)
      onClose()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Hydrology simulation failed')
    } finally {
      setSubmitting(false)
      setStatusLabel(null)
    }
  }

  return (
    <Dialog open={open} onClose={onClose} size="md">
      <form onSubmit={handleSubmit}>
        <DialogTitle>Generate Drainage, Basins &amp; Rivers</DialogTitle>
        <DialogDescription>
          Computes ocean connectivity, coastal proximity, priority-flood pit filling, D6 drainage direction, flow accumulation, drainage basins, and canonical river edges. Locked hexes and locked river edges are preserved.
        </DialogDescription>
        <DialogBody>
          <Fieldset>
            <FieldGroup>
              <div className="grid grid-cols-2 gap-3">
                <Field>
                  <Label>Sea Level (m)</Label>
                  <Input
                    type="number"
                    step={10}
                    value={seaLevel}
                    onChange={(e) => setSeaLevel(Number(e.target.value) || 0)}
                  />
                </Field>
                <Field>
                  <Label>River Threshold (0 = auto)</Label>
                  <Input
                    type="number"
                    min={0}
                    step={5}
                    value={riverThreshold}
                    onChange={(e) => setRiverThreshold(Math.max(0, Number(e.target.value) || 0))}
                  />
                </Field>
              </div>

              <Field>
                <Label>Max Pit Fill Depth (m, 0 = fill all)</Label>
                <Input
                  type="number"
                  min={0}
                  step={25}
                  value={maxFillDepth}
                  onChange={(e) => setMaxFillDepth(Math.max(0, Number(e.target.value) || 0))}
                />
              </Field>

              <div className="space-y-2 pt-1">
                <CheckboxField>
                  <Checkbox checked={fillPits} onChange={setFillPits} />
                  <Label>Priority-flood depression filling</Label>
                </CheckboxField>
                <CheckboxField>
                  <Checkbox checked={weightByPrecip} onChange={setWeightByPrecip} />
                  <Label>Weight runoff by Annual Precipitation layer</Label>
                </CheckboxField>
                <CheckboxField>
                  <Checkbox checked={extractRivers} onChange={setExtractRivers} />
                  <Label>Extract canonical River edges (preserves locked rivers)</Label>
                </CheckboxField>
                <CheckboxField>
                  <Checkbox checked={extractVertices} onChange={setExtractVertices} disabled={!extractRivers} />
                  <Label>Record river Junction &amp; ocean Outlet vertices</Label>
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
            {submitting ? (statusLabel ?? 'Running…') : 'Run Hydrology'}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  )
}
