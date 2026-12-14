package document

import "database/sql"

type seedLayer struct {
	slug        string
	name        string
	kind        string
	storageType string
	unit        string
	scaleFactor float64
	defaultVal  float64
	derivedFrom string
	categories  []seedCategory
}

type seedCategory struct {
	code     int
	domain   string
	slug     string
	label    string
	colorHex string
}

type seedView struct {
	slug      string
	name      string
	isDefault bool
	config    string
}

func seedFantasyWorldPreset(tx *sql.Tx, defaultElevation float64, defaultTerrain int) error {
	layers := []seedLayer{
		{slug: "elevation", name: "Elevation", kind: "data", storageType: "float32", unit: "m", scaleFactor: 1.0, defaultVal: defaultElevation},
		{
			slug: "terrain", name: "Terrain", kind: "data", storageType: "uint16", scaleFactor: 1.0, defaultVal: float64(defaultTerrain),
			categories: []seedCategory{
				{0, "terrestrial", "plains", "Plains", "#c5d88a"},
				{1, "terrestrial", "rolling_hills", "Rolling Hills", "#b4c478"},
				{2, "terrestrial", "rugged_hills", "Rugged Hills", "#9ea96a"},
				{3, "terrestrial", "mountains", "Mountains", "#8f8576"},
				{4, "terrestrial", "high_mountains", "High Mountains", "#c8c5c0"},
				{5, "terrestrial", "plateau", "Plateau", "#cbb889"},
				{6, "terrestrial", "depression", "Depression", "#a89d76"},
				{10, "inland_water", "lake", "Lake", "#5ba4cf"},
				{20, "marine", "coastal_shallows", "Coastal Shallows", "#6cbcd6"},
				{21, "marine", "continental_shelf", "Continental Shelf", "#3c8dbc"},
				{22, "marine", "deep_sea", "Deep Sea", "#1f5380"},
			},
		},
		{
			slug: "biome", name: "Biome", kind: "derived", storageType: "uint16", scaleFactor: 1.0, derivedFrom: `["temperature","precipitation","hydrology"]`,
			categories: []seedCategory{
				{0, "terrestrial", "temperate_deciduous_forest", "Temperate Deciduous Forest", "#689f38"},
				{1, "terrestrial", "temperate_grassland", "Temperate Grassland", "#aed581"},
				{2, "terrestrial", "boreal_forest", "Boreal Forest", "#33691e"},
				{3, "terrestrial", "tropical_rainforest", "Tropical Rainforest", "#1b5e20"},
				{4, "terrestrial", "tropical_seasonal_forest", "Tropical Seasonal Forest", "#388e3c"},
				{5, "terrestrial", "savanna", "Savanna", "#cddc39"},
				{6, "terrestrial", "mediterranean", "Mediterranean Woodland & Scrub", "#9e9d24"},
				{7, "terrestrial", "desert", "Desert", "#e6c27a"},
				{8, "terrestrial", "tundra", "Tundra", "#b0bec5"},
				{20, "marine", "polar_marine", "Polar Marine", "#90caf9"},
				{21, "marine", "temperate_coastal", "Temperate Coastal", "#4fc3f7"},
				{22, "marine", "tropical_coastal", "Tropical Coastal", "#26c6da"},
				{23, "marine", "estuarine", "Estuarine", "#4db6ac"},
				{24, "marine", "open_ocean", "Open Ocean", "#1976d2"},
				{25, "marine", "deep_ocean", "Deep Ocean", "#0d47a1"},
			},
		},
		{
			slug: "land_cover", name: "Current Land Cover", kind: "data", storageType: "uint16", scaleFactor: 1.0,
			categories: []seedCategory{
				{0, "terrestrial", "grassland", "Grassland", "#a5d66f"},
				{1, "terrestrial", "dense_forest", "Dense Forest", "#2e6b34"},
				{2, "terrestrial", "open_woodland", "Open Woodland", "#5a8f49"},
				{3, "terrestrial", "shrubland", "Shrubland", "#9eb368"},
				{4, "terrestrial", "cropland", "Cropland", "#e3c76b"},
				{5, "terrestrial", "pasture", "Pasture", "#c7d978"},
				{6, "terrestrial", "bare_soil", "Bare Soil", "#b89c74"},
				{7, "terrestrial", "exposed_rock", "Exposed Rock", "#8d8a84"},
				{8, "terrestrial", "wetland", "Wetland", "#5c8d89"},
				{9, "terrestrial", "snow_ice", "Permanent Snow & Ice", "#eef4f8"},
				{10, "terrestrial", "built_up", "Built-Up", "#c06c5c"},
				{20, "any", "open_water", "Open Water", "#3c8dbc"},
				{21, "marine", "sea_ice", "Sea Ice", "#d8ecf8"},
				{22, "marine", "coral_reef", "Coral Reef", "#45c4b0"},
				{23, "marine", "kelp_forest", "Kelp Forest", "#2d7d6e"},
			},
		},
		{slug: "natural_land_cover", name: "Natural Land Cover", kind: "derived", storageType: "uint16", scaleFactor: 1.0, derivedFrom: `["terrain","biome","soil_fertility","hydrology"]`},
		{slug: "land_cover_composition", name: "Land Cover Distribution", kind: "data", storageType: "composition", unit: "%", scaleFactor: 1.0},
		{
			slug: "land_use", name: "Land Use", kind: "data", storageType: "uint16", scaleFactor: 1.0,
			categories: []seedCategory{
				{0, "any", "wilderness", "Unused Wilderness", "#d4d4d4"},
				{1, "terrestrial", "farming", "Cultivation / Farming", "#d9a441"},
				{2, "terrestrial", "fallow", "Fallow", "#c4b078"},
				{3, "terrestrial", "grazing", "Grazing", "#9cc46a"},
				{4, "terrestrial", "managed_forestry", "Managed Forestry", "#3b7a4a"},
				{5, "terrestrial", "hunting_preserve", "Hunting Preserve", "#527853"},
				{6, "terrestrial", "quarrying", "Quarrying / Mining", "#7d7772"},
				{20, "marine", "coastal_fishing", "Coastal Fishing", "#3d85b8"},
			},
		},
		{slug: "temperature", name: "Mean Annual Temperature", kind: "data", storageType: "int16", unit: "°C", scaleFactor: 0.1, defaultVal: 150},
		{slug: "precipitation", name: "Annual Precipitation", kind: "derived", storageType: "uint16", unit: "mm/year", scaleFactor: 1.0, defaultVal: 800, derivedFrom: `["elevation","temperature"]`},
		{slug: "soil_fertility", name: "Soil Fertility", kind: "data", storageType: "uint8", unit: "%", scaleFactor: 1.0, defaultVal: 50},
		{slug: "local_relief", name: "Local Relief", kind: "derived", storageType: "float32", unit: "m", scaleFactor: 1.0, derivedFrom: `["elevation"]`},
		{slug: "slope", name: "Slope", kind: "derived", storageType: "float32", unit: "deg", scaleFactor: 1.0, derivedFrom: `["elevation"]`},
		{slug: "hillshade", name: "Hillshade", kind: "derived", storageType: "uint8", scaleFactor: 1.0, derivedFrom: `["elevation"]`},
		{slug: "coastal_proximity", name: "Coastal Proximity", kind: "derived", storageType: "uint16", unit: "hexes", scaleFactor: 1.0, derivedFrom: `["terrain"]`},
		{slug: "drainage_dir", name: "Drainage Direction", kind: "derived", storageType: "uint8", scaleFactor: 1.0, derivedFrom: `["elevation"]`},
		{slug: "flow_accum", name: "Flow Accumulation", kind: "derived", storageType: "uint32", scaleFactor: 1.0, derivedFrom: `["drainage_dir"]`},
		{slug: "drainage_basin", name: "Drainage Basins", kind: "derived", storageType: "uint32", scaleFactor: 1.0, derivedFrom: `["drainage_dir"]`},
	}

	for i, l := range layers {
		derived := l.derivedFrom
		if derived == "" {
			derived = "[]"
		}
		res, err := tx.Exec(
			`INSERT INTO layers (slug, name, kind, storage_type, unit, scale_factor, default_value, derived_from_json, sort_order)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			l.slug, l.name, l.kind, l.storageType, l.unit, l.scaleFactor, l.defaultVal, derived, i,
		)
		if err != nil {
			return err
		}
		layerID, err := res.LastInsertId()
		if err != nil {
			return err
		}
		for _, c := range l.categories {
			if _, err := tx.Exec(
				`INSERT INTO layer_categories (layer_id, code, domain, slug, label, color_hex)
				 VALUES (?, ?, ?, ?, ?, ?)`,
				layerID, c.code, c.domain, c.slug, c.label, c.colorHex,
			); err != nil {
				return err
			}
		}
	}

	views := []seedView{
		{
			slug:      "player",
			name:      "Player",
			isDefault: true,
			config:    `{"visible":["terrain","land_cover","hillshade","rivers","roads","settlements","labels","hex_outlines"],"opacity":{"land_cover":85,"hillshade":40,"rivers":100,"roads":100,"settlements":100,"labels":100}}`,
		},
		{
			slug:   "physical",
			name:   "Physical",
			config: `{"visible":["elevation","terrain","hillshade","rivers","hex_outlines"],"opacity":{"terrain":45,"elevation":100,"hillshade":50,"rivers":100}}`,
		},
		{
			slug:   "ecological",
			name:   "Ecological",
			config: `{"visible":["biome","land_cover","precipitation","rivers"],"opacity":{"biome":90,"land_cover":50,"precipitation":35,"rivers":85}}`,
		},
		{
			slug:   "political",
			name:   "Political",
			config: `{"visible":["terrain","borders","roads","settlements","labels"],"opacity":{"terrain":75,"borders":100,"roads":90,"settlements":100,"labels":100}}`,
		},
		{
			slug:   "hydrological",
			name:   "Hydrological",
			config: `{"visible":["elevation","flow_accum","drainage_basin","rivers","vertices"],"opacity":{"elevation":85,"flow_accum":70,"drainage_basin":40,"rivers":100,"vertices":100}}`,
		},
		{
			slug:   "gamemaster",
			name:   "Gamemaster",
			config: `{"visible":["land_cover","terrain","hillshade","rivers","roads","borders","vertices","settlements","labels","hex_outlines"],"opacity":{"terrain":100,"land_cover":65,"hillshade":35,"rivers":100,"roads":100,"borders":100,"vertices":90,"settlements":100,"labels":100}}`,
		},
	}

	for _, v := range views {
		isDef := 0
		if v.isDefault {
			isDef = 1
		}
		if _, err := tx.Exec(
			`INSERT INTO views (slug, name, is_default, config_json) VALUES (?, ?, ?, ?)`,
			v.slug, v.name, isDef, v.config,
		); err != nil {
			return err
		}
	}

	if err := seedDefaultSymbols(tx); err != nil {
		return err
	}

	return nil
}
