package main

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"sync"
)

type modeSpec struct {
	minutes     float64
	seats       int
	upkeep      float64
	reliability float64
}

var modes = map[string]modeSpec{
	"rail":  {.15, 100, 24, 96},
	"metro": {.2, 160, 30, 98},
	"lrt":   {.3, 60, 16, 94},
	"tram":  {.5, 30, 10, 86},
	"bus":   {.62, 42, 9, 80},
	"brt":   {.32, 70, 14, 95},
	"ferry": {.35, 80, 16, 92},
}

type Leg struct {
	From int   `json:"from"`
	To   int   `json:"to"`
	Path []int `json:"path"`
}
type Line struct {
	ID               string  `json:"id"`
	Mode             string  `json:"mode"`
	Stations         []int   `json:"stations"`
	Legs             []Leg   `json:"legs"`
	Path             []int   `json:"path"`
	Length           int     `json:"length"`
	Fleet            int     `json:"fleet"`
	Fare             int     `json:"fare"`
	Headway          float64 `json:"headway"`
	RoundTripMinutes float64 `json:"roundTripMinutes"`
	Seats            int     `json:"seats"`
	Capacity         int     `json:"capacity"`
	OperatingCost    float64 `json:"operatingCost"`
	Reliability      float64 `json:"reliability,omitempty"`
}

func trackPath(w *World, from, to int, mode string) []int {
	anchor := func(at int) int {
		for _, j := range append([]int{at}, w.Adjacent(at)...) {
			if w.TileAt(j).Track == Key(mode) {
				return j
			}
		}
		return -1
	}
	start, end := anchor(from), anchor(to)
	if start < 0 || end < 0 {
		return nil
	}
	if w.IsSparse() {
		prev := map[int]int{start: start}
		queue := []int{start}
		for q := 0; q < len(queue); q++ {
			i := queue[q]
			if i == end {
				p := []int{i}
				for prev[p[len(p)-1]] != p[len(p)-1] {
					p = append(p, prev[p[len(p)-1]])
				}
				reverseInts(p)
				return p
			}
			for _, j := range w.Adjacent(i) {
				if _, seen := prev[j]; !seen {
					if nt := w.TilePtr(j); nt != nil && nt.Track == Key(mode) {
						prev[j] = i
						queue = append(queue, j)
					}
				}
			}
		}
		return nil
	}
	prev := make([]int, w.CellCount())
	for i := range prev {
		prev[i] = -1
	}
	queue := []int{start}
	prev[start] = start
	for q := 0; q < len(queue); q++ {
		i := queue[q]
		if i == end {
			p := []int{i}
			for prev[p[len(p)-1]] != p[len(p)-1] {
				p = append(p, prev[p[len(p)-1]])
			}
			reverseInts(p)
			return p
		}
		for _, j := range w.Adjacent(i) {
			if prev[j] < 0 && w.Tiles[j].Track == Key(mode) {
				prev[j] = i
				queue = append(queue, j)
			}
		}
	}
	return nil
}

// roadPath finds the fastest road path between two bus stops, preferring dedicated busLane corridors.
func roadPath(w *World, from, to int) ([]int, float64) {
	anchor := func(at int) int {
		for _, j := range w.Adjacent(at) {
			if Front(w.TileAt(j).Road) {
				return j
			}
		}
		return -1
	}
	start, end := anchor(from), anchor(to)
	if start < 0 || end < 0 {
		return nil, 0
	}
	if w.IsSparse() {
		dist := map[int]float64{start: 0}
		prev := map[int]int{start: start}
		h := &routeHeap{}
		h.push(heapEntry{0, start})
		for h.Len() > 0 {
			cur := h.pop()
			if cur.cost > dist[cur.node] {
				continue
			}
			if cur.node == end {
				p := []int{end}
				for prev[p[len(p)-1]] != p[len(p)-1] {
					p = append(p, prev[p[len(p)-1]])
				}
				reverseInts(p)
				brtSteps := 0
				for _, cell := range p {
					if w.TileAt(cell).Road == "busLane" {
						brtSteps++
					}
				}
				ratio := 0.0
				if len(p) > 0 {
					ratio = float64(brtSteps) / float64(len(p))
				}
				return p, ratio
			}
			ct := w.TileAt(cur.node)
			for _, j := range w.Adjacent(cur.node) {
				nt := w.TilePtr(j)
				if nt == nil || !RoadConnection(ct, *nt) {
					continue
				}
				r := nt.Road
				step := 1.0 + roadCrossingWait(*nt)
				if r == "busLane" {
					step = 0.55 + roadCrossingWait(*nt)
				} else if r == "highway" {
					step = 0.75 + roadCrossingWait(*nt)
				}
				step += trafficDelay(w, j, "public")
				nd := cur.cost + step
				if prevD, ok := dist[j]; !ok || nd < prevD {
					dist[j] = nd
					prev[j] = cur.node
					h.push(heapEntry{nd, j})
				}
			}
		}
		return nil, 0
	}
	dist := make([]float64, w.CellCount())
	prev := make([]int, w.CellCount())
	for i := range dist {
		dist[i] = math.Inf(1)
		prev[i] = -1
	}
	dist[start] = 0
	prev[start] = start
	h := &routeHeap{}
	h.push(heapEntry{0, start})
	for h.Len() > 0 {
		cur := h.pop()
		if cur.cost > dist[cur.node] {
			continue
		}
		if cur.node == end {
			p := []int{end}
			for prev[p[len(p)-1]] != p[len(p)-1] {
				p = append(p, prev[p[len(p)-1]])
			}
			reverseInts(p)
			brtSteps := 0
			for _, cell := range p {
				if w.Tiles[cell].Road == "busLane" {
					brtSteps++
				}
			}
			ratio := 0.0
			if len(p) > 0 {
				ratio = float64(brtSteps) / float64(len(p))
			}
			return p, ratio
		}
		for _, j := range w.Adjacent(cur.node) {
			r := w.Tiles[j].Road
			if !RoadConnection(w.Tiles[cur.node], w.Tiles[j]) {
				continue
			}
			step := 1.0 + roadCrossingWait(w.Tiles[j])
			if r == "busLane" {
				step = 0.55 + roadCrossingWait(w.Tiles[j])
			} else if r == "highway" {
				step = 0.75 + roadCrossingWait(w.Tiles[j])
			}
			step += trafficDelay(w, j, "public")
			nd := cur.cost + step
			if nd < dist[j] {
				dist[j] = nd
				prev[j] = cur.node
				h.push(heapEntry{nd, j})
			}
		}
	}
	return nil, 0
}

func waterPath(w *World, from, to int) []int {
	anchor := func(at int) int {
		for _, j := range BuildingAdjacent(w, at) {
			if w.TileAt(j).Terrain == "water" {
				return j
			}
		}
		return -1
	}
	start, end := anchor(from), anchor(to)
	if start < 0 || end < 0 {
		return nil
	}
	if w.IsSparse() {
		prev := map[int]int{start: start}
		queue := []int{start}
		for q := 0; q < len(queue); q++ {
			i := queue[q]
			if i == end {
				p := []int{i}
				for prev[p[len(p)-1]] != p[len(p)-1] {
					p = append(p, prev[p[len(p)-1]])
				}
				reverseInts(p)
				return p
			}
			for _, j := range w.Adjacent(i) {
				if _, seen := prev[j]; !seen && w.TileAt(j).Terrain == "water" {
					prev[j] = i
					queue = append(queue, j)
				}
			}
		}
		return nil
	}
	prev := make([]int, w.CellCount())
	for i := range prev {
		prev[i] = -1
	}
	queue := []int{start}
	prev[start] = start
	for q := 0; q < len(queue); q++ {
		i := queue[q]
		if i == end {
			p := []int{i}
			for prev[p[len(p)-1]] != p[len(p)-1] {
				p = append(p, prev[p[len(p)-1]])
			}
			reverseInts(p)
			return p
		}
		for _, j := range w.Adjacent(i) {
			if prev[j] < 0 && w.Tiles[j].Terrain == "water" {
				prev[j] = i
				queue = append(queue, j)
			}
		}
	}
	return nil
}

func reverseInts(a []int) {
	for i, j := 0, len(a)-1; i < j; i, j = i+1, j-1 {
		a[i], a[j] = a[j], a[i]
	}
}
func CompleteLine(w *World, mode string, stations []int) Line {
	sort.Ints(stations)
	id := fmt.Sprintf("%s:%d", mode, stations[0])
	stations = orderedLineStops(w, id, stations)
	config, ok := w.TransitConfig[id]
	if !ok {
		config = LineConfig{1, 1}
	}
	model := modes[mode]
	line := Line{ID: id, Mode: mode, Stations: stations, Legs: []Leg{}, Path: []int{}, Fleet: config.Fleet, Fare: config.Fare, Seats: model.seats, Capacity: config.Fleet * model.seats * 4, OperatingCost: float64(config.Fleet) * model.upkeep, Reliability: model.reliability}
	duration := 0.0
	for i := 1; i < len(stations); i++ {
		p := trackPath(w, stations[i-1], stations[i], mode)
		if len(p) == 0 {
			continue
		}
		line.Legs = append(line.Legs, Leg{stations[i-1], stations[i], p})
		if len(line.Path) == 0 {
			line.Path = append(line.Path, p...)
		} else {
			line.Path = append(line.Path, p[1:]...)
		}
		duration += railLegMinutes(w, p, mode)
	}
	line.Length = len(line.Path)
	line.RoundTripMinutes = math.Max(2, 2*duration)
	if line.Fleet > 0 {
		line.Headway = line.RoundTripMinutes / float64(line.Fleet)
	}
	return line
}

func CompleteBusLine(w *World, stops []int) Line {
	sort.Ints(stops)
	anchor := stops[0]
	id := fmt.Sprintf("bus:%d", anchor)
	stops = orderedLineStops(w, id, stops)
	legs := []Leg{}
	fullPath := []int{}
	brtCells, totalCells := 0, 0
	for i := 1; i < len(stops); i++ {
		p, _ := roadPath(w, stops[i-1], stops[i])
		if len(p) == 0 {
			continue
		}
		legs = append(legs, Leg{stops[i-1], stops[i], p})
		if len(fullPath) == 0 {
			fullPath = append(fullPath, p...)
		} else {
			fullPath = append(fullPath, p[1:]...)
		}
		for _, c := range p {
			totalCells++
			if w.TileAt(c).Road == "busLane" {
				brtCells++
			}
		}
	}
	mode := "bus"
	if totalCells > 0 && float64(brtCells)/float64(totalCells) >= 0.5 {
		mode = "brt"
	}
	// Keep line ID stable as bus:<firstStop> even when promoted to BRT so config, ridership history & highlight never break!
	config, ok := w.TransitConfig[id]
	if !ok {
		if prev, has := w.TransitConfig[fmt.Sprintf("brt:%d", anchor)]; has {
			config = prev
		} else {
			config = LineConfig{1, 1}
		}
	}
	model := modes[mode]
	duration := 0.0
	for _, leg := range legs {
		duration += busLegMinutes(w, leg.Path)
	}
	rel := model.reliability
	if totalCells > 0 {
		rel = round1(80 + 16*(float64(brtCells)/float64(totalCells)))
	}
	line := Line{
		ID:               id,
		Mode:             mode,
		Stations:         stops,
		Legs:             legs,
		Path:             fullPath,
		Length:           len(fullPath),
		Fleet:            config.Fleet,
		Fare:             config.Fare,
		Seats:            model.seats,
		Capacity:         config.Fleet * model.seats * 4,
		OperatingCost:    float64(config.Fleet) * model.upkeep,
		RoundTripMinutes: math.Max(2, 2*duration),
		Reliability:      rel,
	}
	if line.Fleet > 0 {
		line.Headway = line.RoundTripMinutes / float64(line.Fleet)
	}
	return line
}

func CompleteFerryLine(w *World, terminals []int) Line {
	sort.Ints(terminals)
	id := fmt.Sprintf("ferry:%d", terminals[0])
	terminals = orderedLineStops(w, id, terminals)
	config, ok := w.TransitConfig[id]
	if !ok {
		config = LineConfig{1, 1}
	}
	model := modes["ferry"]
	line := Line{ID: id, Mode: "ferry", Stations: terminals, Legs: []Leg{}, Path: []int{}, Fleet: config.Fleet, Fare: config.Fare, Seats: model.seats, Capacity: config.Fleet * model.seats * 4, OperatingCost: float64(config.Fleet) * model.upkeep, Reliability: model.reliability}
	duration := 0.0
	for i := 1; i < len(terminals); i++ {
		p := waterPath(w, terminals[i-1], terminals[i])
		if len(p) == 0 {
			continue
		}
		line.Legs = append(line.Legs, Leg{terminals[i-1], terminals[i], p})
		if len(line.Path) == 0 {
			line.Path = append(line.Path, p...)
		} else {
			line.Path = append(line.Path, p[1:]...)
		}
		duration += float64(maxInt(0, len(p)-1))*model.minutes + 1.5
	}
	line.Length = len(line.Path)
	line.RoundTripMinutes = math.Max(3, 2*duration)
	if line.Fleet > 0 {
		line.Headway = line.RoundTripMinutes / float64(line.Fleet)
	}
	return line
}

var linePattern = regexp.MustCompile(`^(rail|metro|lrt|tram|bus|brt|ferry):[0-9]+$`)

func ConfigureLine(w *World, id string, fleet, fare int) Result {
	if !linePattern.MatchString(id) || fleet < 0 || fleet > 8 || fare < 0 || fare > 10 {
		return failure("Fleet must be 0–8 and fare $0–10.")
	}
	w.TransitConfig[id] = LineConfig{fleet, fare}
	return success("Service updated. Advance a month to measure demand.")
}

type RouteLineStats struct {
	ImmigrationPassengers int    `json:"immigrationPassengers,omitempty"`
	ID                    string `json:"id"`
	Passengers            int    `json:"passengers"`
	Capacity              int    `json:"capacity"`
}
type Journey struct {
	Home    int      `json:"home"`
	Workers int      `json:"workers"`
	Mode    string   `json:"mode"`
	Path    []int    `json:"path"`
	Lines   []string `json:"lines"`
	Minutes float64  `json:"minutes"`
}
type TransportReport struct {
	ImmigrationPasses  map[int]float64  `json:"immigrationPasses,omitempty"`
	CarPasses          map[int]float64  `json:"carPasses,omitempty"`
	PublicPasses       map[int]float64  `json:"publicPasses,omitempty"`
	JobPositions       *int             `json:"jobPositions,omitempty"`
	Requested          int              `json:"requested"`
	Served             int              `json:"served"`
	Unserved           int              `json:"unserved"`
	Walk               int              `json:"walk"`
	Bike               int              `json:"bike"`
	Car                int              `json:"car"`
	Transit            int              `json:"transit"`
	Fares              float64          `json:"fares"`
	OperatingCost      float64          `json:"operatingCost"`
	MeanMinutes        float64          `json:"meanMinutes"`
	WorkersByComponent map[int]int      `json:"workersByComponent"`
	Lines              []RouteLineStats `json:"lines"`
	Journeys           []Journey        `json:"journeys"`
}
type ride struct {
	from, to int
	line     string
	path     []int
}
type routeEdge struct {
	to       int
	cost     float64
	ride     *ride
	boarding string
}
type routeTree struct {
	tileCount           int
	mode                string
	distance            []float64
	parent, destination []int
	rides               []*ride
	boarding            []string
	queue               routeHeap
	nodeStride          int
	tileToNode          map[int]int
	nodeToTile          []int
}

func (t *routeTree) nodeOf(tile int) int {
	if t.tileToNode == nil {
		return tile
	}
	if id, ok := t.tileToNode[tile]; ok {
		return id
	}
	return -1
}

func (t *routeTree) physicalTile(node int) int {
	if t.nodeToTile != nil {
		return t.nodeToTile[node]
	}
	return node
}
type heapEntry struct {
	cost float64
	node int
}
type routeHeap []heapEntry

func (h routeHeap) Len() int { return len(h) }

// Typed heap operations preserve container/heap's cost-only tie order without
// boxing every queue entry through an interface.
func (h *routeHeap) push(v heapEntry) {
	*h = append(*h, v)
	j := len(*h) - 1
	for j > 0 {
		i := (j - 1) / 2
		if !((*h)[j].cost < (*h)[i].cost) {
			break
		}
		(*h)[i], (*h)[j] = (*h)[j], (*h)[i]
		j = i
	}
}
func (h *routeHeap) pop() heapEntry {
	a := *h
	n := len(a) - 1
	a[0], a[n] = a[n], a[0]
	for i := 0; ; {
		j := 2*i + 1
		if j >= n {
			break
		}
		if j+1 < n && a[j+1].cost < a[j].cost {
			j++
		}
		if !(a[j].cost < a[i].cost) {
			break
		}
		a[i], a[j] = a[j], a[i]
		i = j
	}
	v := a[n]
	*h = a[:n]
	return v
}

type employerEntrance struct{ front, component int }
type routeNetwork struct {
	sparse                                bool
	size, tileCount                       int
	tileToNode                            map[int]int
	nodeToTile                            []int
	vehicleLinks, localLinks              []uint8
	vehicleNeighbors, localNeighbors      [][4]int32
	walkCosts, bikeCosts, carCosts, waits []float64
	employers                             []employerEntrance
	edges                                 map[int][]routeEdge
	edgeSlice                             [][]routeEdge
	baseNodes, transitNodes               int
}

func (n *routeNetwork) nodeOf(tile int) int {
	if !n.sparse {
		return tile
	}
	if id, ok := n.tileToNode[tile]; ok {
		return id
	}
	return -1
}

// Infrastructure and service configuration are fixed during one allocation pass.
// Employer eligibility is reapplied on each search; seat quotas stay in PlanTransport.
func newRouteNetwork(w *World, a *Analysis) *routeNetwork {
	var network *routeNetwork
	if w.IsSparse() {
		tileToNode := map[int]int{}
		nodeToTile := []int{}
		w.ForEachActiveTile(func(i int, t *Tile) {
			if IsRoad(t.Road) || ActiveSurface(t.Road) {
				tileToNode[i] = len(nodeToTile)
				nodeToTile = append(nodeToTile, i)
			}
		})
		rc := len(nodeToTile)
		network = &routeNetwork{
			sparse:           true,
			size:             w.Size,
			tileCount:        rc,
			tileToNode:       tileToNode,
			nodeToTile:       nodeToTile,
			vehicleLinks:     make([]uint8, rc),
			localLinks:       make([]uint8, rc),
			vehicleNeighbors: make([][4]int32, rc),
			localNeighbors:   make([][4]int32, rc),
			walkCosts:        make([]float64, rc),
			bikeCosts:        make([]float64, rc),
			carCosts:         make([]float64, rc),
			waits:            make([]float64, rc),
		}
		for u, tileIdx := range nodeToTile {
			t := w.TileAt(tileIdx)
			network.walkCosts[u] = 2
			network.bikeCosts[u] = 1.6
			if t.Road == "avenue" || t.Road == "sharedPath" {
				network.bikeCosts[u] = .5
			}
			network.carCosts[u] = .8
			switch t.Road {
			case "highway":
				network.carCosts[u] = .3
			case "ramp":
				network.carCosts[u] = .65
			case "busLane":
				network.carCosts[u] = 1.2
			}
			network.carCosts[u] += trafficDelay(w, tileIdx, "car")
			network.waits[u] = roadCrossingWait(t)
			network.vehicleNeighbors[u] = [4]int32{-1, -1, -1, -1}
			network.localNeighbors[u] = [4]int32{-1, -1, -1, -1}
			x := tileIdx % w.Size
			for d, delta := range [4]int{-1, 1, -w.Size, w.Size} {
				j := tileIdx + delta
				if !w.validTile(j) || (d == 0 && x == 0) || (d == 1 && x == w.Size-1) {
					continue
				}
				v, ok := tileToNode[j]
				if !ok {
					continue
				}
				nt := w.TileAt(j)
				if RoadConnection(t, nt) {
					network.vehicleLinks[u] |= 1 << d
					network.vehicleNeighbors[u][d] = int32(v)
				}
				if ActiveSurface(t.Road) && ActiveSurface(nt.Road) {
					network.localLinks[u] |= 1 << d
					network.localNeighbors[u][d] = int32(v)
				}
			}
		}
		seenFront := make([]int32, rc)
		for i := range seenFront {
			seenFront[i] = -1
		}
		w.ForEachActiveTile(func(i int, t *Tile) {
			st := a.Status[i]
			if st != nil && st.Active && BuildingJobs(w, *t) > 0 {
				comp := int32(st.Component)
				for _, f := range BuildingAdjacent(w, i) {
					if nt := w.TilePtr(f); nt != nil && Front(nt.Road) {
						fn, ok := tileToNode[f]
						if !ok {
							continue
						}
						if seenFront[fn] == comp {
							continue
						}
						if seenFront[fn] < 0 {
							seenFront[fn] = comp
						}
						network.employers = append(network.employers, employerEntrance{fn, st.Component})
					}
				}
			}
		})
	} else {
		network = &routeNetwork{size: w.Size, tileCount: w.CellCount(), vehicleLinks: make([]uint8, w.CellCount()), localLinks: make([]uint8, w.CellCount()), walkCosts: make([]float64, w.CellCount()), bikeCosts: make([]float64, w.CellCount()), carCosts: make([]float64, w.CellCount()), waits: make([]float64, w.CellCount())}
		seenFront := make([]int32, w.CellCount())
		for i := range seenFront {
			seenFront[i] = -1
		}
		for i, t := range w.Tiles {
			network.walkCosts[i] = 2
			network.bikeCosts[i] = 1.6
			if t.Road == "avenue" || t.Road == "sharedPath" {
				network.bikeCosts[i] = .5
			}
			network.carCosts[i] = .8
			switch t.Road {
			case "highway":
				network.carCosts[i] = .3
			case "ramp":
				network.carCosts[i] = .65
			case "busLane":
				network.carCosts[i] = 1.2
			}
			network.carCosts[i] += trafficDelay(w, i, "car")
			network.waits[i] = roadCrossingWait(t)
			// Match Adjacent's left/right/up/down order when shortest-path costs tie.
			for d, delta := range [4]int{-1, 1, -w.Size, w.Size} {
				j := i + delta
				if !w.validTile(j) || (d == 0 && i%w.Size == 0) || (d == 1 && i%w.Size == w.Size-1) {
					continue
				}
				if RoadConnection(t, w.Tiles[j]) {
					network.vehicleLinks[i] |= 1 << d
				}
				if ActiveSurface(t.Road) && ActiveSurface(w.Tiles[j].Road) {
					network.localLinks[i] |= 1 << d
				}
			}
			st := a.Status[i]
			if st != nil && st.Active && BuildingJobs(w, t) > 0 {
				comp := int32(st.Component)
				for _, f := range BuildingAdjacent(w, i) {
					if Front(w.Tiles[f].Road) {
						// A frontage road tile belongs to one road component; deduplicating
						// repeated (front, component) pairs preserves exact seed order.
						if seenFront[f] == comp {
							continue
						}
						if seenFront[f] < 0 {
							seenFront[f] = comp
						}
						network.employers = append(network.employers, employerEntrance{f, st.Component})
					}
				}
			}
		}
	}
	stationIDs := []int{}
	nodes := map[int]int{}
	for _, l := range a.Lines {
		for _, s := range l.Stations {
			if _, ok := nodes[s]; !ok {
				nodes[s] = network.tileCount + len(stationIDs)
				stationIDs = append(stationIDs, s)
			}
		}
	}
	network.baseNodes = network.tileCount + len(stationIDs)
	nextNode := network.baseNodes
	edges := map[int][]routeEdge{}
	add := func(from, to int, cost float64, r *ride, boarding string) {
		edges[to] = append(edges[to], routeEdge{from, cost, r, boarding})
	}
	for _, s := range stationIDs {
		for _, front := range BuildingAdjacent(w, s) {
			if ActiveSurface(w.TileAt(front).Road) {
				if fn := network.nodeOf(front); fn >= 0 {
					add(nodes[s], fn, 1, nil, "")
					add(fn, nodes[s], 1, nil, "")
				}
			}
		}
	}
	for _, l := range a.Lines {
		if l.Fleet == 0 {
			continue
		}
		onboard := map[int]int{}
		for _, s := range l.Stations {
			onboard[s] = nextNode
			nextNode++
			add(nodes[s], onboard[s], l.Headway/2+float64(l.Fare)*.5, nil, l.ID)
			add(onboard[s], nodes[s], 0, nil, "")
		}
		for _, leg := range l.Legs {
			cost := 0.0
			if l.Mode == "bus" || l.Mode == "brt" {
				cost = busLegMinutes(w, leg.Path)
			} else if l.Mode == "ferry" {
				cost = float64(maxInt(0, len(leg.Path)-1))*modes[l.Mode].minutes + 1
			} else {
				cost = railLegMinutes(w, leg.Path, l.Mode)
			}
			add(onboard[leg.From], onboard[leg.To], cost, &ride{line: l.ID, path: leg.Path, from: leg.From, to: leg.To}, "")
			reversed := append([]int{}, leg.Path...)
			reverseInts(reversed)
			add(onboard[leg.To], onboard[leg.From], cost, &ride{line: l.ID, path: reversed, from: leg.To, to: leg.From}, "")
		}
	}

	network.edges = edges
	network.transitNodes = nextNode
	if len(edges) > 0 {
		network.edgeSlice = make([][]routeEdge, nextNode)
		for k, v := range edges {
			network.edgeSlice[k] = v
		}
	}
	return network
}
func makeRouteTree(w *World, a *Analysis, mode string, openJobs []int) routeTree {
	return makeRouteTreeInNetwork(newRouteNetwork(w, a), mode, openJobs, routeTree{})
}
func makeRouteTreeInNetwork(network *routeNetwork, mode string, openJobs []int, tree routeTree) routeTree {
	nextNode := network.baseNodes
	links, steps := network.localLinks, network.walkCosts
	neighbors := network.localNeighbors
	seedCost := 1.0
	var edgeSlice [][]routeEdge
	switch mode {
	case "walk":
		nextNode = network.transitNodes
		edgeSlice = network.edgeSlice
	case "bike":
		steps = network.bikeCosts
		seedCost = 2
	case "car":
		links = network.vehicleLinks
		neighbors = network.vehicleNeighbors
		steps = network.carCosts
		seedCost = 6
	}
	hasEdges := len(edgeSlice) > 0
	tree.tileCount = network.tileCount
	tree.mode = mode
	tree.nodeStride = 0
	tree.tileToNode = network.tileToNode
	tree.nodeToTile = network.nodeToTile
	tree.distance = resizeBuffer(tree.distance, nextNode)
	tree.parent = resizeBuffer(tree.parent, nextNode)
	tree.destination = resizeBuffer(tree.destination, nextNode)
	dist, parent, dest := tree.distance, tree.parent, tree.destination
	inf := math.Inf(1)
	for i := range dist {
		dist[i] = inf
		parent[i] = -1
		dest[i] = -1
	}
	if hasEdges {
		tree.rides = resizeBuffer(tree.rides, nextNode)
		tree.boarding = resizeBuffer(tree.boarding, nextNode)
		clear(tree.rides)
		clear(tree.boarding)
	} else {
		tree.rides = nil
		tree.boarding = nil
	}
	h := tree.queue[:0]
	for _, entrance := range network.employers {
		if openJobs != nil && (entrance.component < 0 || openJobs[entrance.component] <= 0) {
			continue
		}
		f := entrance.front
		if seedCost < dist[f] {
			dist[f] = seedCost
			dest[f] = entrance.component
			h.push(heapEntry{seedCost, f})
		}
	}
	tileCount := network.tileCount
	waits := network.waits
	sparse := network.sparse
	deltas := [4]int{-1, 1, -network.size, network.size}
	if !hasEdges {
		for h.Len() > 0 {
			entry := h.pop()
			i, cost := entry.node, entry.cost
			if cost != dist[i] {
				continue
			}
			mask := links[i]
			if mask == 0 {
				continue
			}
			base := steps[i] + waits[i]
			di := dest[i]
			for d := 0; d < 4; d++ {
				if mask&(1<<d) == 0 {
					continue
				}
				var j int
				if sparse {
					j = int(neighbors[i][d])
				} else {
					j = i + deltas[d]
				}
				value := cost + (base+steps[j]+waits[j])*0.5
				if value < dist[j] {
					dist[j] = value
					parent[j] = i
					dest[j] = di
					h.push(heapEntry{value, j})
				}
			}
		}
	} else {
		rides, boarding := tree.rides, tree.boarding
		for h.Len() > 0 {
			entry := h.pop()
			i, cost := entry.node, entry.cost
			if cost != dist[i] {
				continue
			}
			di := dest[i]
			if i < tileCount {
				if mask := links[i]; mask != 0 {
					base := steps[i] + waits[i]
					for d := 0; d < 4; d++ {
						if mask&(1<<d) == 0 {
							continue
						}
						var j int
						if sparse {
							j = int(neighbors[i][d])
						} else {
							j = i + deltas[d]
						}
						value := cost + (base+steps[j]+waits[j])*0.5
						if value < dist[j] {
							dist[j] = value
							parent[j] = i
							dest[j] = di
							rides[j] = nil
							boarding[j] = ""
							h.push(heapEntry{value, j})
						}
					}
				}
			}
			for _, e := range edgeSlice[i] {
				value := cost + e.cost
				if value < dist[e.to] {
					dist[e.to] = value
					parent[e.to] = i
					dest[e.to] = di
					rides[e.to] = e.ride
					boarding[e.to] = e.boarding
					h.push(heapEntry{value, e.to})
				}
			}
		}
	}
	tree.queue = h
	return tree
}
func traceJourney(tree *routeTree, front int) ([]int, []string, []string) {
	return traceJourneyInto(tree, front, true, nil)
}
func traceJourneyInto(tree *routeTree, front int, needPath bool, pathBuf []int) ([]int, []string, []string) {
	hasTransit := len(tree.rides) > 0 || len(tree.boarding) > 0
	if !hasTransit {
		if !needPath {
			return nil, nil, nil
		}
		path := pathBuf[:0]
		cursor := front
		stride, tileCount := tree.nodeStride, tree.tileCount
		parent := tree.parent
		nodeToTile := tree.nodeToTile
		for limit := len(parent); cursor >= 0 && limit > 0; limit-- {
			physical := cursor
			if stride > 0 {
				physical = cursor % stride
			}
			if physical < tileCount {
				if nodeToTile != nil {
					path = append(path, nodeToTile[physical])
				} else {
					path = append(path, physical)
				}
			}
			cursor = parent[cursor]
		}
		return path, nil, nil
	}
	path := pathBuf[:0]
	var lines, boardings []string
	var seen map[string]bool
	cursor := front
	nodeToTile := tree.nodeToTile
	for limit := len(tree.parent); cursor >= 0 && limit > 0; limit-- {
		physical := cursor
		if tree.nodeStride > 0 {
			physical = cursor % tree.nodeStride
		}
		if needPath && physical < tree.tileCount {
			if nodeToTile != nil {
				path = append(path, nodeToTile[physical])
			} else {
				path = append(path, physical)
			}
		}
		if len(tree.boarding) > 0 && tree.boarding[cursor] != "" {
			boardings = append(boardings, tree.boarding[cursor])
		}
		if len(tree.rides) > 0 {
			if r := tree.rides[cursor]; r != nil {
				if seen == nil {
					seen = map[string]bool{}
				}
				if !seen[r.line] {
					seen[r.line] = true
					lines = append(lines, r.line)
				}
				if needPath {
					path = append(path, r.path...)
				}
			}
		}
		cursor = tree.parent[cursor]
	}
	return path, lines, boardings
}

// One monthly pass has fixed infrastructure, service settings and analysis.
// Population and seat reservations may change; each allocation keeps its own
// job/seat searches while sharing only this immutable infrastructure graph
// and the initial full-job route trees.
type transportWorkspace struct {
	world           *World
	analysis        *Analysis
	network         *routeNetwork
	initialTrees    [3]routeTree
	hasInitialTrees bool
}

func PlanTransport(w *World, a *Analysis, growth bool, immigration ...map[string]int) (*TransportReport, map[int]int) {
	var booked map[string]int
	if len(immigration) > 0 {
		booked = immigration[0]
	}
	return planTransport(w, a, growth, booked, nil)
}
func planTransport(w *World, a *Analysis, growth bool, booked map[string]int, workspace *transportWorkspace) (*TransportReport, map[int]int) {
	jobs := make([]int, len(a.Groups))
	hasJobs := false
	for i, g := range a.Groups {
		jobs[i] = g.Jobs
		hasJobs = hasJobs || g.Jobs > 0
	}
	slots, lineIndex := map[string]int{}, map[string]int{}
	positions := a.Jobs
	r := &TransportReport{JobPositions: &positions, WorkersByComponent: map[int]int{}, Lines: []RouteLineStats{}, Journeys: []Journey{}}
	for i, l := range a.Lines {
		reserved := minInt(l.Capacity*2, maxInt(0, booked[l.ID]))
		slots[l.ID] = l.Capacity*2 - reserved
		lineIndex[l.ID] = i
		r.OperatingCost += l.OperatingCost
		r.Lines = append(r.Lines, RouteLineStats{ID: l.ID, Passengers: reserved, ImmigrationPassengers: reserved, Capacity: l.Capacity * 2})
	}
	if !growth {
		r.CarPasses = map[int]float64{}
		r.PublicPasses = map[int]float64{}
		for _, l := range a.Lines {
			if l.Fleet > 0 && (l.Mode == "bus" || l.Mode == "brt" || l.Mode == "tram") {
				for _, cell := range l.Path {
					r.PublicPasses[cell] += float64(l.Fleet * 8)
				}
			}
		}
	}
	homes := []int{}
	w.ForEachActiveTile(func(i int, t *Tile) {
		if t.Building == "home" && a.Status[i] != nil {
			homes = append(homes, i)
		}
	})
	supported := map[int]int{}
	if len(homes) == 0 || !hasJobs {
		for _, i := range homes {
			r.Requested += (w.TileAt(i).Pop + 1) / 2
		}
		r.Unserved = r.Requested
		return r, supported
	}
	if workspace == nil {
		workspace = &transportWorkspace{}
	}
	if workspace.world != w || workspace.analysis != a {
		*workspace = transportWorkspace{world: w, analysis: a, network: newRouteNetwork(w, a)}
	}
	network := workspace.network
	treeModes := [3]string{"walk", "bike", "car"}
	buildTreeSet := func(dst *[3]routeTree) {
		if network.tileCount >= 4096 {
			var wg sync.WaitGroup
			wg.Add(3)
			for i := 0; i < 3; i++ {
				go func(idx int) {
					defer wg.Done()
					dst[idx] = makeRouteTreeInNetwork(network, treeModes[idx], jobs, dst[idx])
				}(i)
			}
			wg.Wait()
		} else {
			for i := 0; i < 3; i++ {
				dst[i] = makeRouteTreeInNetwork(network, treeModes[i], jobs, dst[i])
			}
		}
	}
	hasRemainingJobs := func() bool {
		for _, j := range jobs {
			if j > 0 {
				return true
			}
		}
		return false
	}
	if !workspace.hasInitialTrees {
		buildTreeSet(&workspace.initialTrees)
		workspace.hasInitialTrees = true
	}
	var rebuiltTrees [3]routeTree
	trees := [3]*routeTree{&workspace.initialTrees[0], &workspace.initialTrees[1], &workspace.initialTrees[2]}
	buildTrees := func() {
		buildTreeSet(&rebuiltTrees)
		trees = [3]*routeTree{&rebuiltTrees[0], &rebuiltTrees[1], &rebuiltTrees[2]}
	}
	sort.SliceStable(homes, func(i, j int) bool {
		pi, pj := w.TileAt(homes[i]).Pop, w.TileAt(homes[j]).Pop
		if pi == pj {
			return homes[i] < homes[j]
		}
		return pi > pj
	})
	weightedTime := 0.0
	type option struct {
		tree  int
		front int
		time  float64
	}
	var optBuf [12]option
	var pathBuf []int
	passes := 1
	if growth {
		passes = 2
	}
	for pass := 0; pass < passes; pass++ {
		for _, i := range homes {
			st := a.Status[i]
			pop := w.TileAt(i).Pop
			capacity := HomeCapacity(w, a, i)
			workers := (pop + 1) / 2
			if growth && pass == 1 {
				if supported[i] < pop {
					continue
				}
				workers = minInt(2, maxInt(0, (capacity-pop+1)/2))
			}
			r.Requested += workers
			remaining, served := workers, 0
			for attempt := 0; remaining > 0 && attempt < len(a.Groups)+1; attempt++ {
				options := optBuf[:0]
				if st.Active {
					for ti := 0; ti < 3; ti++ {
						dist := trees[ti].distance
						for _, f := range w.Adjacent(i) {
							if nt := w.TilePtr(f); nt != nil && Front(nt.Road) {
								fn := trees[ti].nodeOf(f)
								if fn >= 0 && finite(dist[fn]) {
									options = append(options, option{ti, fn, dist[fn] + 1})
								}
							}
						}
					}
				}
				// Stable insertion sort on <=12 options avoids slice/reflect allocations.
				for k := 1; k < len(options); k++ {
					cur := options[k]
					m := k - 1
					for m >= 0 && cur.time < options[m].time {
						options[m+1] = options[m]
						m--
					}
					options[m+1] = cur
				}
				exhaustedHit := false
				progress := false
				for _, o := range options {
					if remaining == 0 {
						break
					}
					tree := trees[o.tree]
					dest := tree.destination[o.front]
					if dest < 0 {
						continue
					}
					if jobs[dest] == 0 {
						exhaustedHit = true
						continue
					}
					needPath := !growth && (tree.mode == "car" || len(r.Journeys) < 120)
					path, lines, boardings := traceJourneyInto(tree, o.front, needPath, pathBuf)
					if needPath {
						pathBuf = path
					}
					available := remaining
					var usage map[string]int
					var order []string
					if len(boardings) > 0 {
						usage = make(map[string]int, len(boardings))
						order = make([]string, 0, len(boardings))
						for _, id := range boardings {
							if usage[id] == 0 {
								order = append(order, id)
							}
							usage[id]++
						}
						for _, id := range order {
							available = minInt(available, slots[id]/(2*usage[id]))
						}
					}
					count := minInt(remaining, minInt(jobs[dest], available))
					if count == 0 {
						continue
					}
					jobs[dest] -= count
					if jobs[dest] == 0 {
						exhaustedHit = true
					}
					r.WorkersByComponent[dest] += count
					remaining -= count
					served += count
					progress = true
					mode := tree.mode
					if len(lines) > 0 {
						mode = "transit"
					}
					switch mode {
					case "walk":
						r.Walk += count
					case "bike":
						r.Bike += count
					case "car":
						r.Car += count
					case "transit":
						r.Transit += count
					}
					minutes := o.time
					for _, id := range boardings {
						minutes -= float64(a.Lines[lineIndex[id]].Fare) * .5
					}
					weightedTime += minutes * float64(count)
					for _, id := range order {
						n := usage[id]
						slots[id] -= count * 2 * n
						r.Lines[lineIndex[id]].Passengers += count * 2 * n
						r.Fares += float64(count * 2 * n * a.Lines[lineIndex[id]].Fare)
					}
					if !growth && mode == "car" {
						for _, cell := range path {
							r.CarPasses[cell] += float64(count * 2)
						}
					}
					if !growth && len(r.Journeys) < 120 {
						jp := path
						if len(jp) > 2048 {
							jp = jp[:2048]
						}
						jpCopy := make([]int, len(jp))
						copy(jpCopy, jp)
						if lines == nil {
							lines = []string{}
						}
						r.Journeys = append(r.Journeys, Journey{i, count, mode, jpCopy, lines, minutes})
					}
				}
				if remaining > 0 && exhaustedHit && hasRemainingJobs() {
					buildTrees()
					continue
				}
				if !progress {
					break
				}
			}
			r.Served += served
			r.Unserved += remaining
			supported[i] += served * 2
		}
	}
	if r.Served > 0 {
		r.MeanMinutes = weightedTime / float64(r.Served)
	}
	return r, supported
}

// Retain the saved relative order of available stops; newly available stops
// append in default grid order. Outages do not erase the player's preference.
func orderedLineStops(w *World, id string, available []int) []int {
	preference := w.LineOrders[id]
	if len(preference) == 0 {
		return available
	}
	remaining := make(map[int]bool, len(available))
	for _, stop := range available {
		remaining[stop] = true
	}
	result := make([]int, 0, len(available))
	for _, stop := range preference {
		if remaining[stop] {
			result = append(result, stop)
			delete(remaining, stop)
		}
	}
	for _, stop := range available {
		if remaining[stop] {
			result = append(result, stop)
			delete(remaining, stop)
		}
	}
	return result
}

func ConfigureLineOrder(w *World, id string, stops []int) Result {
	for _, line := range Analyze(w).Lines {
		if line.ID != id {
			continue
		}
		if len(stops) == 0 {
			delete(w.LineOrders, id)
			return success("Automatic stop order restored.")
		}
		if len(stops) != len(line.Stations) {
			return failure("Include every currently available stop exactly once.")
		}
		remaining := make(map[int]bool, len(line.Stations))
		for _, stop := range line.Stations {
			remaining[stop] = true
		}
		for _, stop := range stops {
			if !remaining[stop] {
				return failure("Include every currently available stop exactly once.")
			}
			delete(remaining, stop)
		}
		if w.LineOrders == nil {
			w.LineOrders = map[string][]int{}
		}
		w.LineOrders[id] = append([]int{}, stops...)
		return success("Stop order updated. Review round-trip time and compare home commutes; advance a month to measure rides.")
	}
	return failure("This service is unavailable. Restore its stops and connections before editing the order.")
}
