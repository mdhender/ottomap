package climate

import (
	"fmt"
	"math"
	"time"

	"app/pkg/document"
	"app/pkg/hex"
	"app/pkg/hydrology"
)

// Seeded biome category codes from pkg/document/preset.go.
const (
	BiomeTemperateDeciduousForest uint16 = 0
	BiomeTemperateGrassland       uint16 = 1
	BiomeBorealForest             uint16 = 2
	BiomeTropicalRainforest       uint16 = 3
	BiomeTropicalSeasonalForest   uint16 = 4
	BiomeSavanna                  uint16 = 5
	BiomeMediterranean            uint16 = 6
	BiomeDesert                   uint16 = 7
	BiomeTundra                   uint16 = 8

	BiomePolarMarine      uint16 = 20
	BiomeTemperateCoastal uint16 = 21
	BiomeTropicalCoastal  uint16 = 22
	BiomeEstuarine        uint16 = 23
	BiomeOpenOcean        uint16 = 24
	BiomeDeepOcean        uint16 = 25
)

// Seeded land cover category codes from pkg/document/preset.go.
const (
	LandCoverGrassland    uint16 = 0
	LandCoverDenseForest  uint16 = 1
	LandCoverOpenWoodland uint16 = 2
	LandCoverShrubland    uint16 = 3
	LandCoverBareSoil     uint16 = 6
	LandCoverExposedRock  uint16 = 7
	LandCoverWetland      uint16 = 8
	LandCoverSnowIce      uint16 = 9
	LandCoverOpenWater    uint16 = 20
	LandCoverSeaIce       uint16 = 21
)

// Options configures a climate & biome derivation run.
type Options struct {
	SeaLevel               float32  `json:"sea_level"`
	MinLatitude            *float64 `json:"min_latitude,omitempty"`
	MaxLatitude            *float64 `json:"max_latitude,omitempty"`
	EquatorTempC           *float64 `json:"equator_temp_c,omitempty"`
	PoleTempC              *float64 `json:"pole_temp_c,omitempty"`
	LapseRateCPerKm        float64  `json:"lapse_rate_c_per_km"`
	BasePrecipitationMm    float64  `json:"base_precipitation_mm"`
	OrographicFactor       *float64 `json:"orographic_factor,omitempty"`
	WindDirectionDeg       float64  `json:"wind_direction_deg"`
	UsePlanetaryWinds      *bool    `json:"use_planetary_winds,omitempty"`
	UpdateNaturalLandCover *bool    `json:"update_natural_land_cover,omitempty"`
}

// DefaultOptions returns sensible defaults for Earth-like climate & biome derivation.
func DefaultOptions() Options {
	minLat := -65.0
	maxLat := 65.0
	eqTemp := 28.0
	poleTemp := -12.0
	oro := 1.0
	t := true
	return Options{
		SeaLevel:               0,
		MinLatitude:            &minLat,
		MaxLatitude:            &maxLat,
		EquatorTempC:           &eqTemp,
		PoleTempC:              &poleTemp,
		LapseRateCPerKm:        6.5,
		BasePrecipitationMm:    1100.0,
		OrographicFactor:       &oro,
		WindDirectionDeg:       270.0,
		UsePlanetaryWinds:      &t,
		UpdateNaturalLandCover: &t,
	}
}

// NormalizeOptions applies defaults and validates bounds.
func NormalizeOptions(opts Options) (Options, error) {
	if opts.MinLatitude == nil {
		v := -65.0
		opts.MinLatitude = &v
	}
	if opts.MaxLatitude == nil {
		v := 65.0
		opts.MaxLatitude = &v
	}
	if *opts.MinLatitude < -90 || *opts.MinLatitude > 90 || *opts.MaxLatitude < -90 || *opts.MaxLatitude > 90 {
		return opts, fmt.Errorf("latitude bounds must be between -90 and 90")
	}
	if *opts.MinLatitude > *opts.MaxLatitude {
		return opts, fmt.Errorf("min_latitude must be <= max_latitude")
	}
	if opts.EquatorTempC == nil {
		v := 28.0
		opts.EquatorTempC = &v
	}
	if opts.PoleTempC == nil {
		v := -12.0
		opts.PoleTempC = &v
	}
	if opts.LapseRateCPerKm <= 0 {
		opts.LapseRateCPerKm = 6.5
	}
	if opts.LapseRateCPerKm > 20 {
		return opts, fmt.Errorf("lapse_rate_c_per_km must be <= 20")
	}
	if opts.BasePrecipitationMm <= 0 {
		opts.BasePrecipitationMm = 1100.0
	}
	if opts.BasePrecipitationMm > 6000 {
		return opts, fmt.Errorf("base_precipitation_mm must be <= 6000")
	}
	if opts.OrographicFactor == nil {
		v := 1.0
		opts.OrographicFactor = &v
	}
	if *opts.OrographicFactor < 0 || *opts.OrographicFactor > 5 {
		return opts, fmt.Errorf("orographic_factor must be between 0 and 5")
	}
	if opts.UsePlanetaryWinds == nil {
		t := true
		opts.UsePlanetaryWinds = &t
	}
	if opts.UpdateNaturalLandCover == nil {
		t := true
		opts.UpdateNaturalLandCover = &t
	}
	return opts, nil
}

// Result summarizes the outputs of a climate & biome derivation run.
type Result struct {
	MeanTempC          float64    `json:"mean_temp_c"`
	MinTempC           float64    `json:"min_temp_c"`
	MaxTempC           float64    `json:"max_temp_c"`
	MeanPrecipMm       float64    `json:"mean_precip_mm"`
	MaxPrecipMm        uint16     `json:"max_precip_mm"`
	DistinctBiomes     int        `json:"distinct_biomes"`
	UpdatedHexes       int        `json:"updated_hexes"`
	LockedSkippedHexes int        `json:"locked_skipped_hexes"`
	ModifiedChunks     []ChunkRef `json:"modified_chunks"`
	ModifiedLayerSlugs []string   `json:"modified_layer_slugs"`
	ElapsedMs          float64    `json:"elapsed_ms"`
}

// Compute derives temperature, precipitation, biome, and optionally natural_land_cover
// while strictly preserving per-hex lock bitmasks on every target layer.
func Compute(doc *document.Document, opts Options) (Result, error) {
	start := time.Now()
	opts, err := NormalizeOptions(opts)
	if err != nil {
		return Result{}, err
	}

	meta := doc.Meta()
	grid := doc.Grid()
	cols, rows := meta.Cols, meta.Rows
	total := cols * rows

	elevBuf, err := loadFloat32Layer(doc, "elevation")
	if err != nil {
		return Result{}, err
	}
	tempBuf, err := loadInt16Layer(doc, "temperature")
	if err != nil {
		return Result{}, err
	}
	precipBuf, err := loadUint16Layer(doc, "precipitation")
	if err != nil {
		return Result{}, err
	}
	biomeBuf, err := loadUint16Layer(doc, "biome")
	if err != nil {
		return Result{}, err
	}

	var natCoverBuf *uint16LayerBuffer
	if *opts.UpdateNaturalLandCover {
		if b, bErr := loadUint16Layer(doc, "natural_land_cover"); bErr == nil {
			natCoverBuf = b
		}
	}

	var coastVals []uint16
	if cBuf, cErr := loadUint16Layer(doc, "coastal_proximity"); cErr == nil {
		coastVals = cBuf.values
	}
	flowVals, _ := loadUint32Values(doc, "flow_accum")

	elev := elevBuf.values
	ocean := hydrology.OceanMask(grid, elev, opts.SeaLevel)

	// Precompute latitude per row: row 0 = MaxLatitude (north), row rows-1 = MinLatitude (south).
	latByRow := make([]float64, rows)
	minLat := *opts.MinLatitude
	maxLat := *opts.MaxLatitude
	if rows == 1 {
		latByRow[0] = (minLat + maxLat) * 0.5
	} else {
		for r := range rows {
			t := float64(r) / float64(rows-1)
			latByRow[r] = maxLat + (minLat-maxLat)*t
		}
	}

	tempDirty := make(map[uint64]struct{})
	precipDirty := make(map[uint64]struct{})
	biomeDirty := make(map[uint64]struct{})
	natCoverDirty := make(map[uint64]struct{})

	updatedHexes := 0
	lockedSkipped := 0

	// 1. Mean Annual Temperature (int16, 0.1°C units).
	eqTemp := *opts.EquatorTempC
	poleTemp := *opts.PoleTempC
	for row := range rows {
		latDeg := latByRow[row]
		absLat := math.Abs(latDeg)
		cosLat := math.Cos(absLat * math.Pi / 180.0)
		if cosLat < 0 {
			cosLat = 0
		}
		baseSeaTemp := poleTemp + (eqTemp-poleTemp)*math.Pow(cosLat, 1.15)
		rowOff := row * cols
		for col := range cols {
			idx := rowOff + col
			if tempBuf.layer.IsLocked || tempBuf.locks[idx] {
				lockedSkipped++
				continue
			}
			tC := baseSeaTemp
			if !ocean[idx] {
				if elev[idx] > opts.SeaLevel {
					tC -= (float64(elev[idx]-opts.SeaLevel) / 1000.0) * opts.LapseRateCPerKm
				}
				if coastVals != nil {
					// Subtle continentality: interiors at high latitudes cool slightly, low latitudes warm slightly.
					dist := math.Min(1.0, float64(coastVals[idx])/40.0)
					if absLat > 35 {
						tC -= dist * 2.5
					} else if absLat < 25 {
						tC += dist * 1.5
					}
				}
			}
			encoded := int16(math.Round(clamp(tC, -60, 60) * 10.0))
			if tempBuf.values[idx] != encoded {
				tempBuf.values[idx] = encoded
				cx, cy, _ := hex.ChunkCoord(col, row)
				tempDirty[chunkKey(cx, cy)] = struct{}{}
				updatedHexes++
			}
		}
	}

	// 2. Annual Precipitation (uint16, mm/year) via moisture advection + orographic lift/rain shadow.
	rawPrecip := computePrecipitation(grid, elev, ocean, tempBuf.values, flowVals, latByRow, opts, meta.ApothemMeters)
	for row := range rows {
		rowOff := row * cols
		for col := range cols {
			idx := rowOff + col
			if precipBuf.layer.IsLocked || precipBuf.locks[idx] {
				lockedSkipped++
				continue
			}
			val := rawPrecip[idx]
			if precipBuf.values[idx] != val {
				precipBuf.values[idx] = val
				cx, cy, _ := hex.ChunkCoord(col, row)
				precipDirty[chunkKey(cx, cy)] = struct{}{}
				updatedHexes++
			}
		}
	}

	// 3. Biome classification (uses final temperature and precipitation, including locked values!).
	// Precompute estuarine ocean mask (ocean hexes adjacent to a river hex with high flow_accum).
	var estuarine []bool
	if flowVals != nil {
		estuarine = make([]bool, total)
		for row := range rows {
			rowOff := row * cols
			for col := range cols {
				idx := rowOff + col
				if !ocean[idx] {
					continue
				}
				h := grid.OffsetToHex(col, row)
				for _, nb := range grid.Neighbors(h) {
					oc := grid.HexToOffset(nb)
					nIdx := oc.Row*cols + oc.Col
					if !ocean[nIdx] && flowVals[nIdx] >= 25 {
						estuarine[idx] = true
						break
					}
				}
			}
		}
	}

	biomeSeen := make(map[uint16]struct{})
	for row := range rows {
		rowOff := row * cols
		for col := range cols {
			idx := rowOff + col
			if biomeBuf.layer.IsLocked || biomeBuf.locks[idx] {
				lockedSkipped++
				biomeSeen[biomeBuf.values[idx]] = struct{}{}
				continue
			}
			tC := float64(tempBuf.values[idx]) * 0.1
			pMm := float64(precipBuf.values[idx])
			isEst := estuarine != nil && estuarine[idx]
			code := classifyBiome(ocean[idx], elev[idx], tC, pMm, isEst)
			biomeSeen[code] = struct{}{}
			if biomeBuf.values[idx] != code {
				biomeBuf.values[idx] = code
				cx, cy, _ := hex.ChunkCoord(col, row)
				biomeDirty[chunkKey(cx, cy)] = struct{}{}
				updatedHexes++
			}
		}
	}

	// 4. Optional Natural Land Cover derivation.
	if natCoverBuf != nil {
		for row := range rows {
			rowOff := row * cols
			for col := range cols {
				idx := rowOff + col
				if natCoverBuf.layer.IsLocked || natCoverBuf.locks[idx] {
					lockedSkipped++
					continue
				}
				tC := float64(tempBuf.values[idx]) * 0.1
				var fl uint32
				if flowVals != nil {
					fl = flowVals[idx]
				}
				cover := deriveNaturalLandCover(ocean[idx], elev[idx], tC, biomeBuf.values[idx], fl)
				if natCoverBuf.values[idx] != cover {
					natCoverBuf.values[idx] = cover
					cx, cy, _ := hex.ChunkCoord(col, row)
					natCoverDirty[chunkKey(cx, cy)] = struct{}{}
					updatedHexes++
				}
			}
		}
	}

	// Persist all modified chunks in a single SQLite transaction.
	var allChunks []document.Chunk
	var allRefs []ChunkRef
	var modSlugs []string

	tChunks, tRefs := tempBuf.buildDirtyChunks(tempDirty)
	if len(tChunks) > 0 {
		allChunks = append(allChunks, tChunks...)
		allRefs = append(allRefs, tRefs...)
		modSlugs = append(modSlugs, tempBuf.layer.Slug)
	}
	pChunks, pRefs := precipBuf.buildDirtyChunks(precipDirty)
	if len(pChunks) > 0 {
		allChunks = append(allChunks, pChunks...)
		allRefs = append(allRefs, pRefs...)
		modSlugs = append(modSlugs, precipBuf.layer.Slug)
	}
	bChunks, bRefs := biomeBuf.buildDirtyChunks(biomeDirty)
	if len(bChunks) > 0 {
		allChunks = append(allChunks, bChunks...)
		allRefs = append(allRefs, bRefs...)
		modSlugs = append(modSlugs, biomeBuf.layer.Slug)
	}
	if natCoverBuf != nil {
		nChunks, nRefs := natCoverBuf.buildDirtyChunks(natCoverDirty)
		if len(nChunks) > 0 {
			allChunks = append(allChunks, nChunks...)
			allRefs = append(allRefs, nRefs...)
			modSlugs = append(modSlugs, natCoverBuf.layer.Slug)
		}
	}

	if len(allChunks) > 0 {
		if err := doc.WriteChunks(allChunks); err != nil {
			return Result{}, fmt.Errorf("write climate chunks: %w", err)
		}
	}

	// Compute summary statistics.
	var sumTemp, sumPrecip float64
	minTemp := math.MaxFloat64
	maxTemp := -math.MaxFloat64
	var maxPrecip uint16
	for i := range total {
		tC := float64(tempBuf.values[i]) * 0.1
		sumTemp += tC
		if tC < minTemp {
			minTemp = tC
		}
		if tC > maxTemp {
			maxTemp = tC
		}
		p := precipBuf.values[i]
		sumPrecip += float64(p)
		if p > maxPrecip {
			maxPrecip = p
		}
	}
	if total == 0 {
		minTemp, maxTemp = 0, 0
	}

	return Result{
		MeanTempC:          math.Round((sumTemp/float64(max(1, total)))*10) / 10,
		MinTempC:           math.Round(minTemp*10) / 10,
		MaxTempC:           math.Round(maxTemp*10) / 10,
		MeanPrecipMm:       math.Round(sumPrecip / float64(max(1, total))),
		MaxPrecipMm:        maxPrecip,
		DistinctBiomes:     len(biomeSeen),
		UpdatedHexes:       updatedHexes,
		LockedSkippedHexes: lockedSkipped,
		ModifiedChunks:     allRefs,
		ModifiedLayerSlugs: modSlugs,
		ElapsedMs:          float64(time.Since(start).Microseconds()) / 1000.0,
	}, nil
}

func computePrecipitation(
	grid *hex.Grid,
	elev []float32,
	ocean []bool,
	tempRaw []int16,
	flowVals []uint32,
	latByRow []float64,
	opts Options,
	apothemMeters float64,
) []uint16 {
	cols, rows := grid.Cols, grid.Rows
	total := cols * rows
	precipF := make([]float64, total)

	oroFactor := *opts.OrographicFactor
	usePlanetary := *opts.UsePlanetaryWinds
	globalDir := 1 // +1 = west-to-east, -1 = east-to-west
	if !usePlanetary {
		// Meteorological wind direction: 270° = from West (blowing East, +1); 90° = from East (blowing West, -1).
		rad := opts.WindDirectionDeg * math.Pi / 180.0
		if math.Sin(rad) > 0 {
			globalDir = -1
		}
	}

	// Scale moisture decay across continent width so both 64-wide and 1000-wide maps have realistic interiors.
	// Approximately e^-1 over ~1800 km (or ~35% of map width on smaller maps).
	hexKm := max(1.0, (apothemMeters*2.0)/1000.0)
	decayPerHex := clamp(hexKm/1800.0, 0.008, 0.08)

	passes := 1
	if grid.WrapX {
		passes = 2
	}

	for row := range rows {
		absLat := math.Abs(latByRow[row])
		step := globalDir
		if usePlanetary {
			if absLat < 30.0 || absLat >= 60.0 {
				step = -1 // Trade winds & polar easterlies: blow East-to-West
			} else {
				step = 1 // Mid-latitude westerlies: blow West-to-East
			}
		}

		// Hadley/Ferrel cell latitude precipitation multiplier.
		belt := latitudeRainBelt(absLat)

		moisture := 0.85
		prevElev := float32(0)
		rowOff := row * cols

		for pass := range passes {
			for k := range cols {
				var col int
				if step > 0 {
					col = k
				} else {
					col = cols - 1 - k
				}
				idx := rowOff + col
				tC := float64(tempRaw[idx]) * 0.1
				if k == 0 && pass == 0 {
					prevElev = max(elev[idx], opts.SeaLevel)
				}

				if ocean[idx] {
					// Evaporation recharges air parcel moisture over warm oceans.
					evapCap := 0.65 + 0.55*clamp((tC+10.0)/40.0, 0, 1)
					moisture += (evapCap - moisture) * 0.35
					prevElev = opts.SeaLevel
					if pass == passes-1 {
						precipF[idx] = opts.BasePrecipitationMm * belt * (0.75 + 0.35*moisture)
					}
					continue
				}

				curElev := max(elev[idx], opts.SeaLevel)
				dhKm := float64(curElev-prevElev) / 1000.0

				// Orographic lift on windward slopes; rain shadow on leeward slopes.
				orographicBoost := 0.0
				if dhKm > 0 {
					orographicBoost = dhKm * 0.9 * oroFactor
				} else if dhKm < 0 {
					// Slight adiabatic warming/drying on leeward descent.
					orographicBoost = dhKm * 0.25 * oroFactor
				}

				rainRate := clamp(0.45+orographicBoost, 0.08, 2.6)
				localPrecip := opts.BasePrecipitationMm * belt * moisture * rainRate

				// Deplete air parcel moisture proportionally to precipitation dropped + baseline drying.
				depletion := decayPerHex + max(0, dhKm)*0.32*oroFactor
				moisture = clamp(moisture*(1.0-clamp(depletion, 0, 0.75))+0.015, 0.06, 1.4)
				prevElev = curElev

				if pass == passes-1 {
					precipF[idx] = localPrecip
				}
			}
		}
	}

	// Light vertical smoothing (3-row kernel) to blend planetary wind band transitions cleanly.
	out := make([]uint16, total)
	for row := range rows {
		rowOff := row * cols
		rUp := max(0, row-1) * cols
		rDn := min(rows-1, row+1) * cols
		for col := range cols {
			idx := rowOff + col
			p := precipF[idx]*0.6 + precipF[rUp+col]*0.2 + precipF[rDn+col]*0.2
			if !ocean[idx] && flowVals != nil && flowVals[idx] >= 20 {
				// Riparian moisture bonus along major rivers.
				bonus := math.Min(250.0, math.Log2(float64(flowVals[idx]))*30.0)
				p += bonus
			}
			out[idx] = uint16(math.Round(clamp(p, 0, 6000)))
		}
	}

	return out
}

func latitudeRainBelt(absLat float64) float64 {
	// ITCZ equatorial peak (~1.45), subtropical high dry belt near 26° (~0.45),
	// mid-latitude storm track near 50° (~1.05), polar dry (~0.45).
	itcz := 0.55 * math.Exp(-math.Pow(absLat/11.0, 2))
	subtropDry := -0.45 * math.Exp(-math.Pow((absLat-26.0)/9.0, 2))
	stormTrack := 0.25 * math.Exp(-math.Pow((absLat-50.0)/12.0, 2))
	polarDry := -0.40 * clamp((absLat-62.0)/22.0, 0, 1)
	return clamp(0.90+itcz+subtropDry+stormTrack+polarDry, 0.25, 1.75)
}

func classifyBiome(isOcean bool, elev float32, tempC, precipMm float64, isEstuarine bool) uint16 {
	if isOcean {
		if tempC < 2.0 {
			return BiomePolarMarine
		}
		if isEstuarine {
			return BiomeEstuarine
		}
		if elev > -200 {
			if tempC >= 20.0 {
				return BiomeTropicalCoastal
			}
			return BiomeTemperateCoastal
		}
		if elev < -2000 {
			return BiomeDeepOcean
		}
		return BiomeOpenOcean
	}

	// Terrestrial Whittaker-style classification.
	if tempC < -2.0 {
		return BiomeTundra
	}
	if tempC < 5.0 {
		if precipMm < 220 {
			return BiomeTundra
		}
		return BiomeBorealForest
	}
	if tempC < 20.0 {
		if precipMm < 250 {
			return BiomeDesert
		}
		if tempC >= 14.0 && precipMm >= 420 && precipMm < 820 {
			return BiomeMediterranean
		}
		if precipMm < 650 {
			return BiomeTemperateGrassland
		}
		return BiomeTemperateDeciduousForest
	}

	// Tropical (tempC >= 20°C).
	if precipMm < 350 {
		return BiomeDesert
	}
	if precipMm < 1100 {
		return BiomeSavanna
	}
	if precipMm < 2000 {
		return BiomeTropicalSeasonalForest
	}
	return BiomeTropicalRainforest
}

func deriveNaturalLandCover(isOcean bool, elev float32, tempC float64, biome uint16, flowAccum uint32) uint16 {
	if isOcean {
		if tempC < -1.5 {
			return LandCoverSeaIce
		}
		return LandCoverOpenWater
	}
	if tempC < -6.0 || elev >= 3200 {
		return LandCoverSnowIce
	}
	if elev >= 2200 {
		return LandCoverExposedRock
	}
	if flowAccum >= 120 && elev < 150 {
		return LandCoverWetland
	}
	switch biome {
	case BiomeTropicalRainforest, BiomeTropicalSeasonalForest, BiomeBorealForest, BiomeTemperateDeciduousForest:
		return LandCoverDenseForest
	case BiomeMediterranean:
		return LandCoverShrubland
	case BiomeSavanna:
		return LandCoverOpenWoodland
	case BiomeTemperateGrassland:
		return LandCoverGrassland
	case BiomeDesert:
		return LandCoverBareSoil
	case BiomeTundra:
		return LandCoverShrubland
	default:
		return LandCoverGrassland
	}
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
