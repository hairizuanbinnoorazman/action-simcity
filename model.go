package main

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
)

const Size = 128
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
	Terrain     string  `json:"terrain"`
	Road        Key     `json:"road"`
	Track       Key     `json:"track"`
	Building    Key     `json:"building"`
	Pop         int     `json:"pop"`
	U           uint8   `json:"u,omitempty"`
	Energy      float64 `json:"energy,omitempty"`
	StoredWater float64 `json:"storedWater,omitempty"`
	Education   float64 `json:"education,omitempty"`
	Fire        int     `json:"fire,omitempty"`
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
}
type Last struct {
	Migration        *MigrationReport `json:"populationChange,omitempty"`
	Income           float64          `json:"income"`
	Expense          float64          `json:"expense"`
	FoodDelta        float64          `json:"foodDelta"`
	GoodsDelta       float64          `json:"goodsDelta"`
	FoodProduction   float64          `json:"foodProduction,omitempty"`
	FoodConsumption  float64          `json:"foodConsumption,omitempty"`
	GoodsProduction  float64          `json:"goodsProduction,omitempty"`
	GoodsConsumption float64          `json:"goodsConsumption,omitempty"`
	Transport        *TransportReport `json:"transport,omitempty"`
	Civic            *CivicReport     `json:"civic,omitempty"`
	Utilities        *UtilityReport   `json:"utilities,omitempty"`
}
type World struct {
	Version        int                   `json:"version"`
	UtilityVersion int                   `json:"utilityVersion"`
	Size           int                   `json:"size"`
	Tiles          []Tile                `json:"tiles"`
	Money          float64               `json:"money"`
	Month          int                   `json:"month"`
	Food           float64               `json:"food"`
	Goods          float64               `json:"goods"`
	Population     int                   `json:"population"`
	Research       float64               `json:"research"`
	Tech           bool                  `json:"tech"`
	Funding        int                   `json:"funding"`
	Tax            int                   `json:"tax"`
	CivicBudget    map[string]int        `json:"civicBudget"`
	Incidents      []Incident            `json:"incidents"`
	TransitConfig  map[string]LineConfig `json:"transitConfig"`
	Shipments      []Shipment            `json:"shipments"`
	Neighbors      map[string]float64    `json:"neighbors"`
	History        []History             `json:"history"`
	Last           Last                  `json:"last"`
	Message        string                `json:"message"`
}
type Tool struct {
	Name   string  `json:"name"`
	Cost   float64 `json:"cost"`
	Upkeep float64 `json:"upkeep,omitempty"`
	Kind   string  `json:"kind,omitempty"`
	Field  string  `json:"field,omitempty"`
	Color  string  `json:"color"`
	Hint   string  `json:"hint"`
	Mode   string  `json:"mode,omitempty"`
}
type Catalog struct {
	Tools      map[string]Tool     `json:"tools"`
	Groups     map[string][]string `json:"groups"`
	Size       int                 `json:"size"`
	GroupOrder []string            `json:"groupOrder"`
}

var catalog Catalog

func NewWorld() *World {
	w := &World{Version: 1, UtilityVersion: 1, Size: Size, Tiles: make([]Tile, Count), Money: 50000, Food: 200, Goods: 80, Tax: 10, CivicBudget: map[string]int{"school": 100, "police": 100, "fire": 100}, Incidents: []Incident{}, TransitConfig: map[string]LineConfig{}, Shipments: []Shipment{}, Neighbors: map[string]float64{"Harbor": 0, "Highland": 0}, History: []History{}, Message: "Welcome. Extend the west connection and build your first neighborhood."}
	for i := range w.Tiles {
		x, y := i%Size, i/Size
		t := &w.Tiles[i]
		t.Terrain = "land"
		if float64(x) > 94+math.Sin(float64(y)/12)*5 && float64(x) < 102+math.Sin(float64(y)/12)*5 {
			t.Terrain = "water"
		}
	}
	for x := 0; x <= 20; x++ {
		t := &w.Tiles[64*Size+x]
		t.Road = "road"
		BundleRoad(t)
	}
	return w
}
func (w *World) Clone() *World {
	c := *w
	c.Tiles = append([]Tile(nil), w.Tiles...)
	c.CivicBudget = copyMap(w.CivicBudget)
	c.TransitConfig = copyMap(w.TransitConfig)
	c.Neighbors = copyMap(w.Neighbors)
	c.Shipments = append([]Shipment{}, w.Shipments...)
	c.History = append([]History{}, w.History...)
	c.Incidents = append([]Incident{}, w.Incidents...)
	return &c
}
func copyMap[K comparable, V any](m map[K]V) map[K]V {
	r := make(map[K]V, len(m))
	for k, v := range m {
		r[k] = v
	}
	return r
}
func Adjacent(i int) []int {
	n := make([]int, 0, 4)
	x, y := i%Size, i/Size
	if x > 0 {
		n = append(n, i-1)
	}
	if x < Size-1 {
		n = append(n, i+1)
	}
	if y > 0 {
		n = append(n, i-Size)
	}
	if y < Size-1 {
		n = append(n, i+Size)
	}
	return n
}
func Front(k Key) bool  { return k == "road" || k == "avenue" }
func IsRoad(k Key) bool { return Front(k) || k == "highway" }
func Population(w *World) int {
	n := 0
	for _, t := range w.Tiles {
		n += t.Pop
	}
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
func Build(w *World, x, y int, kind string) Result {
	def, ok := catalog.Tools[kind]
	if !ok || kind == "inspect" || x < 0 || y < 0 || x >= Size || y >= Size {
		return failure("Choose a valid tile and construction tool.")
	}
	t := &w.Tiles[y*Size+x]
	if def.Kind == "utility" || def.Kind == "erase" {
		level := 2
		if def.Kind == "erase" {
			level = 0
		}
		if UtilityLevel(*t, def.Field) == level {
			return failure("Utility layer already has that level.")
		}
		if w.Money < def.Cost {
			return failure("Insufficient construction funds.")
		}
		SetUtility(t, def.Field, level)
		w.Money -= def.Cost
		return success(def.Name + ": utility layer updated.")
	}
	if kind == "bulldoze" {
		if t.Building == "" && t.Track == "" && t.Road == "" {
			return failure("Nothing to remove.")
		}
		if w.Money < 5 {
			return failure("Need $5 to demolish.")
		}
		if t.Building != "" {
			w.Population = maxInt(0, w.Population-t.Pop)
			t.Building = ""
			t.Pop = 0
			t.Energy = 0
			t.StoredWater = 0
			t.Education = 0
			t.Fire = 0
		} else if t.Track != "" {
			t.Track = ""
		} else {
			t.Road = ""
		}
		w.Money -= 5
		return success("Removed. Underground utility layers are retained.")
	}
	if t.Terrain == "water" && def.Kind != "road" && def.Kind != "track" {
		return failure("Buildings require dry land.")
	}
	switch def.Kind {
	case "road":
		if t.Building != "" {
			return failure("Clear the building first.")
		}
		if t.Road == Key(kind) {
			return failure("Already built.")
		}
		if t.Track != "" && t.Track != "metro" && t.Track != "tram" {
			return failure("Reserved railway occupies this tile.")
		}
		if t.Track == "tram" && kind == "highway" {
			return failure("Expressways cannot contain tram tracks.")
		}
	case "track":
		if t.Track != "" {
			return failure("Track already occupies this tile.")
		}
		if kind == "tram" && !Front(t.Road) {
			return failure("Street tram needs an existing local road or bike avenue.")
		}
		if kind != "metro" && kind != "tram" && (t.Building != "" || t.Road != "") {
			return failure("Rail/LRT need a reserved corridor.")
		}
	default:
		if t.Road != "" || t.Building != "" || (t.Track != "" && t.Track != "metro") {
			return failure("Tile is occupied.")
		}
	}
	if w.Money < def.Cost {
		return failure(fmt.Sprintf("Need $%.0f.", def.Cost))
	}
	w.Money -= def.Cost
	switch def.Kind {
	case "road":
		t.Road = Key(kind)
		if kind != "highway" {
			BundleRoad(t)
		}
	case "track":
		t.Track = Key(kind)
	default:
		t.Building = Key(kind)
	}
	return success(def.Name + " built.")
}

type RoadGroup struct {
	Cells     []int `json:"cells"`
	Buildings []int `json:"buildings"`
	Jobs      int   `json:"jobs"`
	Park      bool  `json:"park"`
	Clinic    bool  `json:"clinic"`
	External  bool  `json:"external"`
}
type Status struct {
	Component int    `json:"component"`
	Road      bool   `json:"road"`
	Active    bool   `json:"active"`
	Reason    string `json:"reason"`
	Track     bool   `json:"track,omitempty"`
	UtilityService
}
type Analysis struct {
	Workforce  int             `json:"workforce"`
	Groups     []RoadGroup     `json:"groups"`
	Status     map[int]*Status `json:"status"`
	Lines      []Line          `json:"lines"`
	RoadLabels []int           `json:"roadLabels"`
	Population int             `json:"population"`
	Jobs       int             `json:"jobs"`
	External   bool            `json:"external"`
	Active     int             `json:"active"`
	Utilities  UtilityAnalysis `json:"utilities"`
	Transfer   TransferPreview `json:"transfer"`
}
type TransferPreview struct {
	FoodReserve    int `json:"foodReserve"`
	FoodAvailable  int `json:"foodAvailable"`
	GoodsAvailable int `json:"goodsAvailable"`
	CostPerUnit    int `json:"costPerUnit"`
}

func Components(w *World, predicate func(Tile) bool) ([]int, [][]int) {
	labels := make([]int, Count)
	for i := range labels {
		labels[i] = -1
	}
	groups := [][]int{}
	for i, t := range w.Tiles {
		if labels[i] >= 0 || !predicate(t) {
			continue
		}
		id := len(groups)
		queue := []int{i}
		labels[i] = id
		for q := 0; q < len(queue); q++ {
			for _, j := range Adjacent(queue[q]) {
				if labels[j] < 0 && predicate(w.Tiles[j]) {
					labels[j] = id
					queue = append(queue, j)
				}
			}
		}
		groups = append(groups, queue)
	}
	return labels, groups
}
func Analyze(w *World) *Analysis {
	labels, groups := Components(w, func(t Tile) bool { return IsRoad(t.Road) })
	a := &Analysis{Status: map[int]*Status{}, RoadLabels: labels, Lines: []Line{}, Groups: make([]RoadGroup, len(groups)), Population: Population(w)}
	for id, cells := range groups {
		g := &a.Groups[id]
		g.Cells = cells
		g.Buildings = []int{}
		for _, i := range cells {
			if i%Size == 0 || i%Size == Size-1 || i < Size || i >= Size*(Size-1) {
				g.External = true
				a.External = true
			}
		}
	}
	for i, t := range w.Tiles {
		if t.Building == "home" {
			a.Workforce += (t.Pop + 1) / 2
		}
		if t.Building == "" {
			continue
		}
		component := -1
		for _, j := range Adjacent(i) {
			if Front(w.Tiles[j].Road) {
				component = labels[j]
				break
			}
		}
		a.Status[i] = &Status{Component: component, Road: component >= 0, Reason: "No local road access"}
		if component >= 0 {
			a.Groups[component].Buildings = append(a.Groups[component].Buildings, i)
		}
	}
	a.Utilities = AnalyzeUtilities(w, a.Status)
	for i := range w.Tiles {
		st, ok := a.Status[i]
		if !ok {
			continue
		}
		st.UtilityService = a.Utilities.Services[i]
		st.Active = st.Road && st.Power && st.Water && st.Sewer
		switch {
		case !st.Road:
			st.Reason = "No local road access"
		case !st.Power:
			st.Reason = "Cable disconnected or power delivery below demand"
		case !st.Water:
			st.Reason = "Pipe disconnected or water delivery below demand"
		case !st.Sewer:
			st.Reason = "Sewer disconnected or treatment capacity insufficient"
		default:
			st.Reason = "Operational"
		}
		if st.Active {
			g := &a.Groups[st.Component]
			kind := string(w.Tiles[i].Building)
			g.Jobs += JobCount(w, kind)
			if kind == "park" {
				g.Park = true
			}
			if kind == "clinic" {
				g.Clinic = true
			}
			a.Jobs += JobCount(w, kind)
		}
	}
	for _, mode := range []string{"rail", "metro", "lrt", "tram"} {
		trackLabels, _ := Components(w, func(t Tile) bool { return t.Track == Key(mode) })
		routes := map[int][]int{}
		for i, t := range w.Tiles {
			st, ok := a.Status[i]
			if !ok || catalog.Tools[string(t.Building)].Mode != mode {
				continue
			}
			candidates := append([]int{i}, Adjacent(i)...)
			id := -1
			for _, j := range candidates {
				if w.Tiles[j].Track == Key(mode) {
					id = trackLabels[j]
					break
				}
			}
			st.Track = id >= 0
			if id < 0 {
				st.Active = false
				st.Reason = "No adjacent " + mode + " track"
				continue
			}
			if st.Active {
				routes[id] = append(routes[id], i)
			}
		}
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
			if st.Active && catalog.Tools[string(w.Tiles[i].Building)].Mode == mode && !valid[i] {
				st.Active = false
				st.Reason = "Needs a second serviced station on the same track"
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
	return a
}
