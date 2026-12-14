export type Orientation = 'flat' | 'pointy'
export type OffsetLayout = 'odd-q' | 'even-q' | 'odd-r' | 'even-r'
export type Origin = 'upper-left' | 'lower-left'
export type LayerKind = 'data' | 'derived' | 'presentation'
export type StorageType = 'float32' | 'int16' | 'uint16' | 'uint32' | 'uint8' | 'composition' | 'vector'
export type CategoryDomain = 'terrestrial' | 'marine' | 'inland_water' | 'any'

export interface MapSummary {
  slug: string
  name: string
  cols: number
  rows: number
  orientation: Orientation
  offset_layout: OffsetLayout
  apothem_meters: number
  wrap_x: boolean
  wrap_y: boolean
  file_bytes: number
  updated_at: string
}

export interface MapMeta {
  name: string
  cols: number
  rows: number
  chunk_size: number
  orientation: Orientation
  offset_layout: OffsetLayout
  origin: Origin
  apothem_meters: number
  wrap_x: boolean
  wrap_y: boolean
  default_terrain: number
  default_elevation: number
  created_at: string
  updated_at: string
}

export interface LayerCategory {
  layer_id: number
  code: number
  domain: CategoryDomain
  slug: string
  label: string
  color_hex: string
  pattern: string
  properties_json: string
}

export interface LayerPayload {
  id: number
  slug: string
  name: string
  kind: LayerKind
  storage_type: StorageType
  unit: string
  scale_factor: number
  min_value?: number
  max_value?: number
  default_value: number
  derived_from_json: string
  is_locked: boolean
  sort_order: number
  categories: LayerCategory[]
}

export interface MapView {
  id: number
  slug: string
  name: string
  is_default: boolean
  config_json: string
}
