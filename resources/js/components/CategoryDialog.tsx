import { useEffect, useState, type FormEvent } from 'react'
import type { CategoryDomain, LayerCategory, LayerPayload } from '../types/map'
import { Button } from './ui/button'
import { Dialog, DialogActions, DialogBody, DialogDescription, DialogTitle } from './ui/dialog'
import { ErrorMessage, Field, FieldGroup, Fieldset, Label } from './ui/fieldset'
import { Input } from './ui/input'
import { Select } from './ui/select'

interface CategoryDialogProps {
  slug: string
  layer: LayerPayload
  editing: LayerCategory | null
  open: boolean
  onClose: () => void
  onSaved: (category: LayerCategory, isNew: boolean) => void
  onDeleted: (code: number) => void
}

export function CategoryDialog({
  slug,
  layer,
  editing,
  open,
  onClose,
  onSaved,
  onDeleted,
}: CategoryDialogProps) {
  const [label, setLabel] = useState('')
  const [colorHex, setColorHex] = useState('#38bdf8')
  const [domain, setDomain] = useState<CategoryDomain>('terrestrial')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!open) return
    if (editing) {
      setLabel(editing.label)
      setColorHex(editing.color_hex)
      setDomain(editing.domain)
    } else {
      setLabel('')
      setColorHex('#38bdf8')
      setDomain('terrestrial')
    }
    setError(null)
  }, [open, editing])

  async function handleSubmit(e: FormEvent) {
    e.preventDefault()
    const trimmed = label.trim()
    if (!trimmed) {
      setError('Label is required.')
      return
    }

    setSubmitting(true)
    setError(null)
    try {
      const url = editing
        ? `/api/maps/${slug}/layers/${layer.id}/categories/${editing.code}`
        : `/api/maps/${slug}/layers/${layer.id}/categories`
      const method = editing ? 'PATCH' : 'POST'

      const res = await fetch(url, {
        method,
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          label: trimmed,
          color_hex: colorHex,
          domain,
        }),
      })
      if (!res.ok) {
        const errBody = (await res.json().catch(() => null)) as { message?: string } | null
        throw new Error(errBody?.message || `Request failed (HTTP ${res.status})`)
      }

      const saved = (await res.json()) as LayerCategory
      onSaved(saved, !editing)
      onClose()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save category')
    } finally {
      setSubmitting(false)
    }
  }

  async function handleDelete() {
    if (!editing) return
    setSubmitting(true)
    setError(null)
    try {
      const res = await fetch(`/api/maps/${slug}/layers/${layer.id}/categories/${editing.code}`, {
        method: 'DELETE',
      })
      if (!res.ok) {
        throw new Error(`Failed to delete category (HTTP ${res.status})`)
      }
      onDeleted(editing.code)
      onClose()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete category')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Dialog open={open} onClose={onClose} size="sm">
      <form onSubmit={(e) => void handleSubmit(e)}>
        <DialogTitle>{editing ? 'Edit Category' : `Add Category · ${layer.name}`}</DialogTitle>
        <DialogDescription>
          {editing
            ? `Code #${editing.code} on ${layer.name}.`
            : `Creates a new palette swatch stored in this map's SQLite database.`}
        </DialogDescription>

        <DialogBody>
          <Fieldset>
            <FieldGroup>
              <Field>
                <Label>Label</Label>
                <Input
                  value={label}
                  onChange={(e) => setLabel(e.target.value)}
                  placeholder="e.g. Volcanic Wastes"
                  autoFocus
                />
              </Field>

              <div className="grid grid-cols-2 gap-4">
                <Field>
                  <Label>Color</Label>
                  <div className="mt-2 flex items-center gap-2">
                    <input
                      type="color"
                      value={colorHex}
                      onChange={(e) => setColorHex(e.target.value)}
                      className="h-9 w-11 shrink-0 cursor-pointer rounded border border-zinc-700 bg-transparent p-0.5"
                    />
                    <Input
                      value={colorHex}
                      onChange={(e) => setColorHex(e.target.value)}
                      className="font-mono"
                    />
                  </div>
                </Field>

                <Field>
                  <Label>Domain</Label>
                  <Select value={domain} onChange={(e) => setDomain(e.target.value as CategoryDomain)}>
                    <option value="terrestrial">Terrestrial</option>
                    <option value="marine">Marine</option>
                    <option value="inland_water">Inland Water</option>
                    <option value="any">Any</option>
                  </Select>
                </Field>
              </div>

              {error && <ErrorMessage>{error}</ErrorMessage>}
            </FieldGroup>
          </Fieldset>
        </DialogBody>

        <DialogActions>
          {editing && (
            <Button
              plain
              type="button"
              disabled={submitting}
              onClick={() => void handleDelete()}
              className="mr-auto text-red-400 hover:text-red-300"
            >
              Delete
            </Button>
          )}
          <Button plain type="button" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" disabled={submitting}>
            {submitting ? 'Saving…' : editing ? 'Save Changes' : 'Add Category'}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  )
}
