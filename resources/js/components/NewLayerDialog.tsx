import { PlusIcon, TrashIcon } from '@heroicons/react/20/solid'
import { useState, type FormEvent } from 'react'
import type { CategoryDomain, LayerPayload, StorageType } from '../types/map'
import { Button } from './ui/button'
import { Dialog, DialogActions, DialogBody, DialogDescription, DialogTitle } from './ui/dialog'
import { ErrorMessage, Field, FieldGroup, Fieldset, Label } from './ui/fieldset'
import { Input } from './ui/input'
import { Select } from './ui/select'

interface NewLayerDialogProps {
  slug: string
  open: boolean
  onClose: () => void
  onCreated: (layer: LayerPayload) => void
}

interface DraftCategory {
  label: string
  color_hex: string
  domain: CategoryDomain
}

const DEFAULT_DRAFT_CATEGORIES: DraftCategory[] = [
  { label: 'Default', color_hex: '#3f3f46', domain: 'any' },
  { label: 'Primary', color_hex: '#38bdf8', domain: 'any' },
]

export function NewLayerDialog({ slug, open, onClose, onCreated }: NewLayerDialogProps) {
  const [name, setName] = useState('')
  const [mode, setMode] = useState<'categorical' | 'numeric'>('categorical')
  const [storageType, setStorageType] = useState<StorageType>('float32')
  const [unit, setUnit] = useState('')
  const [defaultValue, setDefaultValue] = useState(0)
  const [categories, setCategories] = useState<DraftCategory[]>(DEFAULT_DRAFT_CATEGORIES)
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)

  function resetForm() {
    setName('')
    setMode('categorical')
    setStorageType('float32')
    setUnit('')
    setDefaultValue(0)
    setCategories(DEFAULT_DRAFT_CATEGORIES)
    setError(null)
  }

  function handleClose() {
    resetForm()
    onClose()
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault()
    const trimmed = name.trim()
    if (!trimmed) {
      setError('Layer name is required.')
      return
    }

    setSubmitting(true)
    setError(null)
    try {
      const payload =
        mode === 'categorical'
          ? {
              name: trimmed,
              storage_type: 'uint16',
              default_value: 0,
              categories: categories
                .filter((c) => c.label.trim() !== '')
                .map((c, i) => ({
                  code: i,
                  domain: c.domain,
                  label: c.label.trim(),
                  color_hex: c.color_hex,
                })),
            }
          : {
              name: trimmed,
              storage_type: storageType,
              unit: unit.trim(),
              default_value: Number(defaultValue) || 0,
              categories: [],
            }

      const res = await fetch(`/api/maps/${slug}/layers`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      })
      if (!res.ok) {
        const errBody = (await res.json().catch(() => null)) as { message?: string } | null
        throw new Error(errBody?.message || `Failed to create layer (HTTP ${res.status})`)
      }

      const created = (await res.json()) as LayerPayload
      resetForm()
      onCreated(created)
      onClose()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create layer')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Dialog open={open} onClose={handleClose} size="lg">
      <form onSubmit={(e) => void handleSubmit(e)}>
        <DialogTitle>New Custom Layer</DialogTitle>
        <DialogDescription>
          Add a custom categorical or numeric data layer stored as 64×64 chunks in this <code className="font-mono text-xs">.ottomap</code> file.
        </DialogDescription>

        <DialogBody>
          <Fieldset>
            <FieldGroup>
              <Field>
                <Label>Layer name</Label>
                <Input
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder="e.g. Political Control, Magic Leylines, Population"
                  autoFocus
                />
              </Field>

              <div className="grid grid-cols-2 gap-4">
                <Field>
                  <Label>Layer kind</Label>
                  <Select
                    value={mode}
                    onChange={(e) => setMode(e.target.value as 'categorical' | 'numeric')}
                  >
                    <option value="categorical">Categorical (Palette swatches)</option>
                    <option value="numeric">Numeric (Continuous values)</option>
                  </Select>
                </Field>

                {mode === 'numeric' ? (
                  <Field>
                    <Label>Storage type</Label>
                    <Select
                      value={storageType}
                      onChange={(e) => setStorageType(e.target.value as StorageType)}
                    >
                      <option value="float32">float32 (decimal)</option>
                      <option value="int16">int16 (signed integer)</option>
                      <option value="uint16">uint16 (0 – 65,535)</option>
                      <option value="uint8">uint8 (0 – 255)</option>
                    </Select>
                  </Field>
                ) : (
                  <Field>
                    <Label>Storage type</Label>
                    <Input value="uint16 (category codes)" disabled />
                  </Field>
                )}
              </div>

              {mode === 'numeric' ? (
                <div className="grid grid-cols-2 gap-4">
                  <Field>
                    <Label>Unit (optional)</Label>
                    <Input
                      value={unit}
                      onChange={(e) => setUnit(e.target.value)}
                      placeholder="e.g. %, m, people"
                    />
                  </Field>
                  <Field>
                    <Label>Default value</Label>
                    <Input
                      type="number"
                      step="any"
                      value={defaultValue}
                      onChange={(e) => setDefaultValue(Number(e.target.value))}
                    />
                  </Field>
                </div>
              ) : (
                <div>
                  <div className="mb-2 flex items-center justify-between">
                    <span className="text-sm font-medium text-zinc-950 dark:text-white">Initial categories</span>
                    <button
                      type="button"
                      onClick={() =>
                        setCategories((prev) => [
                          ...prev,
                          { label: `Category ${prev.length}`, color_hex: '#10b981', domain: 'any' },
                        ])
                      }
                      className="inline-flex items-center gap-1 rounded border border-zinc-700 px-2 py-0.5 text-xs text-zinc-300 hover:bg-zinc-800"
                    >
                      <PlusIcon className="size-3.5" />
                      Add category
                    </button>
                  </div>
                  <div className="max-h-48 space-y-2 overflow-y-auto pr-1">
                    {categories.map((cat, idx) => (
                      <div key={idx} className="flex items-center gap-2">
                        <input
                          type="color"
                          value={cat.color_hex}
                          onChange={(e) =>
                            setCategories((prev) =>
                              prev.map((c, i) => (i === idx ? { ...c, color_hex: e.target.value } : c))
                            )
                          }
                          className="h-8 w-9 shrink-0 cursor-pointer rounded border border-zinc-700 bg-transparent p-0.5"
                        />
                        <Input
                          value={cat.label}
                          onChange={(e) =>
                            setCategories((prev) =>
                              prev.map((c, i) => (i === idx ? { ...c, label: e.target.value } : c))
                            )
                          }
                          placeholder="Category label"
                        />
                        <button
                          type="button"
                          disabled={categories.length <= 1}
                          onClick={() => setCategories((prev) => prev.filter((_, i) => i !== idx))}
                          className="rounded p-1.5 text-zinc-400 hover:bg-zinc-800 hover:text-red-400 disabled:opacity-30"
                          title="Remove category"
                        >
                          <TrashIcon className="size-4" />
                        </button>
                      </div>
                    ))}
                  </div>
                </div>
              )}

              {error && <ErrorMessage>{error}</ErrorMessage>}
            </FieldGroup>
          </Fieldset>
        </DialogBody>

        <DialogActions>
          <Button plain type="button" onClick={handleClose}>
            Cancel
          </Button>
          <Button type="submit" disabled={submitting}>
            {submitting ? 'Creating…' : 'Create Layer'}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  )
}
