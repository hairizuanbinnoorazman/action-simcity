package main

import (
	"container/heap"
	"fmt"
	"math"
	"regexp"
	"sort"
)

type modeSpec struct {
	minutes float64
	seats   int
	upkeep  float64
}

var modes = map[string]modeSpec{"rail": {.15, 100, 24}, "metro": {.2, 160, 30}, "lrt": {.3, 60, 16}, "tram": {.5, 30, 10}}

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
}

func trackPath(w *World, from, to int, mode string) []int {
	anchor := func(at int) int {
		for _, j := range append([]int{at}, Adjacent(at)...) {
			if w.Tiles[j].Track == Key(mode) {
				return j
			}
		}
		return -1
	}
	start, end := anchor(from), anchor(to)
	if start < 0 || end < 0 {
		return nil
	}
	prev := make([]int, Count)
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
		for _, j := range Adjacent(i) {
			if prev[j] < 0 && w.Tiles[j].Track == Key(mode) {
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
	config, ok := w.TransitConfig[id]
	if !ok {
		config = LineConfig{1, 1}
	}
	model := modes[mode]
	line := Line{ID: id, Mode: mode, Stations: stations, Legs: []Leg{}, Path: []int{}, Fleet: config.Fleet, Fare: config.Fare, Seats: model.seats, Capacity: config.Fleet * model.seats * 4, OperatingCost: float64(config.Fleet) * model.upkeep}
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
		duration += float64(maxInt(0, len(p)-1))*model.minutes + 1
	}
	line.Length = len(line.Path)
	line.RoundTripMinutes = math.Max(2, 2*duration)
	if line.Fleet > 0 {
		line.Headway = line.RoundTripMinutes / float64(line.Fleet)
	}
	return line
}

var linePattern = regexp.MustCompile(`^(rail|metro|lrt|tram):[0-9]+$`)

func ConfigureLine(w *World, id string, fleet, fare int) Result {
	if !linePattern.MatchString(id) || fleet < 0 || fleet > 8 || fare < 0 || fare > 10 {
		return failure("Fleet must be 0–8 and fare $0–10.")
	}
	w.TransitConfig[id] = LineConfig{fleet, fare}
	return success("Service updated. Advance a month to measure demand.")
}

type RouteLineStats struct {
	ID         string `json:"id"`
	Passengers int    `json:"passengers"`
	Capacity   int    `json:"capacity"`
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
	line string
	path []int
}
type routeEdge struct {
	to       int
	cost     float64
	ride     *ride
	boarding string
}
type routeTree struct {
	mode                string
	distance            []float64
	parent, destination []int
	rides               []*ride
	boarding            []string
}
type heapEntry struct {
	cost float64
	node int
}
type routeHeap []heapEntry

func (h routeHeap) Len() int           { return len(h) }
func (h routeHeap) Less(i, j int) bool { return h[i].cost < h[j].cost }
func (h routeHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *routeHeap) Push(v any)        { *h = append(*h, v.(heapEntry)) }
func (h *routeHeap) Pop() any          { a := *h; n := len(a); v := a[n-1]; *h = a[:n-1]; return v }
func makeRouteTree(w *World, a *Analysis, mode string) routeTree {
	stationIDs := []int{}
	nodes := map[int]int{}
	for _, l := range a.Lines {
		for _, s := range l.Stations {
			if _, ok := nodes[s]; !ok {
				nodes[s] = Count + len(stationIDs)
				stationIDs = append(stationIDs, s)
			}
		}
	}
	nextNode := Count + len(stationIDs)
	edges := map[int][]routeEdge{}
	add := func(from, to int, cost float64, r *ride, boarding string) {
		edges[to] = append(edges[to], routeEdge{from, cost, r, boarding})
	}
	if mode == "walk" {
		for _, s := range stationIDs {
			for _, front := range Adjacent(s) {
				if Front(w.Tiles[front].Road) {
					add(nodes[s], front, 1, nil, "")
					add(front, nodes[s], 1, nil, "")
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
				cost := float64(maxInt(0, len(leg.Path)-1))*modes[l.Mode].minutes + 1
				add(onboard[leg.From], onboard[leg.To], cost, &ride{l.ID, leg.Path}, "")
				reversed := append([]int{}, leg.Path...)
				reverseInts(reversed)
				add(onboard[leg.To], onboard[leg.From], cost, &ride{l.ID, reversed}, "")
			}
		}
	}
	tree := routeTree{mode: mode, distance: make([]float64, nextNode), parent: make([]int, nextNode), destination: make([]int, nextNode), rides: make([]*ride, nextNode), boarding: make([]string, nextNode)}
	for i := range tree.distance {
		tree.distance[i] = math.Inf(1)
		tree.parent[i] = -1
		tree.destination[i] = -1
	}
	h := &routeHeap{}
	heap.Init(h)
	for i, t := range w.Tiles {
		st := a.Status[i]
		if st == nil || !st.Active || JobCount(w, string(t.Building)) == 0 {
			continue
		}
		for _, f := range Adjacent(i) {
			if !Front(w.Tiles[f].Road) {
				continue
			}
			cost := 1.0
			if mode == "car" {
				cost = 6
			}
			if mode == "bike" {
				cost = 2
			}
			if cost < tree.distance[f] {
				tree.distance[f] = cost
				tree.destination[f] = st.Component
				heap.Push(h, heapEntry{cost, f})
			}
		}
	}
	roadCost := func(k Key) float64 {
		if mode == "car" {
			if k == "highway" {
				return .3
			}
			return .8
		}
		if mode == "bike" {
			if k == "avenue" {
				return .5
			}
			return 1.6
		}
		return 2
	}
	for h.Len() > 0 {
		entry := heap.Pop(h).(heapEntry)
		i, cost := entry.node, entry.cost
		if cost != tree.distance[i] {
			continue
		}
		next := []routeEdge{}
		if i < Count {
			for _, j := range Adjacent(i) {
				if IsRoad(w.Tiles[j].Road) && (mode == "car" || w.Tiles[j].Road != "highway") {
					next = append(next, routeEdge{to: j, cost: (roadCost(w.Tiles[i].Road) + roadCost(w.Tiles[j].Road)) / 2})
				}
			}
		}
		next = append(next, edges[i]...)
		for _, e := range next {
			value := cost + e.cost
			if value < tree.distance[e.to] {
				tree.distance[e.to] = value
				tree.parent[e.to] = i
				tree.destination[e.to] = tree.destination[i]
				tree.rides[e.to] = e.ride
				tree.boarding[e.to] = e.boarding
				heap.Push(h, heapEntry{value, e.to})
			}
		}
	}
	return tree
}
func traceJourney(tree *routeTree, front int) ([]int, []string, []string) {
	path := []int{}
	lines, boardings := []string{}, []string{}
	seen := map[string]bool{}
	cursor := front
	for limit := len(tree.parent); cursor >= 0 && limit > 0; limit-- {
		if cursor < Count {
			path = append(path, cursor)
		}
		if tree.boarding[cursor] != "" {
			boardings = append(boardings, tree.boarding[cursor])
		}
		if r := tree.rides[cursor]; r != nil {
			if !seen[r.line] {
				seen[r.line] = true
				lines = append(lines, r.line)
			}
			path = append(path, r.path...)
		}
		cursor = tree.parent[cursor]
	}
	return path, lines, boardings
}
func PlanTransport(w *World, a *Analysis, growth bool) (*TransportReport, map[int]int) {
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
		slots[l.ID] = l.Capacity
		lineIndex[l.ID] = i
		r.OperatingCost += l.OperatingCost
		r.Lines = append(r.Lines, RouteLineStats{l.ID, 0, l.Capacity * 2})
	}
	homes := []int{}
	for i, t := range w.Tiles {
		if t.Building == "home" && a.Status[i] != nil {
			homes = append(homes, i)
		}
	}
	supported := map[int]int{}
	if len(homes) == 0 || !hasJobs {
		for _, i := range homes {
			r.Requested += (w.Tiles[i].Pop + 1) / 2
		}
		r.Unserved = r.Requested
		return r, supported
	}
	trees := []routeTree{makeRouteTree(w, a, "walk"), makeRouteTree(w, a, "bike"), makeRouteTree(w, a, "car")}
	sort.SliceStable(homes, func(i, j int) bool {
		if w.Tiles[homes[i]].Pop == w.Tiles[homes[j]].Pop {
			return homes[i] < homes[j]
		}
		return w.Tiles[homes[i]].Pop > w.Tiles[homes[j]].Pop
	})
	weightedTime := 0.0
	type option struct {
		tree  int
		front int
		time  float64
	}
	passes := 1
	if growth {
		passes = 2
	}
	for pass := 0; pass < passes; pass++ {
		for _, i := range homes {
			st := a.Status[i]
			capacity := 20
			if st.Component >= 0 {
				g := a.Groups[st.Component]
				if g.Park {
					capacity += 2
				}
				if g.Clinic {
					capacity += 4
				}
			}
			workers := (w.Tiles[i].Pop + 1) / 2
			if growth && pass == 1 {
				if supported[i] < w.Tiles[i].Pop {
					continue
				}
				workers = minInt(2, maxInt(0, (capacity-w.Tiles[i].Pop+1)/2))
			}
			r.Requested += workers
			remaining, served := workers, 0
			options := []option{}
			if st.Active {
				for ti := range trees {
					for _, f := range Adjacent(i) {
						if Front(w.Tiles[f].Road) && finite(trees[ti].distance[f]) {
							options = append(options, option{ti, f, trees[ti].distance[f] + 1})
						}
					}
				}
			}
			sort.SliceStable(options, func(i, j int) bool { return options[i].time < options[j].time })
			for _, o := range options {
				if remaining == 0 {
					break
				}
				tree := &trees[o.tree]
				dest := tree.destination[o.front]
				if dest < 0 || jobs[dest] == 0 {
					continue
				}
				path, lines, boardings := traceJourney(tree, o.front)
				usage := map[string]int{}
				order := []string{}
				for _, id := range boardings {
					if usage[id] == 0 {
						order = append(order, id)
					}
					usage[id]++
				}
				available := remaining
				for _, id := range order {
					available = minInt(available, slots[id]/usage[id])
				}
				count := minInt(remaining, minInt(jobs[dest], available))
				if count == 0 {
					continue
				}
				jobs[dest] -= count
				r.WorkersByComponent[dest] += count
				remaining -= count
				served += count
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
					slots[id] -= count * n
					r.Lines[lineIndex[id]].Passengers += count * 2 * n
					r.Fares += float64(count * 2 * n * a.Lines[lineIndex[id]].Fare)
				}
				if !growth && len(r.Journeys) < 120 {
					if len(path) > 2048 {
						path = path[:2048]
					}
					r.Journeys = append(r.Journeys, Journey{i, count, mode, path, lines, minutes})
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
