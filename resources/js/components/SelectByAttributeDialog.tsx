import { PlusIcon, TrashIcon } from '@heroicons/react/20/solid'
import { useMemo, useState, type FormEvent } from 'react'
import { isDenseStorageType, type ChunkStore } from '../editor/chunkStore'
import {
  selectByAttribute,
  type AttributeCondition,
  type AttributeOperator,
  type AttributeQueryResult,
  type SelectionMask,
  type SelectionMode,
} from '../editor/selection'
import type { LayerPayload } from '../types/map'
import { Badge } from './ui/badge'
import { Button } from './ui/button'
import { Dialog, DialogActions, DialogBody, DialogDescription, DialogTitle } from './ui/dialog'
import { Select } from './ui/select'

interface DraftCondition {
  id: number
  layerId: number
  op: AttributeOperator
  value: number
  valueMax: number
  values: number[]
}

interface SelectByAttributeDialogProps {
  open: boolean
  onClose: () => void
  layers: LayerPayload[]
  store: ChunkStore
  selectionMask: SelectionMask
  activeLayer: LayerPayload | undefined
  onSelectionApplied: (result: AttributeQueryResult) => void
  onSelectAndFill?: (result: AttributeQueryResult) => void
}

const NUMERIC_OPS: { value: AttributeOperator; label: string }[] = [
  { value: 'between', label: 'Between' },
  { value: 'gt', label: '>' },
  { value: 'gte', label: '>=' },
  { value: 'lt', label: '<' },
  { value: 'lte', label: '<=' },
  { value: 'eq', label: '=' },
  { value: 'neq', label: '!=' },
]

const CATEGORICAL_OPS: { value: AttributeOperator; label: string }[] = [
  { value: 'eq', label: '=' },
  { value: 'neq', label: '!=' },
  { value: 'in', label: 'IN' },
  { value: 'not_in', label: 'NOT IN' },
]

function makeDefaultCondition(id: number, layer: LayerPayload): DraftCondition {
  if (layer.categories.length > 0) {
    const first = layer.categories[0].code
    return {
      id,
      layerId: layer.id,
      op: 'eq',
      value: first,
      valueMax: first,
      values: [first],
    }
  }
  if (layer.slug === 'elevation') {
    return { id, layerId: layer.id, op: 'between', value: 200, valueMax: 800, values: [] }
  }
  if (layer.slug === 'precipitation') {
    return { id, layerId: layer.id, op: 'gt', value: 1000, valueMax: 2000, values: [] }
  }
  return {
    id,
    layerId: layer.id,
    op: 'gte',
    value: layer.default_value,
    valueMax: layer.default_value + 100,
    values: [],
  }
}

export function SelectByAttributeDialog({
  open,
  onClose,
  layers,
  store,
  selectionMask,
  activeLayer,
  onSelectionApplied,
  onSelectAndFill,
}: SelectByAttributeDialogProps) {
  const denseLayers = useMemo(() => layers.filter((l) => isDenseStorageType(l.storage_type)), [layers])

  const [combinator, setCombinator] = useState<'AND' | 'OR'>('AND')
  const [mode, setMode] = useState<SelectionMode>('replace')
  const [nextId, setNextId] = useState(2)
  const [conditions, setConditions] = useState<DraftCondition[]>(() => {
    const firstLayer = denseLayers.find((l) => l.slug === 'elevation') ?? denseLayers[0]
    return firstLayer ? [makeDefaultCondition(1, firstLayer)] : []
  })
  const [lastResult, setLastResult] = useState<AttributeQueryResult | null>(null)

  const layerById = useMemo(() => {
    const m = new Map<number, LayerPayload>()
    for (const l of denseLayers) m.set(l.id, l)
    return m
  }, [denseLayers])

  function addCondition() {
    if (denseLayers.length === 0) return
    const usedIds = new Set(conditions.map((c) => c.layerId))
    const unused = denseLayers.find((l) => !usedIds.has(l.id)) ?? denseLayers[0]
    setConditions((prev) => [...prev, makeDefaultCondition(nextId, unused)])
    setNextId((n) => n + 1)
  }

  function removeCondition(id: number) {
    setConditions((prev) => prev.filter((c) => c.id !== id))
  }

  function updateCondition(id: number, patch: Partial<DraftCondition>) {
    setConditions((prev) =>
      prev.map((c) => {
        if (c.id !== id) return c
        return { ...c, ...patch }
      })
    )
  }

  function changeConditionLayer(id: number, newLayerId: number) {
    const layer = layerById.get(newLayerId)
    if (!layer) return
    setConditions((prev) => prev.map((c) => (c.id === id ? makeDefaultCondition(id, layer) : c)))
  }

  function toggleCategoryValue(id: number, code: number) {
    setConditions((prev) =>
      prev.map((c) => {
        if (c.id !== id) return c
        const exists = c.values.includes(code)
        const nextValues = exists ? c.values.filter((v) => v !== code) : [...c.values, code]
        return { ...c, values: nextValues }
      })
    )
  }

  function buildConditions(): AttributeCondition[] {
    return conditions.map((c) => ({
      layerId: c.layerId,
      op: c.op,
      value: c.value,
      valueMax: c.valueMax,
      values: c.values,
    }))
  }

  function runQuery(andFill: boolean) {
    const result = selectByAttribute(
      store,
      { combinator, conditions: buildConditions() },
      selectionMask,
      mode
    )
    setLastResult(result)
    if (andFill && onSelectAndFill) {
      onSelectAndFill(result)
      onClose()
    } else {
      onSelectionApplied(result)
    }
  }

  function handleSubmit(e: FormEvent) {
    e.preventDefault()
    runQuery(false)
    onClose()
  }

  const canFillActive = Boolean(activeLayer && isDenseStorageType(activeLayer.storage_type) && !activeLayer.is_locked)

  return (
    <Dialog open={open} onClose={onClose} size="2xl">
      <form onSubmit={handleSubmit}>
        <DialogTitle>Select by Attribute</DialogTitle>
        <DialogDescription>
          Evaluate compound geographical queries directly over in-memory layer chunks with zero server round-trip.
        </DialogDescription>

        <DialogBody className="space-y-4">
          <div className="flex flex-wrap items-center gap-3 text-xs">
            <div className="flex items-center gap-2">
              <span className="text-zinc-400">Match</span>
              <Select
                value={combinator}
                onChange={(e) => setCombinator(e.target.value as 'AND' | 'OR')}
                className="w-36"
              >
                <option value="AND">ALL (AND)</option>
                <option value="OR">ANY (OR)</option>
              </Select>
            </div>

            <div className="flex items-center gap-2">
              <span className="text-zinc-400">Selection</span>
              <Select
                value={mode}
                onChange={(e) => setMode(e.target.value as SelectionMode)}
                className="w-44"
              >
                <option value="replace">Replace selection</option>
                <option value="add">Add to selection</option>
                <option value="subtract">Subtract from selection</option>
              </Select>
            </div>

            {lastResult && (
              <div className="ml-auto flex items-center gap-2">
                <Badge color="sky">{lastResult.matchedCount.toLocaleString()} matched</Badge>
                <span className="font-mono text-[11px] text-zinc-400">{lastResult.elapsedMs.toFixed(1)} ms</span>
              </div>
            )}
          </div>

          <div className="space-y-2.5">
            {conditions.map((cond) => {
              const layer = layerById.get(cond.layerId)
              const isCategorical = Boolean(layer && layer.categories.length > 0)
              const ops = isCategorical ? CATEGORICAL_OPS : NUMERIC_OPS
              const isMulti = cond.op === 'in' || cond.op === 'not_in'
              const isBetween = cond.op === 'between'

              return (
                <div
                  key={cond.id}
                  className="rounded-lg border border-zinc-800 bg-zinc-950/60 p-2.5"
                >
                  <div className="flex flex-wrap items-center gap-2">
                    <Select
                      value={cond.layerId}
                      onChange={(e) => changeConditionLayer(cond.id, Number(e.target.value))}
                      className="w-44"
                    >
                      {denseLayers.map((l) => (
                        <option key={l.id} value={l.id}>
                          {l.name}
                        </option>
                      ))}
                    </Select>

                    <Select
                      value={cond.op}
                      onChange={(e) => updateCondition(cond.id, { op: e.target.value as AttributeOperator })}
                      className="w-28"
                    >
                      {ops.map((o) => (
                        <option key={o.value} value={o.value}>
                          {o.label}
                        </option>
                      ))}
                    </Select>

                    {!isCategorical ? (
                      <div className="flex flex-1 items-center gap-1.5">
                        <input
                          type="number"
                          value={cond.value}
                          onChange={(e) => updateCondition(cond.id, { value: Number(e.target.value) })}
                          className="w-24 rounded-md border border-zinc-700 bg-zinc-900 px-2 py-1.5 font-mono text-xs text-zinc-100 focus:border-sky-500 focus:outline-none"
                        />
                        {isBetween && (
                          <>
                            <span className="text-xs text-zinc-500">to</span>
                            <input
                              type="number"
                              value={cond.valueMax}
                              onChange={(e) => updateCondition(cond.id, { valueMax: Number(e.target.value) })}
                              className="w-24 rounded-md border border-zinc-700 bg-zinc-900 px-2 py-1.5 font-mono text-xs text-zinc-100 focus:border-sky-500 focus:outline-none"
                            />
                          </>
                        )}
                        {layer?.unit && <span className="font-mono text-xs text-zinc-500">{layer.unit}</span>}
                      </div>
                    ) : !isMulti ? (
                      <Select
                        value={cond.value}
                        onChange={(e) => updateCondition(cond.id, { value: Number(e.target.value) })}
                        className="min-w-40 flex-1"
                      >
                        {layer?.categories.map((cat) => (
                          <option key={cat.code} value={cat.code}>
                            {cat.label}
                          </option>
                        ))}
                      </Select>
                    ) : (
                      <div className="flex-1 text-xs text-zinc-400">
                        {cond.values.length} categor{cond.values.length === 1 ? 'y' : 'ies'} selected
                      </div>
                    )}

                    <button
                      type="button"
                      disabled={conditions.length <= 1}
                      onClick={() => removeCondition(cond.id)}
                      className="rounded p-1.5 text-zinc-500 hover:bg-zinc-800 hover:text-red-400 disabled:opacity-30"
                      title="Remove condition"
                    >
                      <TrashIcon className="size-4" />
                    </button>
                  </div>

                  {isCategorical && isMulti && layer && (
                    <div className="mt-2 flex flex-wrap gap-1.5 border-t border-zinc-800/80 pt-2">
                      {layer.categories.map((cat) => {
                        const checked = cond.values.includes(cat.code)
                        return (
                          <button
                            key={cat.code}
                            type="button"
                            onClick={() => toggleCategoryValue(cond.id, cat.code)}
                            className={`flex items-center gap-1.5 rounded px-2 py-0.5 text-[11px] transition ${
                              checked
                                ? 'bg-sky-500/20 text-sky-200 ring-1 ring-sky-500/50'
                                : 'bg-zinc-900 text-zinc-400 hover:bg-zinc-800 hover:text-zinc-200'
                            }`}
                          >
                            <span
                              className="size-2.5 rounded-xs border border-white/15"
                              style={{ backgroundColor: cat.color_hex }}
                            />
                            <span>{cat.label}</span>
                          </button>
                        )
                      })}
                    </div>
                  )}
                </div>
              )
            })}
          </div>

          <button
            type="button"
            onClick={addCondition}
            className="inline-flex items-center gap-1 rounded-md border border-dashed border-zinc-700 px-2.5 py-1.5 text-xs text-zinc-300 hover:border-zinc-500 hover:text-white"
          >
            <PlusIcon className="size-3.5" />
            <span>Add Condition</span>
          </button>
        </DialogBody>

        <DialogActions>
          <Button plain type="button" onClick={onClose}>
            Cancel
          </Button>
          <Button outline type="button" onClick={() => runQuery(false)}>
            Preview
          </Button>
          {canFillActive && onSelectAndFill && (
            <Button outline type="button" onClick={() => runQuery(true)}>
              Select &amp; Fill {activeLayer?.name}
            </Button>
          )}
          <Button color="sky" type="submit">
            Select Matching
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  )
}
