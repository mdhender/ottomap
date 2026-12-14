import { useState, type FormEvent } from 'react'
import type { MapSymbol, SymbolCategory } from '../types/map'
import { Button } from './ui/button'
import { Dialog, DialogActions, DialogBody, DialogDescription, DialogTitle } from './ui/dialog'
import { ErrorMessage, Field, FieldGroup, Fieldset, Label } from './ui/fieldset'
import { Input } from './ui/input'
import { Select } from './ui/select'
import { Textarea } from './ui/textarea'

interface SymbolDialogProps {
  slug: string
  open: boolean
  onClose: () => void
  onCreated: (symbol: MapSymbol) => void
}

const DEFAULT_SVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32">
  <polygon points="16,4 28,26 4,26" fill="#38bdf8" stroke="#18181b" stroke-width="2" stroke-linejoin="round"/>
</svg>`

export function SymbolDialog({ slug, open, onClose, onCreated }: SymbolDialogProps) {
  const [name, setName] = useState('')
  const [category, setCategory] = useState<SymbolCategory>('landmark')
  const [scale, setScale] = useState('1.0')
  const [svgContent, setSvgContent] = useState(DEFAULT_SVG)
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)

  function handleClose() {
    setName('')
    setCategory('landmark')
    setScale('1.0')
    setSvgContent(DEFAULT_SVG)
    setError(null)
    onClose()
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault()
    const trimmedName = name.trim()
    const trimmedSvg = svgContent.trim()
    if (!trimmedName) {
      setError('Symbol name is required.')
      return
    }
    if (!trimmedSvg.includes('<svg')) {
      setError('Paste valid SVG markup starting with <svg ...>.')
      return
    }

    setSubmitting(true)
    setError(null)
    try {
      const res = await fetch(`/api/maps/${slug}/symbols`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          name: trimmedName,
          category,
          svg_content: trimmedSvg,
          default_scale: Math.max(0.25, Math.min(3, Number(scale) || 1.0)),
          anchor_x: 0.5,
          anchor_y: 0.5,
        }),
      })
      if (!res.ok) {
        const body = (await res.json().catch(() => ({}))) as { message?: string }
        throw new Error(body.message || `Failed to save symbol (HTTP ${res.status})`)
      }
      const created = (await res.json()) as MapSymbol
      onCreated(created)
      handleClose()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save symbol')
    } finally {
      setSubmitting(false)
    }
  }

  const previewUrl = svgContent.includes('<svg')
    ? `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svgContent.trim())}`
    : null

  return (
    <Dialog open={open} onClose={handleClose} size="md">
      <DialogTitle>Add SVG Symbol</DialogTitle>
      <DialogDescription>
        Embed a custom SVG icon directly into this .ottomap document&apos;s symbol library.
      </DialogDescription>
      <form onSubmit={(e) => void handleSubmit(e)}>
        <DialogBody>
          <Fieldset>
            <FieldGroup>
              <div className="grid grid-cols-3 gap-3">
                <div className="col-span-2">
                  <Field>
                    <Label>Symbol Name</Label>
                    <Input
                      name="symbol_title"
                      autoComplete="off"
                      data-1p-ignore
                      data-lpignore="true"
                      data-bwignore="true"
                      value={name}
                      onChange={(e) => setName(e.target.value)}
                      placeholder="e.g. Arcane Spire"
                      autoFocus
                    />
                  </Field>
                </div>
                <Field>
                  <Label>Category</Label>
                  <Select
                    name="category"
                    value={category}
                    onChange={(e) => setCategory(e.target.value as SymbolCategory)}
                  >
                    <option value="settlement">Settlement</option>
                    <option value="landmark">Landmark</option>
                    <option value="resource">Resource</option>
                    <option value="decor">Decor</option>
                  </Select>
                </Field>
              </div>

              <div className="flex items-end gap-4">
                <div className="w-32">
                  <Field>
                    <Label>Default Scale</Label>
                    <Input
                      name="scale"
                      type="number"
                      step="0.1"
                      min="0.3"
                      max="3.0"
                      value={scale}
                      onChange={(e) => setScale(e.target.value)}
                    />
                  </Field>
                </div>
                <div className="flex items-center gap-2 rounded-lg border border-zinc-800 bg-zinc-950/70 px-3 py-2">
                  <span className="text-xs text-zinc-400">Preview</span>
                  {previewUrl ? (
                    <img src={previewUrl} alt="SVG preview" className="size-8" />
                  ) : (
                    <span className="text-xs text-zinc-600">—</span>
                  )}
                </div>
              </div>

              <Field>
                <Label>SVG Markup</Label>
                <Textarea
                  name="svg_content"
                  rows={5}
                  value={svgContent}
                  onChange={(e) => setSvgContent(e.target.value)}
                  className="font-mono text-xs"
                />
                {error && <ErrorMessage>{error}</ErrorMessage>}
              </Field>
            </FieldGroup>
          </Fieldset>
        </DialogBody>
        <DialogActions>
          <Button plain onClick={handleClose}>
            Cancel
          </Button>
          <Button type="submit" disabled={submitting}>
            {submitting ? 'Adding…' : 'Add Symbol'}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  )
}
