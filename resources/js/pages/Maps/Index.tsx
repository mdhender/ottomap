import { Head, router } from '@inertiajs/react'
import { MapIcon, PlusIcon, TrashIcon } from '@heroicons/react/20/solid'
import { useState } from 'react'
import { NewMapDialog } from '../../components/NewMapDialog'
import { Badge } from '../../components/ui/badge'
import { Button } from '../../components/ui/button'
import { Divider } from '../../components/ui/divider'
import { Heading, Subheading } from '../../components/ui/heading'
import { Link } from '../../components/ui/link'
import { Text } from '../../components/ui/text'
import type { MapSummary } from '../../types/map'

interface IndexProps {
  maps: MapSummary[]
}

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`
}

export default function Index({ maps }: IndexProps) {
  const [newMapOpen, setNewMapOpen] = useState(false)

  function handleDelete(slug: string, name: string) {
    if (!window.confirm(`Delete "${name}" (${slug}.ottomap)? This cannot be undone.`)) {
      return
    }
    router.delete(`/maps/${slug}`)
  }

  return (
    <div className="min-h-screen bg-zinc-50 text-zinc-950 dark:bg-zinc-950 dark:text-white">
      <Head title="Ottomap — Hex World Atlas" />

      <header className="border-b border-zinc-200 bg-white dark:border-zinc-800 dark:bg-zinc-900">
        <div className="mx-auto flex max-w-6xl items-center justify-between px-6 py-4">
          <div className="flex items-center gap-3">
            <div className="flex size-9 items-center justify-center rounded-lg bg-zinc-900 text-white dark:bg-white dark:text-zinc-950">
              <MapIcon className="size-5" />
            </div>
            <div>
              <Heading level={1} className="text-lg/6">
                Ottomap
              </Heading>
              <Text className="text-xs">Hex Cartography &amp; Fantasy GIS</Text>
            </div>
          </div>

          <Button onClick={() => setNewMapOpen(true)}>
            <PlusIcon className="size-4" />
            New Map
          </Button>
        </div>
      </header>

      <main className="mx-auto max-w-6xl px-6 py-8">
        <div className="flex items-baseline justify-between">
          <Subheading>Local Maps</Subheading>
          <Text className="text-xs">
            {maps.length} {maps.length === 1 ? 'document' : 'documents'}
          </Text>
        </div>
        <Divider className="my-4" />

        {maps.length === 0 ? (
          <div className="flex flex-col items-center justify-center rounded-xl border border-dashed border-zinc-300 bg-white px-6 py-16 text-center dark:border-zinc-800 dark:bg-zinc-900/50">
            <MapIcon className="size-10 text-zinc-400" />
            <Heading level={2} className="mt-4 text-base">
              No maps yet
            </Heading>
            <Text className="mt-1 max-w-md">
              Create your first <code className="font-mono text-xs">.ottomap</code> SQLite world document to open the
              hex editor.
            </Text>
            <div className="mt-6">
              <Button onClick={() => setNewMapOpen(true)}>
                <PlusIcon className="size-4" />
                Create Your First Map
              </Button>
            </div>
          </div>
        ) : (
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {maps.map((m) => (
              <div
                key={m.slug}
                className="flex flex-col justify-between rounded-xl border border-zinc-200 bg-white p-5 shadow-xs transition hover:border-zinc-300 dark:border-zinc-800 dark:bg-zinc-900 dark:hover:border-zinc-700"
              >
                <div>
                  <div className="flex items-start justify-between gap-2">
                    <Link
                      href={`/maps/${m.slug}`}
                      className="text-base font-semibold text-zinc-950 hover:underline dark:text-white"
                    >
                      {m.name}
                    </Link>
                    <Badge color="zinc">{m.orientation === 'flat' ? 'Flat' : 'Pointy'}</Badge>
                  </div>

                  <p className="mt-1 font-mono text-xs text-zinc-500">{m.slug}.ottomap</p>

                  <dl className="mt-4 grid grid-cols-2 gap-y-2 text-xs text-zinc-600 dark:text-zinc-400">
                    <div>
                      <dt className="text-zinc-400 dark:text-zinc-500">Grid</dt>
                      <dd className="font-medium text-zinc-900 dark:text-zinc-200">
                        {m.cols.toLocaleString()} × {m.rows.toLocaleString()}
                      </dd>
                    </div>
                    <div>
                      <dt className="text-zinc-400 dark:text-zinc-500">Hexes</dt>
                      <dd className="font-medium text-zinc-900 dark:text-zinc-200">
                        {(m.cols * m.rows).toLocaleString()}
                      </dd>
                    </div>
                    <div>
                      <dt className="text-zinc-400 dark:text-zinc-500">Scale</dt>
                      <dd className="font-medium text-zinc-900 dark:text-zinc-200">
                        {((m.apothem_meters * 2) / 1000).toFixed(1)} km / hex
                      </dd>
                    </div>
                    <div>
                      <dt className="text-zinc-400 dark:text-zinc-500">Size</dt>
                      <dd className="font-medium text-zinc-900 dark:text-zinc-200">{formatBytes(m.file_bytes)}</dd>
                    </div>
                  </dl>
                </div>

                <div className="mt-5 flex items-center justify-between border-t border-zinc-100 pt-3 dark:border-zinc-800">
                  <Button href={`/maps/${m.slug}`} outline className="text-xs">
                    Open Editor
                  </Button>
                  <button
                    type="button"
                    onClick={() => handleDelete(m.slug, m.name)}
                    className="rounded p-1.5 text-zinc-400 hover:bg-red-50 hover:text-red-600 dark:hover:bg-red-950/40 dark:hover:text-red-400"
                    title="Delete map"
                  >
                    <TrashIcon className="size-4" />
                  </button>
                </div>
              </div>
            ))}
          </div>
        )}
      </main>

      <NewMapDialog open={newMapOpen} onClose={() => setNewMapOpen(false)} />
    </div>
  )
}
