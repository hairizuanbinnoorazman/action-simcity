package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

type immigrationTransitRoute struct {
	path             []int
	stops            []int
	lines, boardings []string
	minutes          float64
}
type immigrationTransit struct {
	w                 *World
	network           *routeNetwork
	trees             map[int]routeTree
	order             []int
	a                 *Analysis
	diagnostic        *immigrationTransit
	checkedSuspended  bool
	entryLabels       []int
	sparseEntryLabels map[int]int
	entryComponents   map[int]bool
	frontages         map[int][]int
	seats             map[string]int
	fares             map[string]int
}

func (t *immigrationTransit) entryLabel(i int) int {
	if t.entryLabels != nil {
		return t.entryLabels[i]
	}
	if t.sparseEntryLabels != nil {
		if c, ok := t.sparseEntryLabels[i]; ok {
			return c
		}
	}
	return -1
}

func newImmigrationTransit(w *World, a *Analysis, demand []*TransportReport) *immigrationTransit {
	t := &immigrationTransit{w: w, a: a, trees: map[int]routeTree{}, entryComponents: map[int]bool{}, frontages: map[int][]int{}, seats: map[string]int{}, fares: map[string]int{}}
	// Paths may connect walking catchments without connecting vehicle districts.
	t.entryLabels = a.RoadLabels
	t.sparseEntryLabels = a.SparseRoadLabels
	hasShared := false
	w.ForEachActiveTile(func(_ int, tile *Tile) {
		if tile.Road == "sharedPath" {
			hasShared = true
		}
	})
	if hasShared {
		if w.IsSparse() {
			t.entryLabels = nil
			t.sparseEntryLabels, _ = sparseComponentsWithEdges(w, func(tile *Tile) bool { return ActiveSurface(tile.Road) }, nil)
		} else {
			t.entryLabels, _ = Components(w, func(tile *Tile) bool { return ActiveSurface(tile.Road) })
		}
	}
	active := false
	for _, l := range a.Lines {
		t.seats[l.ID] = l.Capacity * 2
		t.fares[l.ID] = l.Fare
		if l.Fleet > 0 && len(l.Legs) > 0 {
			active = true
			for _, station := range l.Stations {
				for _, front := range BuildingAdjacent(w, station) {
					if ActiveSurface(w.TileAt(front).Road) {
						t.entryComponents[t.entryLabel(front)] = true
					}
				}
			}
		}
	}
	if len(demand) > 0 && demand[0] != nil {
		for _, l := range demand[0].Lines {
			t.seats[l.ID] = maxInt(0, t.seats[l.ID]-l.Passengers)
		}
	}
	if active {
		t.network = newRouteNetwork(w, a)
		// Worker trees search backwards from employers. Arrival trees search
		// forwards from gateways, preserving boarding direction and ride paths.
		forward := map[int][]routeEdge{}
		nodes := make([]int, 0, len(t.network.edges))
		for node := range t.network.edges {
			nodes = append(nodes, node)
		}
		sort.Ints(nodes)
		for _, to := range nodes {
			edges := t.network.edges[to]
			for _, edge := range edges {
				from := edge.to
				edge.to = to
				forward[from] = append(forward[from], edge)
			}
		}
		t.network.edges = forward
	}
	return t
}

// Require a real ride: walking access/egress is allowed, but a long walk is not
// relabeled as public transport. Gateway-rooted searches share commuter edges.
func (t *immigrationTransit) route(g PassengerGateway, home int) (immigrationTransitRoute, bool) {
	if t.network == nil {
		return immigrationTransitRoute{}, false
	}
	fronts := g.Cells
	if g.Kind != "roadCheckpoint" {
		fronts = t.frontage(g.Anchor)
	}
	canBoard := false
	for _, front := range fronts {
		if Front(t.w.TileAt(front).Road) && t.entryComponents[t.entryLabel(front)] {
			canBoard = true
			break
		}
	}
	canAlight := false
	for _, front := range t.frontage(home) {
		if t.entryComponents[t.entryLabel(front)] {
			canAlight = true
			break
		}
	}
	if !canBoard || !canAlight {
		return immigrationTransitRoute{}, false
	}
	tree, exists := t.trees[g.Anchor]
	if !exists {
		network := *t.network
		network.employers = []employerEntrance{}
		for _, front := range fronts {
			if Front(t.w.TileAt(front).Road) {
				if fn := network.nodeOf(front); fn >= 0 {
					network.employers = append(network.employers, employerEntrance{fn, 0})
				}
			}
		}
		if len(network.employers) == 0 {
			return immigrationTransitRoute{}, false
		}
		tree = requiredTransitTree(&network, []int{1})
		// Keep memory bounded even for cities with many separate border crossings.
		if len(t.order) == 8 {
			delete(t.trees, t.order[0])
			t.order = t.order[1:]
		}
		t.order = append(t.order, g.Anchor)
		t.trees[g.Anchor] = tree
	}
	best := -1
	for _, front := range t.frontage(home) {
		fn := tree.nodeOf(front)
		if fn >= 0 && finite(tree.distance[fn]) && (best < 0 || tree.distance[fn] < tree.distance[best]) {
			best = fn
		}
	}
	if best < 0 {
		return immigrationTransitRoute{}, false
	}
	// Parent pointers run home->gateway; reverse segment order while preserving
	// each ride's forward infrastructure path and boarding/alighting metadata.
	segments := [][]int{}
	rides := []*ride{}
	boardings := []string{}
	for cursor, limit := best, len(tree.parent); cursor >= 0 && limit > 0; limit-- {
		physical := cursor % tree.nodeStride
		if physical < tree.tileCount {
			segments = append(segments, []int{tree.physicalTile(physical)})
		}
		if id := tree.boarding[cursor]; id != "" {
			boardings = append(boardings, id)
		}
		if r := tree.rides[cursor]; r != nil {
			segments = append(segments, r.path)
			rides = append(rides, r)
		}
		cursor = tree.parent[cursor]
	}
	path, stops := []int{}, []int{}
	for k := len(segments) - 1; k >= 0; k-- {
		path = append(path, segments[k]...)
	}
	for k := len(rides) - 1; k >= 0; k-- {
		r := rides[k]
		if len(stops) == 0 || stops[len(stops)-1] != r.from {
			stops = append(stops, r.from)
		}
		if stops[len(stops)-1] != r.to {
			stops = append(stops, r.to)
		}
	}
	lines := []string{}
	seen := map[string]bool{}
	for left, right := 0, len(boardings)-1; left < right; left, right = left+1, right-1 {
		boardings[left], boardings[right] = boardings[right], boardings[left]
	}
	minutes := tree.distance[best] + 1
	for _, id := range boardings {
		minutes -= float64(t.fares[id]) * .5
		if !seen[id] {
			lines = append(lines, id)
			seen[id] = true
		}
	}
	if len(lines) == 0 || len(rides) == 0 {
		return immigrationTransitRoute{}, false
	}
	return immigrationTransitRoute{path: path, stops: stops, lines: lines, boardings: boardings, minutes: math.Max(0, minutes)}, true
}

func (t *immigrationTransit) available(route immigrationTransitRoute, n int, used map[string]int) int {
	counts := map[string]int{}
	for _, id := range route.boardings {
		counts[id]++
	}
	for id, count := range counts {
		n = minInt(n, maxInt(0, t.seats[id]-used[id])/count)
	}
	return n
}
func immigrationRoadAllowance(w *World, path []int, used map[int]float64, n int) int {
	if len(path) == 0 {
		return 0
	}
	available := math.Inf(1)
	for _, cell := range path {
		capacity, reserved := roadTrafficCapacity(w.TileAt(cell))
		backlog := 0.0
		if w.Traffic != nil {
			load := w.Traffic.Queues[cell].Load
			backlog = load.Cars + 3*load.Freight + math.Max(0, 2*load.Public-reserved)
		}
		available = math.Min(available, math.Floor(math.Max(0, capacity-backlog-used[cell])+1e-9))
	}
	return minInt(n, int(available)*2)
}

// Diagnose a suspended link with a separate read-only network. This never
// enables service or grants seats in the authoritative allocation.
func (t *immigrationTransit) suspendedCause(gateways []PassengerGateway, home int) (string, string) {
	if !t.checkedSuspended {
		t.checkedSuspended = true
		a := *t.a
		a.Lines = append([]Line{}, t.a.Lines...)
		changed := false
		for k := range a.Lines {
			if a.Lines[k].Fleet == 0 {
				a.Lines[k].Fleet = 1
				a.Lines[k].Headway = math.Max(1, a.Lines[k].RoundTripMinutes)
				changed = true
			}
		}
		if changed {
			t.diagnostic = newImmigrationTransit(t.w, &a, nil)
		}
	}
	if t.diagnostic == nil {
		return "", ""
	}
	for _, g := range gateways {
		if !g.Eligible {
			continue
		}
		route, ok := t.diagnostic.route(g, home)
		if !ok {
			continue
		}
		for _, id := range route.boardings {
			for _, line := range t.a.Lines {
				if line.ID == id && line.Fleet == 0 && len(line.Stations) > 0 {
					return fmt.Sprintf("Onward %s at (%d,%d) is suspended (fleet 0); restore its service", strings.ToUpper(line.Mode), line.Stations[0]%t.w.Size, line.Stations[0]/t.w.Size), id
				}
			}
		}
	}
	return "", ""
}

func (t *immigrationTransit) frontage(at int) []int {
	if fronts, ok := t.frontages[at]; ok {
		return fronts
	}
	fronts := goodsEntrances(t.w, at)
	t.frontages[at] = fronts
	return fronts
}
