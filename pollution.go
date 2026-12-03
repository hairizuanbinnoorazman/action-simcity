package main

import (
	"math"
	"sort"
)

type PollutionMetric struct {
	CityAverage       float64            `json:"cityAverage"`
	WorstHotspot      float64            `json:"worstHotspot"`
	WorstTile         int                `json:"worstTile"`
	SiteMax           float64            `json:"siteMax,omitempty"`
	SiteTile          int                `json:"siteTile"`
	AffectedResidents int                `json:"affectedResidents"`
	Sources           map[string]float64 `json:"sources"`
}

type CarbonReport struct {
	MonthlyEmissions float64            `json:"monthlyEmissions"`
	PerCapita        float64            `json:"perCapita"`
	Sources          map[string]float64 `json:"sources"`
}

type TileExposure struct {
	Air         float64  `json:"air"`
	Water       float64  `json:"water"`
	Soil        float64  `json:"soil"`
	Noise       float64  `json:"noise"`
	Causes      []string `json:"causes,omitempty"`
	RecoveryEst int      `json:"recoveryMonths,omitempty"`
	SoilRising  bool     `json:"soilRising,omitempty"`
}

type PollutionReport struct {
	Air    PollutionMetric `json:"air"`
	Water  PollutionMetric `json:"water"`
	Soil   PollutionMetric `json:"soil"`
	Noise  PollutionMetric `json:"noise"`
	Carbon CarbonReport    `json:"carbon"`
	Label  string          `json:"label"`
}

type PollutionAnalysis struct {
	Report        PollutionReport      `json:"report"`
	Tiles         map[int]TileExposure `json:"tiles"`
	homeMax       []float32            // fast internal per-tile max exposure for Step without map overhead
	sparseHomeMax map[int]float32      // sparse equivalent for >=1024 maps
	soilDep       []float64            // reused by StepPollution to avoid a 3rd radial spread pass!
	sparseSoilDep map[int]float64      // sparse equivalent for >=1024 maps
}

func (p *PollutionAnalysis) HomeMax(i int) float32 {
	if p == nil {
		return 0
	}
	if p.homeMax != nil {
		return p.homeMax[i]
	}
	if p.sparseHomeMax != nil {
		return p.sparseHomeMax[i]
	}
	return 0
}

var pollSourceNames = [...]string{
	"Power plants",
	"Industry",
	"Solar",
	"Aviation",
	"Private jets",
	"Maritime",
	"Venues",
	"Space launch",
	"Transport",
	"Expressway traffic",
	"Expressway noise",
	"Rail noise",
	"Light rail noise",
	"Local road traffic",
	"Untreated sewage",
	"Downstream sewage",
	"Persistent ground contamination",
}

const (
	srcPower = iota
	srcIndustry
	srcSolar
	srcAviation
	srcPrivateJet
	srcMaritime
	srcVenues
	srcSpace
	srcTransport
	srcHighwayAir
	srcHighwayNoise
	srcRailNoise
	srcLightRailNoise
	srcLocalRoadNoise
	srcSewage
	srcDownstreamSewage
	srcSoilPersist
	numPollSources
)

// Precomputed Euclidean distance table for offsets 0..10 (eliminates ~700k math.Sqrt calls/tick).
var sqrtLUT [11][11]float64

func init() {
	for dy := 0; dy <= 10; dy++ {
		for dx := 0; dx <= 10; dx++ {
			sqrtLUT[dy][dx] = math.Sqrt(float64(dx*dx + dy*dy))
		}
	}
}

type pollutionEmitter struct {
	air, water, soil, noise, carbon float64
	radius                          int
	sourceID                        int
}

func buildingPollution(w *World, t *Tile, active bool, factoryLoad float64) pollutionEmitter {
	if !active {
		return pollutionEmitter{}
	}
	cleanFactor := 1.0
	if w.PolicyPrograms["cleanAir"] > 0 {
		cleanFactor = math.Max(0.55, 1.0-float64(w.PolicyPrograms["cleanAir"])/450.0)
	}
	switch t.Building {
	case "power":
		return pollutionEmitter{air: 26 * cleanFactor, soil: 3.5 * cleanFactor, noise: 16, carbon: 28 * cleanFactor, radius: 7, sourceID: srcPower}
	case "factory":
		return pollutionEmitter{air: 22 * cleanFactor * float64(BuildingLevel(*t)) * factoryLoad, water: 12 * cleanFactor * float64(BuildingLevel(*t)) * factoryLoad, soil: 4.5 * cleanFactor * float64(BuildingLevel(*t)) * factoryLoad, noise: 22 * float64(BuildingLevel(*t)) * factoryLoad, carbon: 20 * cleanFactor * float64(BuildingLevel(*t)) * factoryLoad, radius: 6, sourceID: srcIndustry}
	case "solar":
		return pollutionEmitter{noise: 1, radius: 1, sourceID: srcSolar}
	case "airport":
		return pollutionEmitter{air: 28 * cleanFactor, noise: 48, carbon: 38 * cleanFactor, radius: 9, sourceID: srcAviation}
	case "cargoAirport":
		return pollutionEmitter{air: 24 * cleanFactor, noise: 42, carbon: 32 * cleanFactor, radius: 8, sourceID: srcAviation}
	case "privateJet":
		return pollutionEmitter{air: 16 * cleanFactor, noise: 34, carbon: 26 * cleanFactor, radius: 7, sourceID: srcPrivateJet}
	case "passengerPort":
		return pollutionEmitter{air: 12 * cleanFactor, water: 10 * cleanFactor, noise: 22, carbon: 16 * cleanFactor, radius: 6, sourceID: srcMaritime}
	case "cargoPort":
		return pollutionEmitter{air: 18 * cleanFactor, water: 18 * cleanFactor, soil: 2.5, noise: 26, carbon: 22 * cleanFactor, radius: 7, sourceID: srcMaritime}
	case "marina":
		return pollutionEmitter{water: 6, noise: 12, carbon: 5, radius: 4, sourceID: srcMaritime}
	case "concert":
		// Clean energy cannot reduce concert noise (acceptance criterion 7 in features/15).
		return pollutionEmitter{noise: 34, carbon: 3, radius: 6, sourceID: srcVenues}
	case "expo":
		return pollutionEmitter{noise: 16, carbon: 5, radius: 4, sourceID: srcVenues}
	case "mall":
		return pollutionEmitter{noise: 14, carbon: 6, radius: 4, sourceID: srcVenues}
	case "launchComplex":
		if w.Space == nil || (w.Space.AdoptedStage == 0 && w.Space.LaunchesTotal == 0) {
			return pollutionEmitter{air: 4 * cleanFactor, noise: 10, carbon: 4 * cleanFactor, radius: 3, sourceID: srcSpace}
		}
		return pollutionEmitter{air: 32 * cleanFactor, soil: 6.0 * cleanFactor, noise: 56, carbon: 44 * cleanFactor, radius: 10, sourceID: srcSpace}
	case "recoveryPad":
		return pollutionEmitter{air: 12 * cleanFactor, noise: 32, carbon: 14 * cleanFactor, radius: 7, sourceID: srcSpace}
	case "freightTerminal":
		return pollutionEmitter{noise: 18, carbon: 3 * cleanFactor, radius: 4, sourceID: srcTransport}
	case "busDepot":
		return pollutionEmitter{air: 8 * cleanFactor, noise: 14, carbon: 8 * cleanFactor, radius: 4, sourceID: srcTransport}
	}
	return pollutionEmitter{}
}

func spreadCombined(gridSize int, air, water, soil, noise []float64, causeMask []uint32, cx, cy, radius int, aAmt, wAmt, sAmt, nAmt float64, srcID int) {
	if radius <= 0 || radius > 10 {
		return
	}
	if aAmt <= 0 && wAmt <= 0 && sAmt <= 0 && nAmt <= 0 {
		return
	}
	rF := float64(radius)
	invR := 1.0 / float64(radius+1)
	soilR := maxInt(2, radius/2)
	soilRF := float64(soilR)
	invSoilR := 1.0 / float64(soilR+1)
	var bit uint32
	if causeMask != nil && srcID >= 0 {
		bit = 1 << uint(srcID)
	}
	yMin := maxInt(0, cy-radius)
	yMax := minInt(gridSize-1, cy+radius)
	xMin := maxInt(0, cx-radius)
	xMax := minInt(gridSize-1, cx+radius)
	for ny := yMin; ny <= yMax; ny++ {
		ady := ny - cy
		if ady < 0 {
			ady = -ady
		}
		row := ny * gridSize
		for nx := xMin; nx <= xMax; nx++ {
			adx := nx - cx
			if adx < 0 {
				adx = -adx
			}
			dist := sqrtLUT[ady][adx]
			if dist > rF {
				continue
			}
			falloff := 1.0 - dist*invR
			idx := row + nx
			touched := false
			if aAmt > 0 {
				if v := aAmt * falloff; v >= 0.25 {
					air[idx] += v
					touched = true
				}
			}
			if wAmt > 0 {
				if v := wAmt * falloff; v >= 0.25 {
					water[idx] += v
					touched = true
				}
			}
			if nAmt > 0 {
				if v := nAmt * falloff; v >= 0.25 {
					noise[idx] += v
					touched = true
				}
			}
			if sAmt > 0 && dist <= soilRF {
				if v := sAmt * (1.0 - dist*invSoilR); v >= 0.25 {
					soil[idx] += v
					touched = true
				}
			}
			if touched && bit != 0 {
				causeMask[idx] |= bit
			}
		}
	}
}

func soilDecayRate(w *World, t *Tile, activePark bool) float64 {
	decay := 1.0
	if t.Surface == "trees" || activePark {
		decay += 0.8
	}
	if w.PolicyPrograms["cleanAir"] > 0 {
		decay += float64(w.PolicyPrograms["cleanAir"]) / 200.0
	}
	return decay
}

type pollChunk struct {
	cx, cy    int
	air       [ChunkCells]float64
	water     [ChunkCells]float64
	soil      [ChunkCells]float64
	soilDep   [ChunkCells]float64
	noise     [ChunkCells]float64
	causeMask [ChunkCells]uint32
	touched   [ChunkCells]bool
}

type pollGrid struct {
	size    int
	stride  int
	chunks  map[int]*pollChunk
	lastKey int
	lastCh  *pollChunk
}

func newPollGrid(size int) *pollGrid {
	return &pollGrid{
		size:    size,
		stride:  (size + ChunkSize - 1) >> ChunkShift,
		chunks:  map[int]*pollChunk{},
		lastKey: -1,
	}
}

func (g *pollGrid) chunk(cx, cy int) *pollChunk {
	key := cy*g.stride + cx
	if key == g.lastKey {
		return g.lastCh
	}
	ch := g.chunks[key]
	if ch == nil {
		ch = &pollChunk{cx: cx, cy: cy}
		g.chunks[key] = ch
	}
	g.lastKey = key
	g.lastCh = ch
	return ch
}

func (g *pollGrid) chunkRead(cx, cy int) *pollChunk {
	key := cy*g.stride + cx
	if key == g.lastKey {
		return g.lastCh
	}
	ch := g.chunks[key]
	if ch != nil {
		g.lastKey = key
		g.lastCh = ch
	}
	return ch
}

func spreadCombinedSparse(g *pollGrid, wantAir, wantWater, wantSoil, wantNoise, trackCause bool, cx, cy, radius int, aAmt, wAmt, sAmt, nAmt float64, srcID int) {
	if radius <= 0 || radius > 10 {
		return
	}
	if aAmt <= 0 && wAmt <= 0 && sAmt <= 0 && nAmt <= 0 {
		return
	}
	rF := float64(radius)
	invR := 1.0 / float64(radius+1)
	soilR := maxInt(2, radius/2)
	soilRF := float64(soilR)
	invSoilR := 1.0 / float64(soilR+1)
	var bit uint32
	if trackCause && srcID >= 0 {
		bit = 1 << uint(srcID)
	}
	yMin := maxInt(0, cy-radius)
	yMax := minInt(g.size-1, cy+radius)
	xMin := maxInt(0, cx-radius)
	xMax := minInt(g.size-1, cx+radius)
	for ny := yMin; ny <= yMax; ny++ {
		ady := ny - cy
		if ady < 0 {
			ady = -ady
		}
		lutRow := &sqrtLUT[ady]
		chy := ny >> ChunkShift
		localRow := (ny & ChunkMask) << ChunkShift
		for nx := xMin; nx <= xMax; nx++ {
			adx := nx - cx
			if adx < 0 {
				adx = -adx
			}
			dist := lutRow[adx]
			if dist > rF {
				continue
			}
			falloff := 1.0 - dist*invR
			ch := g.chunk(nx>>ChunkShift, chy)
			local := localRow | (nx & ChunkMask)
			hit := false
			if wantAir && aAmt > 0 {
				if v := aAmt * falloff; v >= 0.25 {
					ch.air[local] += v
					hit = true
				}
			}
			if wantWater && wAmt > 0 {
				if v := wAmt * falloff; v >= 0.25 {
					ch.water[local] += v
					hit = true
				}
			}
			if wantNoise && nAmt > 0 {
				if v := nAmt * falloff; v >= 0.25 {
					ch.noise[local] += v
					hit = true
				}
			}
			if wantSoil && sAmt > 0 && dist <= soilRF {
				if v := sAmt * (1.0 - dist*invSoilR); v >= 0.25 {
					ch.soilDep[local] += v
					hit = true
				}
			}
			if hit {
				ch.touched[local] = true
				if bit != 0 {
					ch.causeMask[local] |= bit
				}
			}
		}
	}
}

func analyzePollutionSparse(w *World, a *Analysis, includeTileMap bool) *PollutionAnalysis {
	factories := a.Factories
	if factories == nil {
		factories = AnalyzeFactories(w, a)
	}
	grid := newPollGrid(w.Size)
	hasZones := false
	w.ForEachActiveTile(func(_ int, t *Tile) {
		if t.Zone != "" {
			hasZones = true
		}
	})
	trackCause := includeTileMap || hasZones
	airSources := map[string]float64{}
	waterSources := map[string]float64{}
	soilSources := map[string]float64{}
	noiseSources := map[string]float64{}
	carbonSources := map[string]float64{}
	persistentSoilTotal := 0.0
	w.ForEachActiveTile(func(i int, t *Tile) {
		x, y := i%w.Size, i/w.Size
		if t.Building != "" || t.Zone != "" || t.SoilPollution > 0 {
			ch := grid.chunk(x>>ChunkShift, y>>ChunkShift)
			local := ((y & ChunkMask) << ChunkShift) | (x & ChunkMask)
			ch.touched[local] = true
			if t.SoilPollution > 0 {
				ch.soil[local] = t.SoilPollution
				persistentSoilTotal += t.SoilPollution
				if trackCause {
					ch.causeMask[local] |= 1 << uint(srcSoilPersist)
				}
			}
		}
		if t.Road == "highway" {
			spreadCombinedSparse(grid, true, false, false, true, trackCause, x, y, 4, 4.5, 0, 0, 14, srcHighwayNoise)
			airSources["Expressway traffic"] += 4.5
			noiseSources["Expressway noise"] += 14
			carbonSources["Road traffic"] += 3.5
		} else if IsRoad(t.Road) && a.Population > 0 {
			ch := grid.chunk(x>>ChunkShift, y>>ChunkShift)
			local := ((y & ChunkMask) << ChunkShift) | (x & ChunkMask)
			ch.noise[local] += 2.0
			ch.touched[local] = true
			if trackCause {
				ch.causeMask[local] |= 1 << uint(srcLocalRoadNoise)
			}
		}
		if t.Track == "rail" {
			spreadCombinedSparse(grid, false, false, false, true, trackCause, x, y, 3, 0, 0, 0, 10, srcRailNoise)
			noiseSources["Rail noise"] += 5
		} else if t.Track == "lrt" || t.Track == "tram" {
			spreadCombinedSparse(grid, false, false, false, true, trackCause, x, y, 2, 0, 0, 0, 5, srcLightRailNoise)
			noiseSources["Light rail noise"] += 2.5
		}
		if t.Building == "" {
			return
		}
		st := a.Status[i]
		active := st != nil && st.Active
		e := buildingPollution(w, t, active, factories[i].EmissionFactor)
		if e.radius > 0 {
			label := pollSourceNames[e.sourceID]
			noiseBoost := e.noise
			if t.Building == "concert" && hasEventOnTile(w, i, w.Month+1) {
				noiseBoost += 22
			}
			spreadCombinedSparse(grid, true, true, true, true, trackCause, x, y, e.radius, e.air, e.water, e.soil, noiseBoost, e.sourceID)
			if e.air > 0 {
				airSources[label] += e.air
			}
			if e.water > 0 {
				waterSources[label] += e.water
			}
			if e.soil > 0 {
				soilSources[label] += e.soil
			}
			if noiseBoost > 0 {
				noiseSources[label] += noiseBoost
			}
			if e.carbon > 0 {
				carbonSources[label] += e.carbon
			}
		}
		if st != nil && st.SewageDemand > st.SewageTreated+0.05 {
			untreated := st.SewageDemand - st.SewageTreated
			amt := math.Min(45, untreated*14)
			spreadCombinedSparse(grid, false, true, false, false, trackCause, x, y, 5, 0, amt, 0, 0, srcSewage)
			for dy := 2; dy <= 10 && y+dy < w.Size; dy += 2 {
				downstream := amt * (1.0 - float64(dy)/12.0) * 0.65
				if downstream > 0.5 {
					spreadCombinedSparse(grid, false, true, false, false, trackCause, x, y+dy, 2, 0, downstream, 0, 0, srcDownstreamSewage)
				}
			}
			waterSources["Untreated sewage"] += amt
		}
	})
	for _, ch := range grid.chunks {
		for local := 0; local < ChunkCells; local++ {
			if dep := ch.soilDep[local]; dep > 0 {
				ch.soil[local] += dep
			}
		}
	}
	if len(soilSources) == 0 && persistentSoilTotal > 0.1 {
		soilSources["Persistent ground contamination"] = round1(persistentSoilTotal)
	}
	if w.Last.Transport != nil && w.Last.Transport.Car > 0 {
		carbonSources["Car commutes"] += float64(w.Last.Transport.Car) * 0.45
	}
	w.ForEachActiveTile(func(i int, t *Tile) {
		isActivePark := t.Building == "park" && a.Status[i] != nil && a.Status[i].Active
		if !isActivePark && t.Surface != "trees" {
			return
		}
		x, y := i%w.Size, i/w.Size
		buff := 2.5
		if isActivePark {
			buff = 4.0
		}
		yMin, yMax := maxInt(0, y-2), minInt(w.Size-1, y+2)
		xMin, xMax := maxInt(0, x-2), minInt(w.Size-1, x+2)
		for ny := yMin; ny <= yMax; ny++ {
			chy := ny >> ChunkShift
			localRow := (ny & ChunkMask) << ChunkShift
			for nx := xMin; nx <= xMax; nx++ {
				ch := grid.chunkRead(nx>>ChunkShift, chy)
				if ch == nil {
					continue
				}
				local := localRow | (nx & ChunkMask)
				if ch.air[local] > 0 {
					ch.air[local] = math.Max(0, ch.air[local]-buff*0.55)
				}
				if ch.noise[local] > 0 {
					ch.noise[local] = math.Max(0, ch.noise[local]-buff*0.4)
				}
			}
		}
	})
	out := &PollutionAnalysis{
		Report: PollutionReport{
			Air:    PollutionMetric{WorstTile: -1, SiteTile: -1, Sources: roundSourceMap(airSources)},
			Water:  PollutionMetric{WorstTile: -1, SiteTile: -1, Sources: roundSourceMap(waterSources)},
			Soil:   PollutionMetric{WorstTile: -1, SiteTile: -1, Sources: roundSourceMap(soilSources)},
			Noise:  PollutionMetric{WorstTile: -1, SiteTile: -1, Sources: roundSourceMap(noiseSources)},
			Carbon: CarbonReport{Sources: roundSourceMap(carbonSources)},
			Label:  "Live modeled exposure (abstract index 0–100; carbon separate)",
		},
		sparseHomeMax: map[int]float32{},
		sparseSoilDep: map[int]float64{},
	}
	if includeTileMap || hasZones {
		out.Tiles = make(map[int]TileExposure, minInt(len(grid.chunks)*128, 512))
	}
	totalCarbon := 0.0
	for _, v := range carbonSources {
		totalCarbon += v
	}
	out.Report.Carbon.MonthlyEmissions = math.Round(totalCarbon*10) / 10
	if a.Population > 0 {
		out.Report.Carbon.PerCapita = math.Round(totalCarbon/float64(a.Population)*100) / 100
	}
	popWeight := 0.0
	airSum, waterSum, soilSum, noiseSum := 0.0, 0.0, 0.0, 0.0
	activeCount := 0.0
	activeAir, activeWater, activeSoil, activeNoise := 0.0, 0.0, 0.0, 0.0
	fallbackAir := PollutionMetric{WorstTile: -1}
	fallbackWater := PollutionMetric{WorstTile: -1}
	fallbackSoil := PollutionMetric{WorstTile: -1}
	fallbackNoise := PollutionMetric{WorstTile: -1}
	maskCache := map[uint32][]string{}
	keys := make([]int, 0, len(grid.chunks))
	for k := range grid.chunks {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	stride := grid.stride
	size := w.Size
	for start := 0; start < len(keys); {
		cy := keys[start] / stride
		end := start + 1
		for end < len(keys) && keys[end]/stride == cy {
			end++
		}
		baseY := cy << ChunkShift
		for ly := 0; ly < ChunkSize; ly++ {
			gy := baseY + ly
			if gy >= size {
				break
			}
			globalRow := gy * size
			localRow := ly << ChunkShift
			for kIdx := start; kIdx < end; kIdx++ {
				ch := grid.chunks[keys[kIdx]]
				baseX := ch.cx << ChunkShift
				maxLX := ChunkSize
				if baseX+maxLX > size {
					maxLX = size - baseX
				}
				wCh := w.chunks[keys[kIdx]]
				for lx := 0; lx < maxLX; lx++ {
					local := localRow | lx
					if !ch.touched[local] {
						continue
					}
					i := globalRow + baseX + lx
					if dep := ch.soilDep[local]; dep > 0 {
						out.sparseSoilDep[i] = dep
					}
					var t Tile
					if wCh != nil {
						t = wCh.Tiles[local]
					} else {
						t = defaultTile(size, baseX+lx, gy)
					}
					aV := clamp100(ch.air[local])
					wV := clamp100(ch.water[local])
					sV := clamp100(ch.soil[local])
					nV := clamp100(ch.noise[local])
					maxV := math.Max(math.Max(aV, wV), math.Max(sV, nV))
					if t.Building == "home" {
						out.sparseHomeMax[i] = float32(maxV)
					}
					if t.Building != "" || t.SoilPollution >= 1 {
						if aV > out.Report.Air.SiteMax {
							out.Report.Air.SiteMax = round1(aV)
							out.Report.Air.SiteTile = i
						}
						if wV > out.Report.Water.SiteMax {
							out.Report.Water.SiteMax = round1(wV)
							out.Report.Water.SiteTile = i
						}
						if sV > out.Report.Soil.SiteMax {
							out.Report.Soil.SiteMax = round1(sV)
							out.Report.Soil.SiteTile = i
						}
						if nV > out.Report.Noise.SiteMax {
							out.Report.Noise.SiteMax = round1(nV)
							out.Report.Noise.SiteTile = i
						}
					}
					if (includeTileMap && (maxV >= 5 || (t.Building != "" && maxV >= 1) || t.SoilPollution >= 1)) || t.Zone != "" {
						rec := 0
						rising := false
						if t.SoilPollution > 0.1 {
							activePark := t.Building == "park" && a.Status[i] != nil && a.Status[i].Active
							netDeposit := ch.soilDep[local]*0.45 - soilDecayRate(w, &t, activePark)
							if netDeposit >= -0.05 {
								rising = true
							} else {
								rec = int(math.Ceil(t.SoilPollution / (-netDeposit)))
							}
						}
						mask := ch.causeMask[local]
						cList, ok := maskCache[mask]
						if !ok {
							cList = decodeCauseMask(mask, 3)
							maskCache[mask] = cList
						}
						out.Tiles[i] = TileExposure{
							Air:         round1(aV),
							Water:       round1(wV),
							Soil:        round1(sV),
							Noise:       round1(nV),
							Causes:      cList,
							RecoveryEst: rec,
							SoilRising:  rising,
						}
					}
					if t.Building == "home" && t.Pop > 0 {
						p := float64(t.Pop)
						popWeight += p
						airSum += aV * p
						waterSum += wV * p
						soilSum += sV * p
						noiseSum += nV * p
						updateHotspot(&out.Report.Air, aV, i, t.Pop, 30)
						updateHotspot(&out.Report.Water, wV, i, t.Pop, 25)
						updateHotspot(&out.Report.Soil, sV, i, t.Pop, 20)
						updateHotspot(&out.Report.Noise, nV, i, t.Pop, 35)
					} else if t.Building != "" {
						activeCount++
						activeAir += aV
						activeWater += wV
						activeSoil += sV
						activeNoise += nV
						updateHotspot(&fallbackAir, aV, i, 0, 30)
						updateHotspot(&fallbackWater, wV, i, 0, 25)
						updateHotspot(&fallbackSoil, sV, i, 0, 20)
						updateHotspot(&fallbackNoise, nV, i, 0, 35)
					}
				}
			}
		}
		start = end
	}
	if popWeight > 0 {
		out.Report.Air.CityAverage = round1(airSum / popWeight)
		out.Report.Water.CityAverage = round1(waterSum / popWeight)
		out.Report.Soil.CityAverage = round1(soilSum / popWeight)
		out.Report.Noise.CityAverage = round1(noiseSum / popWeight)
	} else if activeCount > 0 {
		out.Report.Air.CityAverage = round1(activeAir / activeCount)
		out.Report.Water.CityAverage = round1(activeWater / activeCount)
		out.Report.Soil.CityAverage = round1(activeSoil / activeCount)
		out.Report.Noise.CityAverage = round1(activeNoise / activeCount)
		out.Report.Air.WorstHotspot, out.Report.Air.WorstTile = fallbackAir.WorstHotspot, fallbackAir.WorstTile
		out.Report.Water.WorstHotspot, out.Report.Water.WorstTile = fallbackWater.WorstHotspot, fallbackWater.WorstTile
		out.Report.Soil.WorstHotspot, out.Report.Soil.WorstTile = fallbackSoil.WorstHotspot, fallbackSoil.WorstTile
		out.Report.Noise.WorstHotspot, out.Report.Noise.WorstTile = fallbackNoise.WorstHotspot, fallbackNoise.WorstTile
	}
	return out
}

func AnalyzePollution(w *World, a *Analysis, includeTileMap bool) *PollutionAnalysis {
	if w.IsSparse() {
		return analyzePollutionSparse(w, a, includeTileMap)
	}
	factories := a.Factories
	if factories == nil {
		factories = AnalyzeFactories(w, a)
	}
	air := make([]float64, w.CellCount())
	water := make([]float64, w.CellCount())
	soil := make([]float64, w.CellCount())
	soilDep := make([]float64, w.CellCount())
	noise := make([]float64, w.CellCount())
	hasZones := false
	for _, t := range w.Tiles {
		if t.Zone != "" {
			hasZones = true
			break
		}
	}
	var causeMask []uint32
	if includeTileMap || hasZones {
		causeMask = make([]uint32, w.CellCount())
	}

	airSources := map[string]float64{}
	waterSources := map[string]float64{}
	soilSources := map[string]float64{}
	noiseSources := map[string]float64{}
	carbonSources := map[string]float64{}

	// Existing persistent soil contamination on tiles.
	persistentSoilTotal := 0.0
	for i := range w.Tiles {
		sp := w.Tiles[i].SoilPollution
		if sp > 0 {
			soil[i] = sp
			persistentSoilTotal += sp
			if causeMask != nil {
				causeMask[i] |= 1 << uint(srcSoilPersist)
			}
		}
	}

	// Active building emitters & road/rail noise/air.
	for i := range w.Tiles {
		t := &w.Tiles[i]
		x, y := i%w.Size, i/w.Size
		if t.Road == "highway" {
			spreadCombined(w.Size, air, nil, nil, noise, causeMask, x, y, 4, 4.5, 0, 0, 14, srcHighwayNoise)
			airSources["Expressway traffic"] += 4.5
			noiseSources["Expressway noise"] += 14
			carbonSources["Road traffic"] += 3.5
		} else if IsRoad(t.Road) && a.Population > 0 {
			noise[i] += 2.0
			if causeMask != nil {
				causeMask[i] |= 1 << uint(srcLocalRoadNoise)
			}
		}
		if t.Track == "rail" {
			spreadCombined(w.Size, nil, nil, nil, noise, causeMask, x, y, 3, 0, 0, 0, 10, srcRailNoise)
			noiseSources["Rail noise"] += 5
		} else if t.Track == "lrt" || t.Track == "tram" {
			spreadCombined(w.Size, nil, nil, nil, noise, causeMask, x, y, 2, 0, 0, 0, 5, srcLightRailNoise)
			noiseSources["Light rail noise"] += 2.5
		}

		if t.Building == "" {
			continue
		}
		st := a.Status[i]
		active := st != nil && st.Active
		e := buildingPollution(w, t, active, factories[i].EmissionFactor)
		if e.radius > 0 {
			label := pollSourceNames[e.sourceID]
			noiseBoost := e.noise
			if t.Building == "concert" && hasEventOnTile(w, i, w.Month+1) {
				noiseBoost += 22
			}
			spreadCombined(w.Size, air, water, soilDep, noise, causeMask, x, y, e.radius, e.air, e.water, e.soil, noiseBoost, e.sourceID)
			if e.air > 0 {
				airSources[label] += e.air
			}
			if e.water > 0 {
				waterSources[label] += e.water
			}
			if e.soil > 0 {
				soilSources[label] += e.soil
			}
			if noiseBoost > 0 {
				noiseSources[label] += noiseBoost
			}
			if e.carbon > 0 {
				carbonSources[label] += e.carbon
			}
		}
		if st != nil && st.SewageDemand > st.SewageTreated+0.05 {
			untreated := st.SewageDemand - st.SewageTreated
			amt := math.Min(45, untreated*14)
			spreadCombined(w.Size, nil, water, nil, nil, causeMask, x, y, 5, 0, amt, 0, 0, srcSewage)
			for dy := 2; dy <= 10 && y+dy < w.Size; dy += 2 {
				downstream := amt * (1.0 - float64(dy)/12.0) * 0.65
				if downstream > 0.5 {
					spreadCombined(w.Size, nil, water, nil, nil, causeMask, x, y+dy, 2, 0, downstream, 0, 0, srcDownstreamSewage)
				}
			}
			waterSources["Untreated sewage"] += amt
		}
	}

	// Merge live soil deposit with persistent ground contamination.
	for i := 0; i < w.CellCount(); i++ {
		if soilDep[i] > 0 {
			soil[i] += soilDep[i]
		}
	}
	if len(soilSources) == 0 && persistentSoilTotal > 0.1 {
		soilSources["Persistent ground contamination"] = round1(persistentSoilTotal)
	}

	if w.Last.Transport != nil && w.Last.Transport.Car > 0 {
		carbonSources["Car commutes"] += float64(w.Last.Transport.Car) * 0.45
	}

	// Only active parks and planted woodland provide modest local air/noise buffering.
	for i := range w.Tiles {
		t := &w.Tiles[i]
		isActivePark := t.Building == "park" && a.Status[i] != nil && a.Status[i].Active
		if !isActivePark && t.Surface != "trees" {
			continue
		}
		x, y := i%w.Size, i/w.Size
		buff := 2.5
		if isActivePark {
			buff = 4.0
		}
		yMin := maxInt(0, y-2)
		yMax := minInt(w.Size-1, y+2)
		xMin := maxInt(0, x-2)
		xMax := minInt(w.Size-1, x+2)
		for ny := yMin; ny <= yMax; ny++ {
			row := ny * w.Size
			for nx := xMin; nx <= xMax; nx++ {
				idx := row + nx
				if air[idx] > 0 {
					air[idx] = math.Max(0, air[idx]-buff*0.55)
				}
				if noise[idx] > 0 {
					noise[idx] = math.Max(0, noise[idx]-buff*0.4)
				}
			}
		}
	}

	out := &PollutionAnalysis{
		Report: PollutionReport{
			Air:    PollutionMetric{WorstTile: -1, SiteTile: -1, Sources: roundSourceMap(airSources)},
			Water:  PollutionMetric{WorstTile: -1, SiteTile: -1, Sources: roundSourceMap(waterSources)},
			Soil:   PollutionMetric{WorstTile: -1, SiteTile: -1, Sources: roundSourceMap(soilSources)},
			Noise:  PollutionMetric{WorstTile: -1, SiteTile: -1, Sources: roundSourceMap(noiseSources)},
			Carbon: CarbonReport{Sources: roundSourceMap(carbonSources)},
			Label:  "Live modeled exposure (abstract index 0–100; carbon separate)",
		},
	}
	if includeTileMap || hasZones {
		out.Tiles = make(map[int]TileExposure, 512)
	}
	// Always retain internal homeMax and soilDep so StepWithAnalysis can reuse
	// a published full-snapshot Analysis without changing pollution outcomes.
	out.homeMax = make([]float32, w.CellCount())
	out.soilDep = soilDep

	totalCarbon := 0.0
	for _, v := range carbonSources {
		totalCarbon += v
	}
	out.Report.Carbon.MonthlyEmissions = math.Round(totalCarbon*10) / 10
	if a.Population > 0 {
		out.Report.Carbon.PerCapita = math.Round(totalCarbon/float64(a.Population)*100) / 100
	}

	popWeight := 0.0
	airSum, waterSum, soilSum, noiseSum := 0.0, 0.0, 0.0, 0.0
	activeCount := 0.0
	activeAir, activeWater, activeSoil, activeNoise := 0.0, 0.0, 0.0, 0.0
	// Fallback hotspots for uninhabited cities so avg > 0 NEVER pairs with max 0.0!
	fallbackAir := PollutionMetric{WorstTile: -1}
	fallbackWater := PollutionMetric{WorstTile: -1}
	fallbackSoil := PollutionMetric{WorstTile: -1}
	fallbackNoise := PollutionMetric{WorstTile: -1}

	maskCache := map[uint32][]string{}
	for i := range w.Tiles {
		t := &w.Tiles[i]
		aV := clamp100(air[i])
		wV := clamp100(water[i])
		sV := clamp100(soil[i])
		nV := clamp100(noise[i])
		maxV := math.Max(math.Max(aV, wV), math.Max(sV, nV))

		if out.homeMax != nil && t.Building == "home" {
			out.homeMax[i] = float32(maxV)
		}

		// Track overall worst developed/contaminated site across the whole map so non-residential hotspots aren't hidden!
		if t.Building != "" || t.SoilPollution >= 1 {
			if aV > out.Report.Air.SiteMax {
				out.Report.Air.SiteMax = round1(aV)
				out.Report.Air.SiteTile = i
			}
			if wV > out.Report.Water.SiteMax {
				out.Report.Water.SiteMax = round1(wV)
				out.Report.Water.SiteTile = i
			}
			if sV > out.Report.Soil.SiteMax {
				out.Report.Soil.SiteMax = round1(sV)
				out.Report.Soil.SiteTile = i
			}
			if nV > out.Report.Noise.SiteMax {
				out.Report.Noise.SiteMax = round1(nV)
				out.Report.Noise.SiteTile = i
			}
		}

		// Store tile exposure for buildings (>= 1) or visible overlay tiles (>= 5).
		if (includeTileMap && (maxV >= 5 || (t.Building != "" && maxV >= 1) || t.SoilPollution >= 1)) || t.Zone != "" {
			rec := 0
			rising := false
			if t.SoilPollution > 0.1 {
				activePark := t.Building == "park" && a.Status[i] != nil && a.Status[i].Active
				netDeposit := soilDep[i]*0.45 - soilDecayRate(w, t, activePark)
				if netDeposit >= -0.05 {
					rising = true
				} else {
					rec = int(math.Ceil(t.SoilPollution / (-netDeposit)))
				}
			}
			mask := causeMask[i]
			cList, ok := maskCache[mask]
			if !ok {
				cList = decodeCauseMask(mask, 3)
				maskCache[mask] = cList
			}
			out.Tiles[i] = TileExposure{
				Air:         round1(aV),
				Water:       round1(wV),
				Soil:        round1(sV),
				Noise:       round1(nV),
				Causes:      cList,
				RecoveryEst: rec,
				SoilRising:  rising,
			}
		}

		if t.Building == "home" && t.Pop > 0 {
			p := float64(t.Pop)
			popWeight += p
			airSum += aV * p
			waterSum += wV * p
			soilSum += sV * p
			noiseSum += nV * p
			updateHotspot(&out.Report.Air, aV, i, t.Pop, 30)
			updateHotspot(&out.Report.Water, wV, i, t.Pop, 25)
			updateHotspot(&out.Report.Soil, sV, i, t.Pop, 20)
			updateHotspot(&out.Report.Noise, nV, i, t.Pop, 35)
		} else if t.Building != "" {
			activeCount++
			activeAir += aV
			activeWater += wV
			activeSoil += sV
			activeNoise += nV
			updateHotspot(&fallbackAir, aV, i, 0, 30)
			updateHotspot(&fallbackWater, wV, i, 0, 25)
			updateHotspot(&fallbackSoil, sV, i, 0, 20)
			updateHotspot(&fallbackNoise, nV, i, 0, 35)
		}
	}

	if popWeight > 0 {
		out.Report.Air.CityAverage = round1(airSum / popWeight)
		out.Report.Water.CityAverage = round1(waterSum / popWeight)
		out.Report.Soil.CityAverage = round1(soilSum / popWeight)
		out.Report.Noise.CityAverage = round1(noiseSum / popWeight)
	} else if activeCount > 0 {
		out.Report.Air.CityAverage = round1(activeAir / activeCount)
		out.Report.Water.CityAverage = round1(activeWater / activeCount)
		out.Report.Soil.CityAverage = round1(activeSoil / activeCount)
		out.Report.Noise.CityAverage = round1(activeNoise / activeCount)
		out.Report.Air.WorstHotspot, out.Report.Air.WorstTile = fallbackAir.WorstHotspot, fallbackAir.WorstTile
		out.Report.Water.WorstHotspot, out.Report.Water.WorstTile = fallbackWater.WorstHotspot, fallbackWater.WorstTile
		out.Report.Soil.WorstHotspot, out.Report.Soil.WorstTile = fallbackSoil.WorstHotspot, fallbackSoil.WorstTile
		out.Report.Noise.WorstHotspot, out.Report.Noise.WorstTile = fallbackNoise.WorstHotspot, fallbackNoise.WorstTile
	}

	return out
}

// StepPollution persists gradual soil accumulation and remediation, reusing soilDep from AnalyzePollution.
func StepPollution(w *World, a *Analysis, currentTransport *TransportReport) *PollutionReport {
	if a.Pollution == nil {
		a.Pollution = AnalyzePollution(w, a, false)
	}
	factories := a.Factories
	if factories == nil {
		factories = AnalyzeFactories(w, a)
	}
	if w.IsSparse() {
		sdep := a.Pollution.sparseSoilDep
		if sdep == nil {
			grid := newPollGrid(w.Size)
			w.ForEachActiveTile(func(i int, t *Tile) {
				if t.Building == "" {
					return
				}
				st := a.Status[i]
				if st == nil || !st.Active {
					return
				}
				e := buildingPollution(w, t, true, factories[i].EmissionFactor)
				if e.soil > 0 {
					x, y := i%w.Size, i/w.Size
					spreadCombinedSparse(grid, false, false, true, false, false, x, y, e.radius, 0, 0, e.soil, 0, -1)
				}
			})
			sdep = map[int]float64{}
			for _, ch := range grid.chunks {
				baseX, baseY := ch.cx<<ChunkShift, ch.cy<<ChunkShift
				for local := 0; local < ChunkCells; local++ {
					if v := ch.soilDep[local]; v > 0 {
						gx := baseX + (local & ChunkMask)
						gy := baseY + (local >> ChunkShift)
						if gx < w.Size && gy < w.Size {
							sdep[gy*w.Size+gx] = v
						}
					}
				}
			}
		}
		dirty := map[int]struct{}{}
		for i, v := range sdep {
			if v > 0 {
				dirty[i] = struct{}{}
			}
		}
		w.ForEachActiveTile(func(i int, t *Tile) {
			if t.SoilPollution > 0 {
				dirty[i] = struct{}{}
			}
		})
		for i := range dirty {
			t := w.MutTile(i)
			dep := sdep[i] * 0.45
			if dep > 0 || t.SoilPollution > 0 {
				activePark := t.Building == "park" && a.Status[i] != nil && a.Status[i].Active
				decay := soilDecayRate(w, t, activePark)
				net := dep - decay*0.6
				if dep == 0 {
					net = -decay
				}
				t.SoilPollution = clamp100(math.Round((t.SoilPollution+net)*10) / 10)
			}
		}
	} else {
		deposit := a.Pollution.soilDep
		if deposit == nil {
			deposit = make([]float64, w.CellCount())
			for i := range w.Tiles {
				t := &w.Tiles[i]
				if t.Building == "" {
					continue
				}
				st := a.Status[i]
				if st == nil || !st.Active {
					continue
				}
				e := buildingPollution(w, t, true, factories[i].EmissionFactor)
				if e.soil > 0 {
					x, y := i%w.Size, i/w.Size
					spreadCombined(w.Size, nil, nil, deposit, nil, nil, x, y, e.radius, 0, 0, e.soil, 0, -1)
				}
			}
		}
		for i := range w.Tiles {
			t := &w.Tiles[i]
			dep := deposit[i] * 0.45
			if dep > 0 || t.SoilPollution > 0 {
				activePark := t.Building == "park" && a.Status[i] != nil && a.Status[i].Active
				decay := soilDecayRate(w, t, activePark)
				net := dep - decay*0.6
				if dep == 0 {
					net = -decay
				}
				t.SoilPollution = clamp100(math.Round((t.SoilPollution+net)*10) / 10)
			}
		}
	}
	rep := a.Pollution.Report
	// Clone Carbon.Sources before updating car carbon so a published Analysis stays immutable.
	if currentTransport != nil {
		sources := make(map[string]float64, len(rep.Carbon.Sources)+1)
		for k, v := range rep.Carbon.Sources {
			sources[k] = v
		}
		rep.Carbon.Sources = sources
		prevCar := rep.Carbon.Sources["Car commutes"]
		newCar := round1(float64(currentTransport.Car) * 0.45)
		if newCar > 0 {
			rep.Carbon.Sources["Car commutes"] = newCar
		} else {
			delete(rep.Carbon.Sources, "Car commutes")
		}
		rep.Carbon.MonthlyEmissions = math.Max(0, round1(rep.Carbon.MonthlyEmissions-prevCar+newCar))
		if w.Population > 0 {
			rep.Carbon.PerCapita = math.Round(rep.Carbon.MonthlyEmissions/float64(w.Population)*100) / 100
		}
	}
	rep.Label = "Last-month observed exposure (abstract index 0–100; carbon separate)"
	return &rep
}

func updateHotspot(m *PollutionMetric, value float64, tile int, pop int, threshold float64) {
	if value > m.WorstHotspot {
		m.WorstHotspot = round1(value)
		m.WorstTile = tile
	}
	if value >= threshold {
		m.AffectedResidents += pop
	}
}

func decodeCauseMask(mask uint32, limit int) []string {
	if mask == 0 {
		return nil
	}
	out := make([]string, 0, limit)
	for id := 0; id < numPollSources && len(out) < limit; id++ {
		if mask&(1<<uint(id)) != 0 {
			out = append(out, pollSourceNames[id])
		}
	}
	return out
}

func roundSourceMap(m map[string]float64) map[string]float64 {
	out := map[string]float64{}
	for k, v := range m {
		if v > 0.05 {
			out[k] = round1(v)
		}
	}
	return out
}

func clamp100(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}
