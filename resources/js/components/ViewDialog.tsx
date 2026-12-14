import { useState, type FormEvent } from 'react'
import type { MapView, ViewConfig } from '../types/map'
import { Button } from './ui/button'
import { Dialog, DialogActions, DialogBody, DialogDescription, DialogTitle } from './ui/dialog'
import { ErrorMessage, Field, FieldGroup, Fieldset, Label } from './ui/fieldset'
import { Input } from './ui/input'

interface ViewDialogProps {
  slug: string
  open: boolean
  currentConfig: ViewConfig
  onClose: () => void
  onCreated: (view: MapView) => void
}

export function ViewDialog({ slug, open, currentConfig, onClose, onCreated }: ViewDialogProps) {
  const [name, setName] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)

  function handleClose() {
    setName('')
    setError(null)
    onClose()
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault()
    const trimmed = name.trim()
    if (!trimmed) {
      setError('View name is required.')
      return
    }

    setSubmitting(true)
    setError(null)
    try {
      const res = await fetch(`/api/maps/${slug}/views`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          name: trimmed,
          config_json: JSON.stringify(currentConfig),
        }),
      })
      if (!res.ok) {
        const body = (await res.json().catch(() => ({}))) as { message?: string }
        throw new Error(body.message || `Failed to create view (HTTP ${res.status})`)
      }
      const created = (await res.json()) as MapView
      onCreated(created)
      handleClose()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create view')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Dialog open={open} onClose={handleClose} size="sm">
      <DialogTitle>Save as Named View</DialogTitle>
      <DialogDescription>
        Captures the current layer visibility, feature overlays, and opacity sliders into a reusable presentation view.
      </DialogDescription>
      <form onSubmit={(e) => void handleSubmit(e)}>
        <DialogBody>
          <Fieldset>
            <FieldGroup>
              <Field>
                <Label>View Name</Label>
                <Input
                  name="view_title"
                  autoComplete="off"
                  data-1p-ignore
                  data-lpignore="true"
                  data-bwignore="true"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder="e.g. Trade Routes, Campaign Handout"
                  autoFocus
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
            {submitting ? 'Saving…' : 'Create View'}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  )
}
