package main

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
)

const DefaultMapSize = 128
const Size = DefaultMapSize
const Count = Size * Size

// Key preserves the browser save format's null empty layers.
type Key string

func (k Key) MarshalJSON() ([]byte, error) {
	if k == "" {
		return []byte("null"), nil
	}
	return json.Marshal(string(k))
}
func (k *Key) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*k = ""
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	*k = Key(s)
	return nil
}

type Tile struct {
	Zone          Key     `json:"zone,omitempty"`
	Density       int     `json:"density,omitempty"`
	Level         int     `json:"level,omitempty"`
	ZoneBuild     int     `json:"zoneBuild,omitempty"`
	ZoneTarget    int     `json:"zoneTarget,omitempty"`
	ZoneStress    int     `json:"zoneStress,omitempty"`
	ZoneAge       int     `json:"zoneAge,omitempty"`
	ZoneHold      string  `json:"zoneHold,omitempty"`
	ZoneChecked   int     `json:"zoneChecked,omitempty"`
	Abandoned     bool    `json:"abandoned,omitempty"`
	CargoGoods    float64 `json:"cargoGoods,omitempty"`
	Terrain       string  `json:"terrain"`
	Road          Key     `json:"road"`
	Track         Key     `json:"track"`
	Building      Key     `json:"building"`
	Pop           int     `json:"pop"`
	U             uint8   `json:"u,omitempty"`
	Energy        float64 `json:"energy,omitempty"`
	StoredWater   float64 `json:"storedWater,omitempty"`
	Education     float64 `json:"education,omitempty"`
	Fire          int     `json:"fire,omitempty"`
	Elevation     int     `json:"elevation,omitempty"`
	Surface       Key     `json:"surface,omitempty"`
	PartOf        int     `json:"partOf,omitempty"`
	SoilPollution float64 `json:"soilPollution,omitempty"`
}
type LineConfig struct {
	Fleet int `json:"fleet"`
	Fare  int `json:"fare"`
}
type Shipment struct {
	ID       int     `json:"id"`
	To       string  `json:"to"`
	Resource string  `json:"resource"`
	Amount   float64 `json:"amount"`
	Status   string  `json:"status"`
	Arrival  int     `json:"arrival"`
}
type History struct {
	Month      int     `json:"month"`
	Population int     `json:"population"`
	Money      float64 `json:"money"`
	Food       float64 `json:"food"`
	Goods      float64 `json:"goods"`
	Resentment float64 `json:"resentment,omitempty"`
	Pollution  float64 `json:"pollution,omitempty"`
	Tourists   int     `json:"tourists,omitempty"`
}
type Last struct {
	Research         *ResearchReport    `json:"researchActivity,omitempty"`
	FoodLogistics    *FoodReport        `json:"foodLogistics,omitempty"`
	Immigration      *ImmigrationReport `json:"immigration,omitempty"`
	Traffic          *TrafficReport     `json:"traffic,omitempty"`
	Zones            *ZoneReport        `json:"zones,omitempty"`
	Goods            *GoodsReport       `json:"goodsLogistics,omitempty"`
	Freight          *FreightReport     `json:"freight,omitempty"`
	Migration        *MigrationReport   `json:"populationChange,omitempty"`
	Income           float64            `json:"income"`
	Expense          float64            `json:"expense"`
	FoodDelta        float64            `json:"foodDelta"`
	GoodsDelta       float64            `json:"goodsDelta"`
	FoodProduction   float64            `json:"foodProduction,omitempty"`
	FoodConsumption  float64            `json:"foodConsumption,omitempty"`
	GoodsProduction  float64            `json:"goodsProduction,omitempty"`
	GoodsConsumption float64            `json:"goodsConsumption,omitempty"`
	Transport        *TransportReport   `json:"transport,omitempty"`
	Civic            *CivicReport       `json:"civic,omitempty"`
	Utilities        *UtilityReport     `json:"utilities,omitempty"`
	Pollution        *PollutionReport   `json:"pollution,omitempty"`
	Labor            *LaborReport       `json:"labor,omitempty"`
	Tourism          *TourismReport     `json:"tourism,omitempty"`
	Maritime         *MaritimeReport    `json:"maritime,omitempty"`
	Aviation         *AviationReport    `json:"aviation,omitempty"`
	Space            *SpaceReport       `json:"space,omitempty"`
}
type World struct {
	ZoneBlockers         map[int]ZoneUtilityBlocker `json:"zoneBlockers,omitempty"`
	FoodStocks           []GoodsStock               `json:"foodStocks,omitempty"`
	Immigration          *ImmigrationState          `json:"immigration,omitempty"`
	Traffic              *TrafficState              `json:"traffic,omitempty"`
	ZoneCursor           int                        `json:"zoneCursor,omitempty"`
	GoodsImports         []GoodsImport              `json:"goodsImports,omitempty"`
	NextGoodsImportID    int                        `json:"nextGoodsImportId,omitempty"`
	GoodsStocks          []GoodsStock               `json:"goodsStocks,omitempty"`
	Freight              *FreightState              `json:"freight,omitempty"`
	Version              int                        `json:"version"`
	UtilityVersion       int                        `json:"utilityVersion"`
	Size                 int                        `json:"size"`
	Tiles                []Tile                     `json:"tiles,omitempty"`
	SparseTiles          map[int]Tile               `json:"sparseTiles,omitempty"`
	chunks               map[int]*TileChunk
	chunkRows            []chunkRow
	chunkRowsDirty       bool
	Money                float64               `json:"money"`
	Month                int                   `json:"month"`
	Food                 float64               `json:"food"`
	Goods                float64               `json:"goods"`
	Population           int                   `json:"population"`
	Research             float64               `json:"research"`
	Tech                 bool                  `json:"tech"`
	Funding              int                   `json:"funding"`
	Tax                  int                   `json:"tax"`
	CivicBudget          map[string]int        `json:"civicBudget"`
	Incidents            []Incident            `json:"incidents"`
	TransitConfig        map[string]LineConfig `json:"transitConfig"`
	LineOrders           map[string][]int      `json:"lineOrders,omitempty"`
	Shipments            []Shipment            `json:"shipments"`
	Neighbors            map[string]float64    `json:"neighbors"`
	History              []History             `json:"history"`
	Last                 Last                  `json:"last"`
	Message              string                `json:"message"`
	Resentment           float64               `json:"resentment,omitempty"`
	UnrestStage          string                `json:"unrestStage,omitempty"`
	HighResentmentMonths int                   `json:"highResentmentMonths,omitempty"`
	PolicyPrograms       map[string]int        `json:"policyPrograms,omitempty"`
	ScheduledEvents      []ScheduledEvent      `json:"scheduledEvents,omitempty"`
	TourismReputation    float64               `json:"tourismReputation,omitempty"`
	Space                *SpaceState           `json:"space,omitempty"`
}
type Tool struct {
	FoodCapacity    float64 `json:"foodCapacity,omitempty"`
	FoodHandling    float64 `json:"foodHandling,omitempty"`
	TrafficCapacity float64 `json:"trafficCapacity,omitempty"`
	TransitCapacity float64 `json:"transitCapacity,omitempty"`
	Name            string  `json:"name"`
	Cost            float64 `json:"cost"`
	Upkeep          float64 `json:"upkeep,omitempty"`
	Kind            string  `json:"kind,omitempty"`
	Field           string  `json:"field,omitempty"`
	Color           string  `json:"color"`
	Hint            string  `json:"hint"`
	Mode            string  `json:"mode,omitempty"`
	Footprint       [2]int  `json:"footprint,omitempty"`
	Sector          string  `json:"sector,omitempty"`
}
type Catalog struct {
	MapSizes   []int               `json:"mapSizes"`
	Tools      map[string]Tool     `json:"tools"`
	Groups     map[string][]string `json:"groups"`
	Size       int                 `json:"size"`
	GroupOrder []string            `json:"groupOrder"`
}

var catalog Catalog

func ToolFootprint(kind string) (int, int) {
	t, ok := catalog.Tools[kind]
	if !ok || t.Footprint[0] <= 1 && t.Footprint[1] <= 1 {
		return 1, 1
	}
	fw, fh := t.Footprint[0], t.Footprint[1]
	if fw < 1 {
		fw = 1
	}
	if fh < 1 {
		fh = 1
	}
	return fw, fh
}

func AnchorIndex(w *World, i int) int {
	if !w.validTile(i) {
		return i
	}
	t := w.TilePtr(i)
	if t != nil && t.PartOf > 0 && w.validTile(t.PartOf-1) {
		return t.PartOf - 1
	}
	return i
}

func FootprintCells(w *World, anchor int) []int {
	if !w.validTile(anchor) {
		return nil
	}
	t := w.TilePtr(anchor)
	if t == nil || t.Building == "" {
		return []int{anchor}
	}
	fw, fh := ToolFootprint(string(t.Building))
	if fw == 1 && fh == 1 {
		return []int{anchor}
	}
	ax, ay := anchor%w.Size, anchor/w.Size
	cells := make([]int, 0, fw*fh)
	for dy := 0; dy < fh; dy++ {
		for dx := 0; dx < fw; dx++ {
			nx, ny := ax+dx, ay+dy
			if nx < w.Size && ny < w.Size {
				cells = append(cells, ny*w.Size+nx)
			}
		}
	}
	return cells
}

func BuildingAdjacent(w *World, anchor int) []int {
	cells := FootprintCells(w, anchor)
	if len(cells) == 1 {
		return w.Adjacent(anchor)
	}
	inFoot := map[int]bool{}
	for _, c := range cells {
		inFoot[c] = true
	}
	seen := map[int]bool{}
	out := []int{}
	for _, c := range cells {
		for _, j := range w.Adjacent(c) {
			if !inFoot[j] && !seen[j] {
				seen[j] = true
				out = append(out, j)
			}
		}
	}
	return out
}

var supportedMapSizes = [...]int{DefaultMapSize, 256, 512, 1024, 2048, 4096, 8192, 16384}

func supportedMapSize(size int) bool {
	for _, s := range supportedMapSizes {
		if size == s {
			return true
		}
	}
	return false
}
func NewWorld() *World { return newWorld(DefaultMapSize) }
func newWorld(size int) *World {
	w := &World{
		Version:         1,
		UtilityVersion:  1,
		Size:            size,
		Money:           50000,
		Food:            200,
		Goods:           80,
		Tax:             10,
		CivicBudget:     map[string]int{"school": 100, "police": 100, "fire": 100},
		Incidents:       []Incident{},
		TransitConfig:   map[string]LineConfig{},
		Shipments:       []Shipment{},
		Neighbors:       map[string]float64{"Harbor": 0, "Highland": 0},
		History:         []History{},
		PolicyPrograms:  map[string]int{},
		ScheduledEvents: []ScheduledEvent{},
		Message:         "Welcome. Extend the west connection and build your first neighborhood.",
	}
	if size >= SparseMapThreshold {
		w.chunks = map[int]*TileChunk{}
	} else {
		w.Tiles = make([]Tile, size*size)
		for i := range w.Tiles {
			x, y := i%size, i/size
			w.Tiles[i] = defaultTile(size, x, y)
		}
	}
	for x := 0; x <= 20; x++ {
		t := w.MutTile((size/2)*size + x)
		t.Road = "road"
		BundleRoad(t)
	}
	addGoodsStock(w, (size/2)*size, "border", w.Goods)
	addFoodStock(w, (size/2)*size, "border", w.Food)
	return w
}
func (w *World) Clone() *World {
	c := *w
	c.ZoneBlockers = copyMap(w.ZoneBlockers)
	c.Tiles = append([]Tile(nil), w.Tiles...)
	if w.chunks != nil {
		c.chunks = make(map[int]*TileChunk, len(w.chunks))
		for k, ch := range w.chunks {
			cp := *ch
			c.chunks[k] = &cp
		}
		c.chunkRows = nil
		c.chunkRowsDirty = true
	}
	if w.Immigration != nil {
		s := *w.Immigration
		s.Queue = append([]ImmigrationCohort{}, s.Queue...)
		c.Immigration = &s
	}
	if w.Traffic != nil {
		s := *w.Traffic
		s.Queues = copyMap(w.Traffic.Queues)
		s.Cancelled = copyMap(w.Traffic.Cancelled)
		c.Traffic = &s
	}
	c.GoodsStocks = append([]GoodsStock{}, w.GoodsStocks...)
	c.FoodStocks = append([]GoodsStock{}, w.FoodStocks...)
	c.GoodsImports = append([]GoodsImport{}, w.GoodsImports...)
	if w.Freight != nil {
		f := *w.Freight
		f.Orders = append([]FreightOrder{}, w.Freight.Orders...)
		for i := range f.Orders {
			f.Orders[i].Path = append([]int{}, w.Freight.Orders[i].Path...)
		}
		c.Freight = &f
	}
	c.CivicBudget = copyMap(w.CivicBudget)
	c.TransitConfig = copyMap(w.TransitConfig)
	if w.LineOrders != nil {
		c.LineOrders = make(map[string][]int, len(w.LineOrders))
		for id, order := range w.LineOrders {
			c.LineOrders[id] = append([]int{}, order...)
		}
	}
	c.Neighbors = copyMap(w.Neighbors)
	c.PolicyPrograms = copyMap(w.PolicyPrograms)
	c.Shipments = append([]Shipment{}, w.Shipments...)
	c.History = append([]History{}, w.History...)
	c.Incidents = append([]Incident{}, w.Incidents...)
	c.ScheduledEvents = append([]ScheduledEvent{}, w.ScheduledEvents...)
	if w.Space != nil {
		sp := *w.Space
		sp.Vehicles = append([]SpaceVehicle{}, w.Space.Vehicles...)
		sp.Contracts = append([]SpaceContract{}, w.Space.Contracts...)
		c.Space = &sp
	}
	return &c
}
func copyMap[K comparable, V any](m map[K]V) map[K]V {
	if m == nil {
		return map[K]V{}
	}
	r := make(map[K]V, len(m))
	for k, v := range m {
		r[k] = v
	}
	return r
}
func (w *World) CellCount() int       { return w.Size * w.Size }
func (w *World) validTile(i int) bool { return i >= 0 && i < w.CellCount() }

// Default-grid compatibility helper for historical fixtures and tests.
func Adjacent(i int) []int { return (&World{Size: DefaultMapSize}).Adjacent(i) }

// Adjacent requires a valid tile; command/import boundaries validate indices first.
func (w *World) Adjacent(i int) []int {
	size := w.Size
	n := make([]int, 0, 4)
	x, y := i%size, i/size
	if x > 0 {
		n = append(n, i-1)
	}
	if x < size-1 {
		n = append(n, i+1)
	}
	if y > 0 {
		n = append(n, i-size)
	}
	if y < size-1 {
		n = append(n, i+size)
	}
	return n
}
func Front(k Key) bool  { return k == "road" || k == "avenue" || k == "busLane" }
func IsRoad(k Key) bool { return Front(k) || k == "highway" || k == "ramp" }

// ActiveSurface connects sidewalks and shared paths, excluding vehicle-only access.
func ActiveSurface(k Key) bool { return Front(k) || k == "sharedPath" }
func Population(w *World) int {
	n := 0
	w.ForEachActiveTile(func(_ int, t *Tile) {
		n += t.Pop
	})
	return n
}
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func finite(n float64) bool { return !math.IsNaN(n) && !math.IsInf(n, 0) }

type Result struct {
	OK     bool   `json:"ok"`
	Reason string `json:"reason"`
}

func success(s string) Result { return Result{true, s} }
func failure(s string) Result { return Result{false, s} }
func Build(w *World, x, y int, kind string, density ...int) Result {
	def, ok := catalog.Tools[kind]
	if !ok || kind == "inspect" || x < 0 || y < 0 || x >= w.Size || y >= w.Size {
		return failure("Choose a valid tile and construction tool.")
	}
	if def.Kind == "terrain" || def.Kind == "landscape" {
		return ApplyTerrain(w, x, y, 0, kind, 0)
	}
	if def.Kind == "zone" || def.Kind == "dezone" {
		limit := 1
		if len(density) > 0 && density[0] != 0 {
			limit = density[0]
		}
		return PaintZone(w, x, y, kind, limit)
	}
	idx := y*w.Size + x
	t := w.MutTile(idx)
	if def.Kind == "utility" || def.Kind == "erase" {
		level := 2
		if def.Kind == "erase" {
			level = 0
		}
		if UtilityLevel(*t, def.Field) == level {
			return failure("Utility layer already has that level.")
		}
		if w.Money < def.Cost {
			return failure(fmt.Sprintf("Need $%.0f.", def.Cost))
		}
		SetUtility(t, def.Field, level)
		w.Money -= def.Cost
		return success(def.Name + ": utility layer updated.")
	}
	if kind == "bulldoze" {
		wasCrossing := LevelCrossing(*t)
		if t.Building == "" && t.PartOf == 0 && t.Track == "" && t.Road == "" && t.Surface == "" {
			return failure("Nothing to remove.")
		}
		demolishCost := 5.0
		emergency := false
		if w.Money < 5 {
			demolishCost = 0
			emergency = true
		}
		// Snapshot active transit line configs before removing a track/station so surviving line segments keep Fleet & Fare!
		var prevLines []Line
		if t.Track != "" || (t.Building != "" && catalog.Tools[string(t.Building)].Mode != "") || (t.PartOf > 0 && catalog.Tools[string(w.TileAt(AnchorIndex(w, idx)).Building)].Mode != "") {
			prevLines = analyzeInternal(w, false).Lines
		}
		if t.Building != "" || t.PartOf > 0 {
			anchor := AnchorIndex(w, idx)
			cells := FootprintCells(w, anchor)
			at := w.MutTile(anchor)
			if at.Building == "expo" || at.Building == "concert" {
				for ei := range w.ScheduledEvents {
					ev := &w.ScheduledEvents[ei]
					if ev.VenueTile == anchor && ev.Status == "scheduled" {
						ev.Status = "cancelled"
						w.Money += math.Round(ev.BookingCost * 0.5)
					}
				}
			}
			if at.Building == "freightTerminal" {
				removeFreightTerminal(w, anchor)
			}
			detachGoodsStock(w, anchor)
			discardFoodStock(w, anchor)
			w.Population = maxInt(0, w.Population-at.Pop)
			at.Building = ""
			at.Level = 0
			at.ZoneBuild = 0
			at.ZoneTarget = 0
			at.ZoneAge = 0
			at.ZoneStress = 0
			at.Abandoned = false
			at.ZoneHold = ""
			delete(w.ZoneBlockers, anchor)
			at.ZoneChecked = 0
			at.Pop = 0
			at.Energy = 0
			at.StoredWater = 0
			at.Education = 0
			at.Fire = 0
			for _, c := range cells {
				if c != anchor {
					w.MutTile(c).PartOf = 0
				}
			}
		} else if t.Track != "" {
			t.Track = ""
		} else if t.Road != "" {
			cancelRoadTraffic(w, idx)
			t.Road = ""
		} else if t.Surface != "" {
			t.Surface = ""
		}
		if len(prevLines) > 0 {
			newLines := analyzeInternal(w, false).Lines
			for _, nl := range newLines {
				if _, has := w.TransitConfig[nl.ID]; has {
					continue
				}
				for _, ol := range prevLines {
					if ol.ID == nl.ID {
						continue
					}
					cfg, hadCfg := w.TransitConfig[ol.ID]
					if !hadCfg {
						continue
					}
					sameMode := ol.Mode == nl.Mode || ((ol.Mode == "bus" || ol.Mode == "brt") && (nl.Mode == "bus" || nl.Mode == "brt"))
					if !sameMode {
						continue
					}
					shared := false
					for _, ns := range nl.Stations {
						for _, os := range ol.Stations {
							if ns == os {
								shared = true
								break
							}
						}
						if shared {
							break
						}
					}
					if shared {
						w.TransitConfig[nl.ID] = cfg
						break
					}
				}
			}
		}
		w.Money -= demolishCost
		if wasCrossing {
			if emergency {
				return success("Track removed; road and underground utilities retained. Emergency demolition ($0).")
			}
			return success("Track removed; road and underground utilities retained.")
		}
		if emergency {
			if w.Money < 0 {
				return success("Emergency demolition ($0 while in debt). Underground utility layers are retained.")
			}
			return success("Emergency demolition ($0 with funds below $5). Underground utility layers are retained.")
		}
		return success("Removed. Underground utility layers are retained.")
	}
	if t.Terrain == "water" && def.Kind != "road" && def.Kind != "track" {
		return failure("Buildings require dry land.")
	}
	switch def.Kind {
	case "road":
		if kind == "sharedPath" && ((t.Road != "" && t.Road != "sharedPath") || (t.Track != "" && t.Track != "metro")) {
			return failure("Clear the existing road or surface track before laying a shared path.")
		}
		if t.Building != "" || t.PartOf > 0 {
			return failure("Clear the building first.")
		}
		if t.Road == Key(kind) {
			return failure("Already built.")
		}
		if (t.Track == "rail" || t.Track == "lrt") && ((kind == "highway" || kind == "ramp") || t.Terrain == "water") {
			return failure("Surface rail crossings require a local road on dry land; expressways and water need separate infrastructure.")
		}
		if t.Track == "tram" && (kind == "highway" || kind == "ramp") {
			return failure("Expressways and ramps cannot contain tram tracks.")
		}
		if gradeTooSteepForNetwork(w, x, y, kind) {
			return failure("Slope too steep (>1 level) for road grade. Flatten or smooth terrain first.")
		}
	case "track":
		if t.Track != "" {
			return failure("Track already occupies this tile.")
		}
		if kind == "tram" && !Front(t.Road) {
			return failure("Street tram needs an existing local road, bike avenue or bus lane.")
		}
		if kind != "metro" && kind != "tram" && (t.Building != "" || t.PartOf > 0) {
			return failure("Clear the building for the surface railway.")
		}
		if (kind == "rail" || kind == "lrt") && t.Road != "" && (!Front(t.Road) || t.Terrain == "water") {
			return failure("Surface rail crossings require a local road on dry land; expressways and water need separate infrastructure.")
		}
		if gradeTooSteepForNetwork(w, x, y, kind) {
			return failure("Slope too steep (>1 level) for railway/LRT grade. Flatten or smooth terrain first.")
		}
	default:
		fw, fh := ToolFootprint(kind)
		if x+fw > w.Size || y+fh > w.Size {
			return failure("Building footprint extends beyond the map edge.")
		}
		baseElev := TileElevation(*t)
		for dy := 0; dy < fh; dy++ {
			for dx := 0; dx < fw; dx++ {
				ci := (y+dy)*w.Size + (x + dx)
				ct := w.TileAt(ci)
				if ct.Terrain == "water" {
					return failure("Building footprint requires dry land.")
				}
				if ct.Road != "" || ct.Building != "" || ct.PartOf > 0 || (ct.Track != "" && ct.Track != "metro") {
					if kind == "busStop" && ct.Road != "" {
						return failure("Place a Bus/BRT stop on clear land beside a local road.")
					}
					if (def.Mode == "rail" || def.Mode == "metro" || def.Mode == "lrt" || def.Mode == "tram") && ct.Building == "" && ct.PartOf == 0 {
						return failure("Place " + def.Name + " on clear land beside a local road and matching track; metro may run underneath the station.")
					}
					return failure("Tile is occupied.")
				}
				if absInt(TileElevation(ct)-baseElev) > 0 {
					return failure("Multi-cell building needs level terrain. Flatten the footprint first.")
				}
				if maxSlopeAt(w, ci) > 1 {
					return failure("Slope too steep (>1 level) for building foundation. Flatten or smooth terrain first.")
				}
			}
		}
		// Upfront waterfront validation so players aren't charged for placing ferry terminals/marinas/ports on dry land or decorative ponds!
		if kind == "ferryTerminal" || kind == "marina" || kind == "cargoPort" || kind == "passengerPort" {
			hasWater := false
			for dy := 0; dy < fh && !hasWater; dy++ {
				for dx := 0; dx < fw && !hasWater; dx++ {
					for _, nb := range w.Adjacent((y+dy)*w.Size + (x + dx)) {
						if w.TileAt(nb).Terrain == "water" {
							hasWater = true
							break
						}
					}
				}
			}
			if !hasWater {
				return failure(def.Name + " must be placed adjacent to a navigable river or canal (not an inland pond).")
			}
		}
	}
	extra := crossingExtraCost(*t, kind)
	cost := def.Cost + extra
	if w.Money < cost {
		if extra > 0 {
			return failure(fmt.Sprintf("Need $%.0f (including $50 crossing works).", cost))
		}
		return failure(fmt.Sprintf("Need $%.0f.", cost))
	}
	w.Money -= cost
	switch def.Kind {
	case "road":
		clearZone(w, idx, t)
		t.Road = Key(kind)
		t.Surface = ""
		if Front(Key(kind)) {
			BundleRoad(t)
		}
		if t.Terrain == "water" {
			return success(def.Name + " bridge built.")
		}
	case "track":
		t.Track = Key(kind)
		if kind != "metro" {
			clearZone(w, idx, t)
			t.Surface = ""
		}
		if t.Terrain == "water" && kind != "metro" {
			return success(def.Name + " bridge built.")
		}
	default:
		fw, fh := ToolFootprint(kind)
		clearZone(w, idx, t)
		t.Level = 0
		t.Building = Key(kind)
		t.Surface = ""
		for dy := 0; dy < fh; dy++ {
			for dx := 0; dx < fw; dx++ {
				if dx == 0 && dy == 0 {
					continue
				}
				ci := (y+dy)*w.Size + (x + dx)
				ct := w.MutTile(ci)
				clearZone(w, ci, ct)
				ct.PartOf = idx + 1
				ct.Surface = ""
			}
		}
		hasLocal, hasHwy, hasTrack := false, false, false
		for _, nb := range BuildingAdjacent(w, idx) {
			nt := w.TileAt(nb)
			if Front(nt.Road) {
				hasLocal = true
			} else if nt.Road == "highway" || nt.Road == "ramp" {
				hasHwy = true
			}
			if def.Mode != "" && nt.Track == Key(def.Mode) {
				hasTrack = true
			}
		}
		if def.Mode != "" && t.Track == Key(def.Mode) {
			hasTrack = true
		}
		if !hasLocal && hasHwy {
			return success(def.Name + " built — note: Expressways and ramps do not allow building frontage; add a Local road.")
		}
		if def.Mode == "rail" || def.Mode == "metro" || def.Mode == "lrt" || def.Mode == "tram" {
			if !hasLocal && !hasTrack {
				return success(def.Name + " built — connect adjacent " + def.Mode + " track and a local road to activate.")
			} else if !hasTrack {
				return success(def.Name + " built — lay adjacent " + def.Mode + " track to connect.")
			} else if !hasLocal {
				return success(def.Name + " built — connect an adjacent local road to activate.")
			}
		} else if kind == "busStop" && !hasLocal {
			return success(def.Name + " built — connect a local road and a Bus depot to activate.")
		} else if kind == "ferryTerminal" && !hasLocal {
			return success(def.Name + " built — connect an adjacent local road to activate.")
		}
	}
	if kind == "ramp" {
		return success("Ramp built. Connect it to both a local street and an expressway; it provides no building frontage or automatic utility conduits.")
	}
	if LevelCrossing(*t) {
		return success(def.Name + " level crossing built. Crossing waits apply to road and rail routes.")
	}
	return success(def.Name + " built.")
}

type RoadGroup struct {
	Cells     []int `json:"cells"`
	Buildings []int `json:"buildings"`
	Jobs      int   `json:"jobs"`
	Park      bool  `json:"park"`
	Clinic    bool  `json:"clinic"`
	BusDepot  bool  `json:"busDepot,omitempty"`
	External  bool  `json:"external"`
}
type Status struct {
	Component int    `json:"component"`
	Road      bool   `json:"road"`
	Active    bool   `json:"active"`
	Reason    string `json:"reason"`
	Track     bool   `json:"track,omitempty"`
	WaterAdj  bool   `json:"waterAdj,omitempty"`
	UtilityService
}
type Analysis struct {
	FoodSupply        *FoodSupply            `json:"foodSupply,omitempty"`
	Factories         map[int]FactoryStorage `json:"factories,omitempty"`
	PassengerGateways []PassengerGateway     `json:"passengerGateways"`
	Traffic           *TrafficAnalysis       `json:"traffic,omitempty"`
	Zones             *ZoneAnalysis          `json:"zones,omitempty"`
	Highways          *HighwayAnalysis       `json:"highways,omitempty"`
	Freight           *FreightAnalysis       `json:"freight,omitempty"`
	Workforce         int                    `json:"workforce"`
	Groups            []RoadGroup            `json:"groups"`
	Status            map[int]*Status        `json:"status"`
	Lines             []Line                 `json:"lines"`
	RoadLabels        []int                  `json:"roadLabels,omitempty"`
	SparseRoadLabels  map[int]int            `json:"sparseRoadLabels,omitempty"`
	Population        int                    `json:"population"`
	Jobs              int                    `json:"jobs"`
	External          bool                   `json:"external"`
	Active            int                    `json:"active"`
	Utilities         UtilityAnalysis        `json:"utilities"`
	Transfer          TransferPreview        `json:"transfer"`
	Pollution         *PollutionAnalysis     `json:"pollution,omitempty"`
	Labor             *LaborReport           `json:"labor,omitempty"`
	Tourism           *TourismAnalysis       `json:"tourism,omitempty"`
	Space             *SpaceAnalysis         `json:"space,omitempty"`
}
type TransferPreview struct {
	FoodReserve    int `json:"foodReserve"`
	FoodAvailable  int `json:"foodAvailable"`
	GoodsAvailable int `json:"goodsAvailable"`
	CostPerUnit    int `json:"costPerUnit"`
}

func Components(w *World, predicate func(*Tile) bool) ([]int, [][]int) {
	return componentsWithEdges(w, predicate, nil)
}
func sparseComponentsWithEdges(w *World, predicate func(*Tile) bool, edge func(int, int) bool) (map[int]int, [][]int) {
	labels := map[int]int{}
	groups := [][]int{}
	w.ForEachActiveTile(func(i int, t *Tile) {
		if _, seen := labels[i]; seen || !predicate(t) {
			return
		}
		id := len(groups)
		queue := []int{i}
		labels[i] = id
		for q := 0; q < len(queue); q++ {
			cur := queue[q]
			x, y := cur%w.Size, cur/w.Size
			tryNb := func(nb int) {
				if _, seen := labels[nb]; seen {
					return
				}
				nt := w.TilePtr(nb)
				if nt != nil && predicate(nt) && (edge == nil || edge(cur, nb)) {
					labels[nb] = id
					queue = append(queue, nb)
				}
			}
			if x > 0 {
				tryNb(cur - 1)
			}
			if x < w.Size-1 {
				tryNb(cur + 1)
			}
			if y > 0 {
				tryNb(cur - w.Size)
			}
			if y < w.Size-1 {
				tryNb(cur + w.Size)
			}
		}
		groups = append(groups, queue)
	})
	return labels, groups
}
func componentsWithEdges(w *World, predicate func(*Tile) bool, edge func(int, int) bool) ([]int, [][]int) {
	if w.IsSparse() {
		_, groups := sparseComponentsWithEdges(w, predicate, edge)
		return nil, groups
	}
	labels := make([]int, w.CellCount())
	for i := range labels {
		labels[i] = -1
	}
	groups := [][]int{}
	for i := range w.Tiles {
		if labels[i] >= 0 || !predicate(&w.Tiles[i]) {
			continue
		}
		id := len(groups)
		queue := []int{i}
		labels[i] = id
		for q := 0; q < len(queue); q++ {
			cur := queue[q]
			x, y := cur%w.Size, cur/w.Size
			if x > 0 && labels[cur-1] < 0 && predicate(&w.Tiles[cur-1]) && (edge == nil || edge(cur, cur-1)) {
				labels[cur-1] = id
				queue = append(queue, cur-1)
			}
			if x < w.Size-1 && labels[cur+1] < 0 && predicate(&w.Tiles[cur+1]) && (edge == nil || edge(cur, cur+1)) {
				labels[cur+1] = id
				queue = append(queue, cur+1)
			}
			if y > 0 && labels[cur-w.Size] < 0 && predicate(&w.Tiles[cur-w.Size]) && (edge == nil || edge(cur, cur-w.Size)) {
				labels[cur-w.Size] = id
				queue = append(queue, cur-w.Size)
			}
			if y < w.Size-1 && labels[cur+w.Size] < 0 && predicate(&w.Tiles[cur+w.Size]) && (edge == nil || edge(cur, cur+w.Size)) {
				labels[cur+w.Size] = id
				queue = append(queue, cur+w.Size)
			}
		}
		groups = append(groups, queue)
	}
	return labels, groups
}
func Analyze(w *World) *Analysis {
	return analyzeInternalTimed(w, true, nil)
}

func analyzeInternal(w *World, fullSnapshot bool) *Analysis {
	return analyzeInternalTimed(w, fullSnapshot, nil)
}

func analyzeInternalTimed(w *World, fullSnapshot bool, timings *analyzeTimings) *Analysis {
	var t0, tStart time.Time
	if timings != nil {
		tStart = time.Now()
		t0 = tStart
	}
	var labels []int
	var sparseLabels map[int]int
	var groups [][]int
	if w.IsSparse() {
		sparseLabels, groups = RoadComponentsSparse(w)
	} else {
		labels, groups = RoadComponents(w)
	}
	if timings != nil {
		timings.RoadComponents = time.Since(t0)
	}
	var waterIdx *WaterIndex
	a := &Analysis{Status: map[int]*Status{}, RoadLabels: labels, SparseRoadLabels: sparseLabels, Lines: []Line{}, Groups: make([]RoadGroup, len(groups)), Population: Population(w)}
	for id, cells := range groups {
		g := &a.Groups[id]
		g.Cells = cells
		g.Buildings = []int{}
		for _, i := range cells {
			if i%w.Size == 0 || i%w.Size == w.Size-1 || i < w.Size || i >= w.Size*(w.Size-1) {
				g.External = true
				a.External = true
			}
		}
	}
	hasWaterBuildings := false
	hasBusStops := false
	hasTrackMode := map[Key]bool{}
	hasStationMode := map[string]bool{}
	w.ForEachActiveTile(func(i int, t *Tile) {
		if t.Track != "" {
			hasTrackMode[t.Track] = true
		}
		if t.Building == "home" {
			a.Workforce += (t.Pop + 1) / 2
		}
		if t.Building == "" {
			return
		}
		if t.Building == "ferryTerminal" || t.Building == "marina" || t.Building == "cargoPort" || t.Building == "passengerPort" {
			hasWaterBuildings = true
		} else if t.Building == "busStop" {
			hasBusStops = true
		} else if m := catalog.Tools[string(t.Building)].Mode; m != "" {
			hasStationMode[m] = true
		}
		component := -1
		for _, j := range BuildingAdjacent(w, i) {
			if nt := w.TilePtr(j); nt != nil && Front(nt.Road) {
				component = a.RoadLabel(j)
				break
			}
		}
		a.Status[i] = &Status{Component: component, Road: component >= 0, Reason: "No local road access"}
		if component >= 0 {
			a.Groups[component].Buildings = append(a.Groups[component].Buildings, i)
		}
	})
	if hasWaterBuildings {
		waterIdx = newWaterIndex(w)
	}
	var tUtil time.Time
	if timings != nil {
		tUtil = time.Now()
	}
	a.Utilities = AnalyzeUtilities(w, a.Status)
	if timings != nil {
		timings.Utilities = time.Since(tUtil)
	}
	w.ForEachActiveTile(func(i int, t *Tile) {
		st, ok := a.Status[i]
		if !ok {
			return
		}
		st.UtilityService = a.Utilities.Services[i]
		st.Active = st.Road && st.Power && st.Water && st.Sewer && !t.Abandoned
		if !st.Road {
			adjHighway := false
			for _, nb := range BuildingAdjacent(w, i) {
				if nt := w.TilePtr(nb); nt != nil && (nt.Road == "highway" || nt.Road == "ramp") {
					adjHighway = true
					break
				}
			}
			if adjHighway {
				st.Reason = "No local road access (Expressways and ramps do not allow building frontage)"
			} else {
				st.Reason = "No local road access"
			}
		} else if !st.Power || !st.Water || !st.Sewer {
			satField := func(field string) bool {
				cap1 := ConduitCapacity(field, 1)
				for _, nb := range append(FootprintCells(w, i), BuildingAdjacent(w, i)...) {
					if nt := w.TilePtr(nb); nt != nil && UtilityLevel(*nt, field) == 1 && a.Utilities.NetworkUsage[field][nb] >= cap1-1e-6 {
						return true
					}
				}
				return false
			}
			missing := []string{}
			if !st.Power {
				if satField("cable") {
					missing = append(missing, "Local power cable saturated (24/24) — upgrade with Utilities → Power main")
				} else {
					missing = append(missing, "Cable disconnected or power delivery below demand")
				}
			}
			if !st.Water {
				if satField("pipe") {
					missing = append(missing, "Local water pipe saturated (12/12) — upgrade with Utilities → Water main")
				} else {
					missing = append(missing, "Pipe disconnected or water delivery below demand")
				}
			}
			if !st.Sewer {
				if satField("sewer") {
					missing = append(missing, "Local sewer saturated (12/12) — upgrade with Utilities → Sewer main")
				} else {
					missing = append(missing, "Sewer disconnected or treatment capacity insufficient")
				}
			}
			if len(missing) == 1 {
				st.Reason = missing[0]
			} else {
				st.Reason = strings.Join(missing, "; ")
			}
		} else if t.Abandoned {
			st.Reason = "Abandoned; restore services and allow two monthly development checks."
		} else {
			st.Reason = "Operational"
		}
		kind := string(t.Building)
		if kind == "freightTerminal" {
			for _, nb := range w.Adjacent(i) {
				if nt := w.TilePtr(nb); nt != nil && nt.Track == "rail" {
					st.Track = true
					break
				}
			}
			if !st.Track {
				st.Active = false
				st.Reason = "No adjacent heavy railway for freight"
			}
		}
		if kind == "ferryTerminal" || kind == "marina" || kind == "cargoPort" || kind == "passengerPort" {
			wComp, _ := waterIdx.adjacentComponent(i)
			st.WaterAdj = wComp >= 0
			if st.Active && wComp < 0 {
				st.Active = false
				st.Reason = "Needs adjacent navigable river or canal"
			} else if st.Active && (kind == "cargoPort" || kind == "passengerPort") && !waterIdx.hasExternalAccess(i) {
				st.Active = false
				st.Reason = catalog.Tools[kind].Name + " needs navigable water connected to the map edge"
			}
		}
		if st.Active {
			g := &a.Groups[st.Component]
			g.Jobs += BuildingJobs(w, *t)
			if kind == "park" {
				g.Park = true
			}
			if kind == "clinic" {
				g.Clinic = true
			}
			if kind == "busDepot" {
				g.BusDepot = true
			}
			a.Jobs += BuildingJobs(w, *t)
		}
	})

	// Track-based rail modes (only scan modes that actually have stations or tracks!)
	for _, mode := range []string{"rail", "metro", "lrt", "tram"} {
		if !hasTrackMode[Key(mode)] && !hasStationMode[mode] {
			continue
		}
		var trackLabels []int
		var sparseTrackLabels map[int]int
		if hasTrackMode[Key(mode)] {
			if w.IsSparse() {
				sparseTrackLabels, _ = sparseComponentsWithEdges(w, func(t *Tile) bool { return t.Track == Key(mode) }, nil)
			} else {
				trackLabels, _ = Components(w, func(t *Tile) bool { return t.Track == Key(mode) })
			}
		}
		routes := map[int][]int{}
		w.ForEachActiveTile(func(i int, t *Tile) {
			b := t.Building
			if b == "" {
				return
			}
			st, ok := a.Status[i]
			if !ok || catalog.Tools[string(b)].Mode != mode {
				return
			}
			id := -1
			if trackLabels != nil || sparseTrackLabels != nil {
				candidates := append([]int{i}, w.Adjacent(i)...)
				for _, j := range candidates {
					if nt := w.TilePtr(j); nt != nil && nt.Track == Key(mode) {
						if trackLabels != nil {
							id = trackLabels[j]
						} else if c, exists := sparseTrackLabels[j]; exists {
							id = c
						}
						break
					}
				}
			}
			st.Track = id >= 0
			if id < 0 {
				st.Active = false
				st.Reason = "No adjacent " + mode + " track"
				return
			}
			if st.Active {
				routes[id] = append(routes[id], i)
			}
		})
		ids := make([]int, 0, len(routes))
		for id := range routes {
			ids = append(ids, id)
		}
		sort.Ints(ids)
		valid := map[int]bool{}
		for _, id := range ids {
			stations := routes[id]
			if len(stations) >= 2 {
				line := CompleteLine(w, mode, stations)
				a.Lines = append(a.Lines, line)
				for _, i := range stations {
					valid[i] = true
				}
			}
		}
		for i, st := range a.Status {
			if st.Active && catalog.Tools[string(w.TileAt(i).Building)].Mode == mode && !valid[i] {
				st.Active = false
				st.Reason = "Needs a second serviced station on the same track"
			}
		}
	}

	// Road-based Bus / BRT lines (skip scan if no bus stops exist!)
	if hasBusStops {
		busRoutes := map[int][]int{}
		w.ForEachActiveTile(func(i int, t *Tile) {
			if t.Building != "busStop" {
				return
			}
			st := a.Status[i]
			if st == nil || !st.Active {
				return
			}
			if !a.Groups[st.Component].BusDepot {
				st.Active = false
				st.Reason = "Needs an active Bus depot on this connected road network"
				return
			}
			busRoutes[st.Component] = append(busRoutes[st.Component], i)
		})
		busCompIDs := make([]int, 0, len(busRoutes))
		for id := range busRoutes {
			busCompIDs = append(busCompIDs, id)
		}
		sort.Ints(busCompIDs)
		validBusStops := map[int]bool{}
		for _, cid := range busCompIDs {
			stops := busRoutes[cid]
			if len(stops) >= 2 {
				line := CompleteBusLine(w, stops)
				if len(line.Legs) > 0 {
					a.Lines = append(a.Lines, line)
					for _, s := range stops {
						validBusStops[s] = true
					}
				}
			}
		}
		for i, st := range a.Status {
			if st.Active && w.TileAt(i).Building == "busStop" && !validBusStops[i] {
				st.Active = false
				st.Reason = "Needs a second serviced Bus stop on the same road network"
			}
		}
	}

	// Navigable-water Ferry lines (two+ ferry terminals on same water component!)
	if hasWaterBuildings {
		ferryRoutes := map[int][]int{}
		w.ForEachActiveTile(func(i int, t *Tile) {
			if t.Building != "ferryTerminal" {
				return
			}
			st := a.Status[i]
			if st == nil || !st.Active {
				return
			}
			wComp, _ := waterIdx.adjacentComponent(i)
			if wComp >= 0 {
				ferryRoutes[wComp] = append(ferryRoutes[wComp], i)
			}
		})
		ferryCompIDs := make([]int, 0, len(ferryRoutes))
		for id := range ferryRoutes {
			ferryCompIDs = append(ferryCompIDs, id)
		}
		sort.Ints(ferryCompIDs)
		validFerries := map[int]bool{}
		for _, wid := range ferryCompIDs {
			terminals := ferryRoutes[wid]
			if len(terminals) >= 2 {
				line := CompleteFerryLine(w, terminals)
				if len(line.Legs) > 0 {
					a.Lines = append(a.Lines, line)
					for _, s := range terminals {
						validFerries[s] = true
					}
				}
			}
		}
		for i, st := range a.Status {
			if st.Active && w.TileAt(i).Building == "ferryTerminal" && !validFerries[i] {
				st.Active = false
				st.Reason = "Needs a second serviced Ferry terminal on the same waterway"
			}
		}
	}

	for _, st := range a.Status {
		if st.Active {
			a.Active++
		}
	}
	reserve := int(math.Ceil(float64(a.Population) * .12 * 3))
	a.Transfer = TransferPreview{reserve, maxInt(0, int(math.Floor(w.Food))-reserve), maxInt(0, int(math.Floor(w.Goods))), 2}

	a.Factories = AnalyzeFactories(w, a)
	a.FoodSupply = AnalyzeFoodSupply(w, a)
	if fullSnapshot {
		a.FoodSupply.Farms = AnalyzeFarmDeliveryAccess(w, a)
	}
	if len(a.Status) >= 256 {
		// Overlap independent read-only post-utility analyses across cores.
		w.ensureChunkRows()
		var wg sync.WaitGroup
		var pollDur time.Duration
		wg.Add(2)
		go func() {
			defer wg.Done()
			var tPoll time.Time
			if timings != nil {
				tPoll = time.Now()
			}
			a.Pollution = AnalyzePollution(w, a, fullSnapshot)
			if timings != nil {
				pollDur = time.Since(tPoll)
			}
			a.Zones = AnalyzeZones(w, a)
		}()
		go func() {
			defer wg.Done()
			a.Tourism = AnalyzeTourism(w, a)
			a.Space = AnalyzeSpace(w, a)
			a.Freight = AnalyzeFreight(w, a)
			if fullSnapshot {
				a.Highways = AnalyzeHighways(w)
				a.Traffic = AnalyzeTraffic(w)
				a.PassengerGateways = DiscoverPassengerGateways(w, a)
				a.Labor = AnalyzeLabor(w, a)
			}
		}()
		wg.Wait()
		if timings != nil {
			timings.Pollution = pollDur
		}
	} else {
		var tPoll time.Time
		if timings != nil {
			tPoll = time.Now()
		}
		a.Pollution = AnalyzePollution(w, a, fullSnapshot)
		if timings != nil {
			timings.Pollution = time.Since(tPoll)
		}
		a.Tourism = AnalyzeTourism(w, a)
		a.Space = AnalyzeSpace(w, a)
		a.Zones = AnalyzeZones(w, a)
		a.Freight = AnalyzeFreight(w, a)
		if fullSnapshot {
			a.Highways = AnalyzeHighways(w)
			a.Traffic = AnalyzeTraffic(w)
			a.PassengerGateways = DiscoverPassengerGateways(w, a)
			a.Labor = AnalyzeLabor(w, a)
		}
	}
	if timings != nil {
		total := time.Since(tStart)
		other := total - timings.RoadComponents - timings.Utilities - timings.Pollution
		if other < 0 {
			other = 0
		}
		timings.Other = other
	}
	return a
}
