package main

import (
	"math"
	"sort"
)

var utilityFields = []string{"cable", "pipe", "sewer"}

func utilityShift(field string) uint {
	switch field {
	case "pipe":
		return 2
	case "sewer":
		return 4
	}
	return 0
}
func UtilityLevel(t Tile, field string) int { return int((t.U >> utilityShift(field)) & 3) }
func SetUtility(t *Tile, field string, level int) {
	s := utilityShift(field)
	t.U = (t.U & ^uint8(3<<s)) | uint8(level<<s)
}
func BundleRoad(t *Tile) {
	for _, f := range utilityFields {
		if UtilityLevel(*t, f) == 0 {
			SetUtility(t, f, 1)
		}
	}
}
func ConduitCapacity(field string, level int) float64 {
	if level == 0 {
		return 0
	}
	if field == "cable" {
		if level == 1 {
			return 24
		}
		return 120
	}
	if level == 1 {
		return 12
	}
	return 60
}
func utilityPriority(kind Key) int {
	switch kind {
	case "water", "well", "sewage":
		return 0
	case "clinic", "fire", "police":
		return 1
	case "home":
		return 2
	case "park":
		return 4
	}
	return 3
}

// UtilityDemand is nominal load; AnalyzeUtilities applies factory storage utilization.
func UtilityDemand(t Tile) (float64, float64) {
	if t.Abandoned {
		return 0, 0
	}
	switch t.Building {
	case "home":
		return .3*float64(BuildingLevel(t)) + float64(t.Pop)*.04, .2*float64(BuildingLevel(t)) + float64(t.Pop)*.03
	case "factory":
		return 4 * float64(BuildingLevel(t)), 2 * float64(BuildingLevel(t))
	case "farm":
		return 1, 3
	case "shop":
		return 1.5 * float64(BuildingLevel(t)), .5 * float64(BuildingLevel(t))
	case "lab":
		return 3, 1
	case "clinic":
		return 2, 1.5
	case "park":
		return .1, .3
	case "water", "well", "sewage":
		return 2, 0
	case "freightTerminal":
		return 2, .5
	case "stationRail":
		return 3, .2
	case "stationMetro":
		return 4, .2
	case "stationLrt":
		return 2, .2
	case "stationTram":
		return 1, .2
	case "school":
		return 1, .8
	case "police":
		return 1.5, .5
	case "fire":
		return 2, 1.5
	case "busStop":
		return .5, .1
	case "busDepot":
		return 2.5, 1.0
	case "hotel":
		return 2.5, 2.0
	case "mall":
		return 5.0, 2.5
	case "expo":
		return 6.0, 3.0
	case "concert":
		return 5.5, 2.0
	case "landmark":
		return 3.0, 1.0
	case "ferryTerminal":
		return 1.5, .5
	case "marina":
		return 2.0, 1.0
	case "passengerPort":
		return 4.0, 2.0
	case "cargoPort":
		return 5.0, 2.0
	case "airport":
		return 7.0, 3.0
	case "cargoAirport":
		return 5.5, 2.0
	case "privateJet":
		return 3.5, 1.0
	case "spaceCampus":
		return 6.0, 2.5
	case "launchComplex":
		return 8.0, 4.0
	case "recoveryPad":
		return 5.0, 2.0
	}
	return 0, 0
}

type UtilityService struct {
	Power          bool    `json:"power"`
	Water          bool    `json:"water"`
	Sewer          bool    `json:"sewer"`
	PowerDemand    float64 `json:"powerDemand"`
	PowerDelivered float64 `json:"powerDelivered"`
	WaterDemand    float64 `json:"waterDemand"`
	WaterDelivered float64 `json:"waterDelivered"`
	SewageDemand   float64 `json:"sewageDemand"`
	SewageTreated  float64 `json:"sewageTreated"`
	PowerOutput    float64 `json:"powerOutput,omitempty"`
	WaterOutput    float64 `json:"waterOutput,omitempty"`
	SewageOutput   float64 `json:"sewageOutput,omitempty"`
}
type PowerReport struct {
	Available       float64 `json:"available"`
	Generated       float64 `json:"generated"`
	Demand          float64 `json:"demand"`
	Delivered       float64 `json:"delivered"`
	Charged         float64 `json:"charged"`
	Discharged      float64 `json:"discharged"`
	Stored          float64 `json:"stored,omitempty"`
	StorageCapacity float64 `json:"storageCapacity,omitempty"`
}
type WaterReport struct {
	Available       float64 `json:"available"`
	Pumped          float64 `json:"pumped"`
	Demand          float64 `json:"demand"`
	Delivered       float64 `json:"delivered"`
	Charged         float64 `json:"charged"`
	Discharged      float64 `json:"discharged"`
	Stored          float64 `json:"stored,omitempty"`
	StorageCapacity float64 `json:"storageCapacity,omitempty"`
}
type SewageReport struct {
	Capacity float64 `json:"capacity"`
	Demand   float64 `json:"demand"`
	Treated  float64 `json:"treated"`
}
type UtilityReport struct {
	Power  PowerReport  `json:"power"`
	Water  WaterReport  `json:"water"`
	Sewage SewageReport `json:"sewage"`
}
type Change struct {
	I     int     `json:"i"`
	Delta float64 `json:"delta"`
}
type UtilityAnalysis struct {
	Services       map[int]UtilityService     `json:"services"`
	Report         UtilityReport              `json:"report"`
	NetworkUsage   map[string]map[int]float64 `json:"networkUsage"`
	BatteryChanges []Change                   `json:"batteryChanges"`
	TankChanges    []Change                   `json:"tankChanges"`
}
type supply struct {
	i       int
	amount  float64
	storage bool
}
type demand struct {
	i        int
	amount   float64
	priority int
}
type store struct {
	i      int
	stored float64
}
type flowResult struct{ delivered, supplied, used map[int]float64 }

func emptyFlow() flowResult {
	return flowResult{map[int]float64{}, map[int]float64{}, map[int]float64{}}
}

// Supported maps have fewer than 2^31 graph nodes/edges. Compact indices reduce
// flow traversal memory traffic; capacities and all flow arithmetic stay float64.
type flowGraph struct {
	offsets, adjacent              []int32
	adjacencyDirty                 bool
	nodeCount                      int
	to                             []int32
	capacity                       []float64
	level, queue, arc, nodes, path []int32
	limit                          []float64
}

func (f *flowGraph) node() int {
	f.adjacencyDirty = true
	node := f.nodeCount
	f.nodeCount++
	return node
}
func (f *flowGraph) edge(from, to int, capacity float64) int {
	f.adjacencyDirty = true
	i := len(f.to)
	f.to = append(f.to, int32(to), int32(from))
	f.capacity = append(f.capacity, capacity, 0)
	return i
}

// Flatten in the original linked-list order, once per topology. Priority and
// storage passes change capacities only; newly appended edges rebuild the view.
func (f *flowGraph) prepareAdjacency() {
	if !f.adjacencyDirty {
		return
	}
	f.offsets = resizeBuffer(f.offsets, f.nodeCount+1)
	clear(f.offsets)
	// The opposite residual edge stores this edge's source endpoint.
	for e := range f.to {
		f.offsets[f.to[e^1]+1]++
	}
	for i := 1; i < len(f.offsets); i++ {
		f.offsets[i] += f.offsets[i-1]
	}
	f.adjacent = resizeBuffer(f.adjacent, len(f.to))
	f.arc = resizeBuffer(f.arc, f.nodeCount)
	copy(f.arc, f.offsets[:f.nodeCount])
	// Descending edge IDs exactly match the former head/next insertion order.
	for e := len(f.to) - 1; e >= 0; e-- {
		from := f.to[e^1]
		at := f.arc[from]
		f.adjacent[at] = int32(e)
		f.arc[from]++
	}
	f.adjacencyDirty = false
}
func (f *flowGraph) max(source, sink int) float64 {
	f.prepareAdjacency()
	offsets, adjacent := f.offsets, f.adjacent
	n := f.nodeCount
	f.level = resizeBuffer(f.level, n)
	f.queue = resizeBuffer(f.queue, n)
	f.arc = resizeBuffer(f.arc, n)
	f.nodes = resizeBuffer(f.nodes, n)
	f.path = resizeBuffer(f.path, n)
	f.limit = resizeBuffer(f.limit, n)
	level, queue, arc, nodes, path, limit := f.level, f.queue, f.arc, f.nodes, f.path, f.limit
	total := 0.0
	for {
		for i := range level {
			level[i] = -1
		}
		level[source] = 0
		tail := 1
		queue[0] = int32(source)
		for q := 0; q < tail; q++ {
			u := queue[q]
			if level[sink] >= 0 && level[u] >= level[sink] {
				break
			}
			for p := offsets[u]; p < offsets[u+1]; p++ {
				e := adjacent[p]
				v := f.to[e]
				if f.capacity[e] > 1e-8 && level[v] < 0 {
					level[v] = level[u] + 1
					queue[tail] = v
					tail++
				}
			}
		}
		if level[sink] < 0 {
			break
		}
		copy(arc, offsets[:n])
		depth := 0
		nodes[0] = int32(source)
		limit[0] = 1e18
		for depth >= 0 {
			u := nodes[depth]
			if u == int32(sink) {
				amount := limit[depth]
				firstSaturated := -1
				for j := 0; j < depth; j++ {
					e := adjacent[path[j]]
					f.capacity[e] -= amount
					f.capacity[e^1] += amount
					// Every edge on this prefix lost the same amount, so its minimum
					// also decreases by that amount. Keep the still-open prefix.
					limit[j+1] -= amount
					if firstSaturated < 0 && f.capacity[e] <= 1e-8 {
						firstSaturated = j
					}
				}
				total += amount
				if firstSaturated >= 0 {
					depth = firstSaturated
					arc[nodes[depth]] = path[depth] + 1
				} else {
					depth = 0
				}
				continue
			}
			p := arc[u]
			end := offsets[u+1]
			for p < end {
				e := adjacent[p]
				if f.capacity[e] > 1e-8 && level[f.to[e]] == level[u]+1 {
					break
				}
				p++
			}
			arc[u] = p
			if p >= end {
				level[u] = -1
				if depth == 0 {
					break
				}
				depth--
				arc[nodes[depth]] = path[depth] + 1
			} else {
				path[depth] = p
				e := adjacent[p]
				nodes[depth+1] = f.to[e]
				limit[depth+1] = math.Min(limit[depth], f.capacity[e])
				depth++
			}
		}
	}
	return total
}

// One analysis solves multiple utility/storage flows sequentially. Reuse only
// private scratch; returned maps copy values and never retain this graph.
type utilityWorkspace struct {
	graph                        flowGraph
	inputs, outputs              []int
	conduits, sources, receivers map[int]int
}

func utilityBuffer[T any](buffer []T, capacity int) []T {
	if cap(buffer) < capacity {
		return make([]T, 0, capacity)
	}
	return buffer[:0]
}
func (s *utilityWorkspace) reset(nodes, edges, count int) *flowGraph {
	f := &s.graph
	f.nodeCount = 0
	f.offsets = utilityBuffer(f.offsets, nodes+1)
	f.to = utilityBuffer(f.to, edges)
	f.capacity = utilityBuffer(f.capacity, edges)
	s.inputs = resizeBuffer(s.inputs, count)
	s.outputs = resizeBuffer(s.outputs, count)
	for i := range s.inputs {
		s.inputs[i] = -1
	}
	if s.conduits == nil {
		s.conduits = map[int]int{}
		s.sources = map[int]int{}
		s.receivers = map[int]int{}
	} else {
		clear(s.conduits)
		clear(s.sources)
		clear(s.receivers)
	}
	return f
}

func solveUtility(w *World, field string, producers []supply, consumers []demand, used map[int]float64, workspace *utilityWorkspace) flowResult {
	out := emptyFlow()
	hasSource, hasDemand := false, false
	for _, s := range producers {
		hasSource = hasSource || s.amount > 1e-8
	}
	for _, c := range consumers {
		hasDemand = hasDemand || c.amount > 1e-8
	}
	if !hasSource || !hasDemand {
		return out
	}
	// Reserve a bounded upper estimate once, keeping the graph's insertion order.
	conduitsCount := 0
	for _, t := range w.Tiles {
		if UtilityLevel(t, field) > 0 {
			conduitsCount++
		}
	}
	nodeCapacity := 2 + 2*conduitsCount
	edgeCapacity := 5 * conduitsCount
	reserveEndpoint := func(i int) {
		fw, fh := ToolFootprint(string(w.Tiles[i].Building))
		nodeCapacity++
		edgeCapacity += 1 + fw*fh + 2*fw + 2*fh
	}
	for _, p := range producers {
		if p.amount > 1e-8 {
			reserveEndpoint(p.i)
		}
	}
	for _, c := range consumers {
		if c.amount > 1e-8 {
			reserveEndpoint(c.i)
		}
	}
	edgeCapacity *= 2 // Every forward edge has a residual reverse edge.
	f := workspace.reset(nodeCapacity, edgeCapacity, w.CellCount())
	source, sink := f.node(), f.node()
	inputs, outputs := workspace.inputs, workspace.outputs
	conduits, sources, receivers := workspace.conduits, workspace.sources, workspace.receivers
	for i := range w.Tiles {
		t := &w.Tiles[i]
		level := UtilityLevel(*t, field)
		if level == 0 {
			continue
		}
		inputs[i] = f.node()
		outputs[i] = f.node()
		conduits[i] = f.edge(inputs[i], outputs[i], math.Max(0, ConduitCapacity(field, level)-used[i]))
	}
	for i := range w.Tiles {
		if inputs[i] < 0 {
			continue
		}
		for _, j := range w.Adjacent(i) {
			if inputs[j] >= 0 {
				f.edge(outputs[i], inputs[j], 1e9)
			}
		}
	}
	connectNode := func(i int, addEdge func(j int)) {
		b := w.Tiles[i].Building
		fw, fh := ToolFootprint(string(b))
		if fw == 1 && fh == 1 {
			if inputs[i] >= 0 {
				addEdge(i)
			}
			x, y := i%w.Size, i/w.Size
			if x > 0 && inputs[i-1] >= 0 {
				addEdge(i - 1)
			}
			if x < w.Size-1 && inputs[i+1] >= 0 {
				addEdge(i + 1)
			}
			if y > 0 && inputs[i-w.Size] >= 0 {
				addEdge(i - w.Size)
			}
			if y < w.Size-1 && inputs[i+w.Size] >= 0 {
				addEdge(i + w.Size)
			}
			return
		}
		seen := map[int]bool{}
		for _, j := range append(FootprintCells(w, i), BuildingAdjacent(w, i)...) {
			if inputs[j] >= 0 && !seen[j] {
				seen[j] = true
				addEdge(j)
			}
		}
	}
	for _, p := range producers {
		if p.amount <= 1e-8 {
			continue
		}
		node := f.node()
		capacity := p.amount
		if p.storage {
			capacity = 0
		}
		sources[p.i] = f.edge(source, node, capacity)
		connectNode(p.i, func(j int) { f.edge(node, inputs[j], 1e9) })
	}
	sorted := []demand{}
	for _, c := range consumers {
		if c.amount > 1e-8 {
			sorted = append(sorted, c)
		}
	}
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].priority == sorted[j].priority {
			return sorted[i].i < sorted[j].i
		}
		return sorted[i].priority < sorted[j].priority
	})
	for _, c := range sorted {
		node := f.node()
		connectNode(c.i, func(j int) { f.edge(outputs[j], node, 1e9) })
		receivers[c.i] = f.edge(node, sink, 0)
	}
	for start := 0; start < len(sorted); {
		end := start
		for end < len(sorted) && sorted[end].priority == sorted[start].priority {
			c := sorted[end]
			e := receivers[c.i]
			f.capacity[e] += c.amount
			end++
		}
		// Live generation/pumping serves each priority tier before reserves are opened.
		for _, p := range producers {
			if p.storage && p.amount > 1e-8 {
				f.capacity[sources[p.i]] = 0
			}
		}
		f.max(source, sink)
		opened := false
		for _, p := range producers {
			if p.storage && p.amount > 1e-8 {
				edge := sources[p.i]
				f.capacity[edge] = math.Max(0, p.amount-f.capacity[edge^1])
				opened = true
			}
		}
		if opened {
			f.max(source, sink)
		}
		start = end
	}
	amounts := func(edges map[int]int) map[int]float64 {
		r := map[int]float64{}
		for i, e := range edges {
			r[i] = math.Max(0, f.capacity[e^1])
		}
		return r
	}
	out.delivered = amounts(receivers)
	out.supplied = amounts(sources)
	out.used = amounts(conduits)
	return out
}
func sumValues(m map[int]float64) float64 {
	n := 0.0
	for _, v := range m {
		n += v
	}
	return n
}
func combineUsage(a, b map[int]float64) map[int]float64 {
	r := copyMap(a)
	for i, n := range b {
		r[i] += n
	}
	return r
}
func chargeStorage(w *World, field string, sources []supply, main flowResult, stores []store, workspace *utilityWorkspace) flowResult {
	remaining := []supply{}
	for _, s := range sources {
		if !s.storage {
			remaining = append(remaining, supply{s.i, math.Max(0, s.amount-main.supplied[s.i]), false})
		}
	}
	targets := []demand{}
	for _, s := range stores {
		if main.supplied[s.i] < 1e-8 {
			amount := math.Min(8, 24-s.stored)
			if amount > 0 {
				targets = append(targets, demand{s.i, amount, 0})
			}
		}
	}
	return solveUtility(w, field, remaining, targets, main.used, workspace)
}
func AnalyzeUtilities(w *World, status map[int]*Status) UtilityAnalysis {
	workspace := &utilityWorkspace{}
	stocks := factoryStocks(w)
	demandAt := func(i int) (float64, float64) {
		t := w.Tiles[i]
		p, d := UtilityDemand(t)
		if t.Building == "factory" {
			factor := factoryPlan(w, t, stocks[i]).UtilityFactor
			p *= factor
			d *= factor
		}
		return p, d
	}
	consumers := []demand{}
	generators := []supply{}
	batteries, tanks := []store{}, []store{}
	for i := range w.Tiles {
		st := status[i]
		if st == nil || !st.Road {
			continue
		}
		t := &w.Tiles[i]
		p, _ := demandAt(i)
		consumers = append(consumers, demand{i, p, utilityPriority(t.Building)})
		switch t.Building {
		case "power":
			generators = append(generators, supply{i, 30, false})
		case "solar":
			generators = append(generators, supply{i, 8 * (.65 + .35*math.Cos(float64(w.Month%12)/12*math.Pi*2)), false})
		case "battery":
			batteries = append(batteries, store{i, t.Energy})
		case "tank":
			tanks = append(tanks, store{i, t.StoredWater})
		}
	}
	powerSources := append([]supply{}, generators...)
	for _, s := range batteries {
		powerSources = append(powerSources, supply{s.i, math.Min(8, s.stored), true})
	}
	power := solveUtility(w, "cable", powerSources, consumers, nil, workspace)
	powerCharge := chargeStorage(w, "cable", powerSources, power, batteries, workspace)
	powered := func(i int) bool {
		need, _ := demandAt(i)
		return need == 0 || power.delivered[i] >= need-1e-7
	}
	pumps, treatment := []supply{}, []supply{}
	waterDemand := []demand{}
	for i, t := range w.Tiles {
		st := status[i]
		if st == nil || !st.Road {
			continue
		}
		if powered(i) {
			switch t.Building {
			case "water":
				pumps = append(pumps, supply{i, 30, false})
				treatment = append(treatment, supply{i, 30, false})
			case "well":
				pumps = append(pumps, supply{i, 60, false})
			case "sewage":
				treatment = append(treatment, supply{i, 80, false})
			}
		}
		_, need := demandAt(i)
		waterDemand = append(waterDemand, demand{i, need, utilityPriority(t.Building)})
	}
	waterSources := append([]supply{}, pumps...)
	for _, s := range tanks {
		waterSources = append(waterSources, supply{s.i, math.Min(8, s.stored), true})
	}
	water := solveUtility(w, "pipe", waterSources, waterDemand, nil, workspace)
	waterCharge := chargeStorage(w, "pipe", waterSources, water, tanks, workspace)
	sewageDemand := []demand{}
	for _, c := range waterDemand {
		ratio := .8
		if w.Tiles[c.i].Building == "farm" {
			ratio = .1
		}
		sewageDemand = append(sewageDemand, demand{c.i, water.delivered[c.i] * ratio, c.priority})
	}
	sewage := solveUtility(w, "sewer", treatment, sewageDemand, nil, workspace)
	out := UtilityAnalysis{Services: map[int]UtilityService{}, NetworkUsage: map[string]map[int]float64{"cable": combineUsage(power.used, powerCharge.used), "pipe": combineUsage(water.used, waterCharge.used), "sewer": sewage.used}, BatteryChanges: []Change{}, TankChanges: []Change{}}
	genCap := map[int]float64{}
	for _, g := range generators {
		genCap[g.i] = g.amount
	}
	pumpCap := map[int]float64{}
	for _, p := range pumps {
		pumpCap[p.i] = p.amount
	}
	treatCap := map[int]float64{}
	for _, s := range treatment {
		treatCap[s.i] = s.amount
	}
	for i, t := range w.Tiles {
		if status[i] == nil {
			continue
		}
		p, d := demandAt(i)
		ratio := .8
		if t.Building == "farm" {
			ratio = .1
		}
		waste := water.delivered[i] * ratio
		out.Services[i] = UtilityService{
			Power:          powered(i),
			Water:          water.delivered[i] >= d-1e-7,
			Sewer:          sewage.delivered[i] >= waste-1e-7,
			PowerDemand:    p,
			PowerDelivered: power.delivered[i],
			WaterDemand:    d,
			WaterDelivered: water.delivered[i],
			SewageDemand:   waste,
			SewageTreated:  sewage.delivered[i],
			PowerOutput:    genCap[i],
			WaterOutput:    pumpCap[i],
			SewageOutput:   treatCap[i],
		}
	}
	r := &out.Report
	r.Power.Delivered = sumValues(power.delivered)
	r.Power.Charged = sumValues(powerCharge.delivered)
	for _, g := range generators {
		r.Power.Available += g.amount
		r.Power.Generated += power.supplied[g.i] + powerCharge.supplied[g.i]
	}
	for _, c := range consumers {
		r.Power.Demand += c.amount
	}
	for _, s := range batteries {
		r.Power.Discharged += power.supplied[s.i]
		r.Power.Stored += s.stored
		r.Power.StorageCapacity += 24
		out.BatteryChanges = append(out.BatteryChanges, Change{s.i, powerCharge.delivered[s.i] - power.supplied[s.i]})
	}
	r.Water.Delivered = sumValues(water.delivered)
	r.Water.Charged = sumValues(waterCharge.delivered)
	for _, p := range pumps {
		r.Water.Available += p.amount
		r.Water.Pumped += water.supplied[p.i] + waterCharge.supplied[p.i]
	}
	for _, c := range waterDemand {
		r.Water.Demand += c.amount
	}
	for _, s := range tanks {
		r.Water.Discharged += water.supplied[s.i]
		r.Water.Stored += s.stored
		r.Water.StorageCapacity += 24
		out.TankChanges = append(out.TankChanges, Change{s.i, waterCharge.delivered[s.i] - water.supplied[s.i]})
	}
	for _, s := range treatment {
		r.Sewage.Capacity += s.amount
	}
	for _, c := range sewageDemand {
		r.Sewage.Demand += c.amount
	}
	r.Sewage.Treated = sumValues(sewage.delivered)
	return out
}
func AdvanceStorage(w *World, a UtilityAnalysis) {
	for _, c := range a.BatteryChanges {
		t := &w.Tiles[c.I]
		t.Energy = math.Max(0, math.Min(24, t.Energy+c.Delta))
	}
	for _, c := range a.TankChanges {
		t := &w.Tiles[c.I]
		t.StoredWater = math.Max(0, math.Min(24, t.StoredWater+c.Delta))
	}
}
