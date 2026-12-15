import { useForm } from '@inertiajs/react'
import type { FormEvent } from 'react'
import { Button } from './ui/button'
import { Dialog, DialogActions, DialogBody, DialogDescription, DialogTitle } from './ui/dialog'
import { Description, ErrorMessage, Field, FieldGroup, Fieldset, Label } from './ui/fieldset'
import { Input } from './ui/input'
import { Select } from './ui/select'
import { Switch, SwitchField } from './ui/switch'

interface NewMapDialogProps {
  open: boolean
  onClose: () => void
}

const SIZE_PRESETS = [
  { label: '100 × 100', cols: 100, rows: 100 },
  { label: '200 × 150', cols: 200, rows: 150 },
  { label: '500 × 500', cols: 500, rows: 500 },
  { label: '1,000 × 1,000', cols: 1000, rows: 1000 },
]

const DEFAULT_TERRAINS = [
  { code: 0, label: 'Plains' },
  { code: 1, label: 'Rolling Hills' },
  { code: 3, label: 'Mountains' },
  { code: 20, label: 'Coastal Shallows' },
  { code: 21, label: 'Continental Shelf' },
  { code: 22, label: 'Deep Sea' },
]

export function NewMapDialog({ open, onClose }: NewMapDialogProps) {
  const { data, setData, post, processing, errors, reset } = useForm({
    name: 'Kingdom of Marajanda',
    cols: 200,
    rows: 150,
    orientation: 'flat',
    origin: 'upper-left',
    apothem_meters: 5000,
    wrap_x: false,
    wrap_y: false,
    default_terrain: 0,
    default_elevation: 100,
  })

  function handleSubmit(e: FormEvent) {
    e.preventDefault()
    post('/maps', {
      onSuccess: () => {
        reset()
        onClose()
      },
    })
  }

  return (
    <Dialog open={open} onClose={onClose} size="xl">
      <form onSubmit={handleSubmit}>
        <DialogTitle>New Map</DialogTitle>
        <DialogDescription>
          Creates a self-contained SQLite <code className="font-mono text-xs">.ottomap</code> document seeded with the
          Fantasy World layer preset.
        </DialogDescription>

        <DialogBody>
          <Fieldset>
            <FieldGroup>
              <Field>
                <Label>Map name</Label>
                <Input
                  name="map_title"
                  autoComplete="off"
                  data-1p-ignore
                  data-lpignore="true"
                  data-bwignore="true"
                  value={data.name}
                  onChange={(e) => setData('name', e.target.value)}
                  placeholder="Kingdom of Marajanda"
                  autoFocus
                />
                {errors.name && <ErrorMessage>{errors.name}</ErrorMessage>}
              </Field>

              <div>
                <div className="mb-2 flex items-center justify-between">
                  <span className="text-sm font-medium text-zinc-950 dark:text-white">Dimensions (hexes)</span>
                  <div className="flex gap-1.5">
                    {SIZE_PRESETS.map((preset) => (
                      <button
                        key={preset.label}
                        type="button"
                        onClick={() => {
                          setData('cols', preset.cols)
                          setData('rows', preset.rows)
                        }}
                        className="rounded border border-zinc-200 px-2 py-0.5 text-xs text-zinc-600 hover:bg-zinc-100 dark:border-zinc-700 dark:text-zinc-300 dark:hover:bg-zinc-800"
                      >
                        {preset.label}
                      </button>
                    ))}
                  </div>
                </div>
                <div className="grid grid-cols-2 gap-4">
                  <Field>
                    <Label>Columns</Label>
                    <Input
                      type="number"
                      min={4}
                      max={2000}
                      value={data.cols}
                      onChange={(e) => setData('cols', Number(e.target.value))}
                    />
                    {errors.cols && <ErrorMessage>{errors.cols}</ErrorMessage>}
                  </Field>
                  <Field>
                    <Label>Rows</Label>
                    <Input
                      type="number"
                      min={4}
                      max={2000}
                      value={data.rows}
                      onChange={(e) => setData('rows', Number(e.target.value))}
                    />
                    {errors.rows && <ErrorMessage>{errors.rows}</ErrorMessage>}
                  </Field>
                </div>
              </div>

              <div className="grid grid-cols-2 gap-4">
                <Field>
                  <Label>Orientation</Label>
                  <Select
                    value={data.orientation}
                    onChange={(e) => setData('orientation', e.target.value)}
                  >
                    <option value="flat">Flat top (odd-q)</option>
                    <option value="pointy">Pointy top (odd-r)</option>
                  </Select>
                  {errors.orientation && <ErrorMessage>{errors.orientation}</ErrorMessage>}
                </Field>

                <Field>
                  <Label>Coordinate origin</Label>
                  <Select value={data.origin} onChange={(e) => setData('origin', e.target.value)}>
                    <option value="upper-left">Upper left</option>
                    <option value="lower-left">Lower left</option>
                  </Select>
                </Field>
              </div>

              <div className="grid grid-cols-3 gap-4">
                <Field>
                  <Label>Hex apothem (m)</Label>
                  <Input
                    type="number"
                    min={1}
                    step="any"
                    value={data.apothem_meters}
                    onChange={(e) => setData('apothem_meters', Number(e.target.value))}
                  />
                  <Description>{((data.apothem_meters * 2) / 1000).toFixed(1)} km across</Description>
                  {errors.apothem_meters && <ErrorMessage>{errors.apothem_meters}</ErrorMessage>}
                </Field>

                <Field>
                  <Label>Default terrain</Label>
                  <Select
                    value={data.default_terrain}
                    onChange={(e) => setData('default_terrain', Number(e.target.value))}
                  >
                    {DEFAULT_TERRAINS.map((t) => (
                      <option key={t.code} value={t.code}>
                        {t.label}
                      </option>
                    ))}
                  </Select>
                </Field>

                <Field>
                  <Label>Default elevation (m)</Label>
                  <Input
                    type="number"
                    min={-12000}
                    max={12000}
                    value={data.default_elevation}
                    onChange={(e) => setData('default_elevation', Number(e.target.value))}
                  />
                  {errors.default_elevation && <ErrorMessage>{errors.default_elevation}</ErrorMessage>}
                </Field>
              </div>

              <div className="grid grid-cols-2 gap-4 pt-1">
                <SwitchField>
                  <Label>Horizontal wrapping</Label>
                  <Description>Cylindrical east–west seam</Description>
                  <Switch checked={data.wrap_x} onChange={(checked) => setData('wrap_x', checked)} />
                </SwitchField>

                <SwitchField>
                  <Label>Vertical wrapping</Label>
                  <Description>Toroidal north–south seam</Description>
                  <Switch checked={data.wrap_y} onChange={(checked) => setData('wrap_y', checked)} />
                </SwitchField>
              </div>
            </FieldGroup>
          </Fieldset>
        </DialogBody>

        <DialogActions>
          <Button plain type="button" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" disabled={processing}>
            {processing ? 'Creating…' : 'Create Map'}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  )
}
