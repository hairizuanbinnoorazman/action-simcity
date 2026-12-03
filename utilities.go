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
	case "foodStore":
		return float64(BuildingLevel(t)), .5 * float64(BuildingLevel(t))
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

type csrEdge struct {
	to, edge int32
}

// Supported maps have fewer than 2^31 graph nodes/edges. Compact indices reduce
// flow traversal memory traffic; capacities and all flow arithmetic stay float64.
type flowGraph struct {
	offsets                        []int32
	adjacent                       []csrEdge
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
		f.adjacent[at] = csrEdge{to: f.to[e], edge: int32(e)}
		f.arc[from]++
	}
	f.adjacencyDirty = false
}
func (f *flowGraph) max(source, sink int) float64 {
	f.prepareAdjacency()
	offsets, adjacent := f.offsets, f.adjacent
	capacity := f.capacity
	n := f.nodeCount
	f.level = resizeBuffer(f.level, n)
	f.queue = resizeBuffer(f.queue, n)
	f.arc = resizeBuffer(f.arc, n)
	f.nodes = resizeBuffer(f.nodes, n)
	f.path = resizeBuffer(f.path, n)
	f.limit = resizeBuffer(f.limit, n)
	level, queue, arc, nodes, path, limit := f.level, f.queue, f.arc, f.nodes, f.path, f.limit
	for i := range level {
		level[i] = -1
	}
	total := 0.0
	src32, sink32 := int32(source), int32(sink)
	for {
		level[src32] = 0
		arc[src32] = offsets[src32]
		tail := 1
		queue[0] = src32
		for q := 0; q < tail; q++ {
			u := queue[q]
			if level[sink32] >= 0 && level[u] >= level[sink32] {
				break
			}
			nextLvl := level[u] + 1
			for p, end := offsets[u], offsets[u+1]; p < end; p++ {
				ce := adjacent[p]
				v := ce.to
				if capacity[ce.edge] > 1e-8 && level[v] < 0 {
					level[v] = nextLvl
					arc[v] = offsets[v]
					queue[tail] = v
					tail++
				}
			}
		}
		if level[sink32] < 0 {
			for i := 0; i < tail; i++ {
				level[queue[i]] = -1
			}
			break
		}
		depth := 0
		nodes[0] = src32
		limit[0] = 1e18
		for depth >= 0 {
			u := nodes[depth]
			if u == sink32 {
				amount := limit[depth]
				firstSaturated := -1
				for j := 0; j < depth; j++ {
					e := adjacent[path[j]].edge
					capacity[e] -= amount
					capacity[e^1] += amount
					// Every edge on this prefix lost the same amount, so its minimum
					// also decreases by that amount. Keep the still-open prefix.
					limit[j+1] -= amount
					if firstSaturated < 0 && capacity[e] <= 1e-8 {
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
			wantLvl := level[u] + 1
			for p < end {
				ce := adjacent[p]
				if capacity[ce.edge] > 1e-8 && level[ce.to] == wantLvl {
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
				ce := adjacent[p]
				nodes[depth+1] = ce.to
				limit[depth+1] = math.Min(limit[depth], capacity[ce.edge])
				depth++
			}
		}
		for i := 0; i < tail; i++ {
			level[queue[i]] = -1
		}
	}
	return total
}

type edgeRef struct {
	tile, edge int32
}

type conduitCell struct {
	tile  int32
	level uint8
}

type utilChunk struct {
	inputs [ChunkCells]int32
	gen    uint32
}

// One analysis solves multiple utility/storage flows sequentially. Reuse only
// private scratch; returned maps copy values and never retain this graph.
type utilityWorkspace struct {
	graph                        flowGraph
	sparse                       bool
	w                            *World
	inputs                       []int
	sparseChunks                 map[int]*utilChunk
	sparseGen                    uint32
	lastKey                      int
	lastCh                       *utilChunk
	conduits, sources, receivers []edgeRef
	storageSources               []edgeRef
	storageAmounts               []float64
	liveSourceEdges              []int32
}

func utilityBuffer[T any](buffer []T, capacity int) []T {
	if cap(buffer) < capacity {
		return make([]T, 0, capacity)
	}
	return buffer[:0]
}
func (s *utilityWorkspace) reset(w *World, nodes, edges, count int, sparse bool) *flowGraph {
	f := &s.graph
	f.nodeCount = 0
	f.offsets = utilityBuffer(f.offsets, nodes+1)
	f.to = utilityBuffer(f.to, edges)
	f.capacity = utilityBuffer(f.capacity, edges)
	s.sparse = sparse
	s.w = w
	if sparse {
		if s.sparseChunks == nil {
			s.sparseChunks = map[int]*utilChunk{}
		}
		s.sparseGen++
		s.lastKey = -1
		s.lastCh = nil
	} else {
		s.inputs = resizeBuffer(s.inputs, count)
		for i := range s.inputs {
			s.inputs[i] = -1
		}
	}
	s.conduits = s.conduits[:0]
	s.sources = s.sources[:0]
	s.receivers = s.receivers[:0]
	s.storageSources = s.storageSources[:0]
	s.storageAmounts = s.storageAmounts[:0]
	s.liveSourceEdges = s.liveSourceEdges[:0]
	return f
}

func (s *utilityWorkspace) setNode(i, inNode int) {
	if !s.sparse {
		s.inputs[i] = inNode
		return
	}
	key, local := s.w.chunkKeyAndLocal(i)
	var ch *utilChunk
	if key == s.lastKey {
		ch = s.lastCh
	} else {
		ch = s.sparseChunks[key]
		if ch == nil {
			ch = &utilChunk{}
			s.sparseChunks[key] = ch
		}
		s.lastKey = key
		s.lastCh = ch
	}
	if ch.gen != s.sparseGen {
		for k := range ch.inputs {
			ch.inputs[k] = -1
		}
		ch.gen = s.sparseGen
	}
	ch.inputs[local] = int32(inNode)
}

func (s *utilityWorkspace) inputAt(i int) int {
	if !s.sparse {
		return s.inputs[i]
	}
	key, local := s.w.chunkKeyAndLocal(i)
	var ch *utilChunk
	if key == s.lastKey {
		ch = s.lastCh
	} else {
		ch = s.sparseChunks[key]
		if ch == nil {
			return -1
		}
		s.lastKey = key
		s.lastCh = ch
	}
	if ch.gen != s.sparseGen {
		return -1
	}
	return int(ch.inputs[local])
}

func solveUtility(w *World, field string, producers []supply, consumers []demand, used map[int]float64, workspace *utilityWorkspace) flowResult {
	return solveUtilityConduits(w, field, producers, consumers, used, workspace, nil)
}

func solveUtilityConduits(w *World, field string, producers []supply, consumers []demand, used map[int]float64, workspace *utilityWorkspace, preConduits []conduitCell) flowResult {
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
	conduitsCount := len(preConduits)
	if preConduits == nil {
		w.ForEachActiveTile(func(i int, t *Tile) {
			if lvl := UtilityLevel(*t, field); lvl > 0 {
				preConduits = append(preConduits, conduitCell{int32(i), uint8(lvl)})
			}
		})
		conduitsCount = len(preConduits)
	}
	nodeCapacity := 2 + 2*conduitsCount
	edgeCapacity := 5 * conduitsCount
	for _, p := range producers {
		if p.amount > 1e-8 {
			nodeCapacity++
			edgeCapacity += 6
		}
	}
	for _, c := range consumers {
		if c.amount > 1e-8 {
			nodeCapacity++
			edgeCapacity += 6
		}
	}
	edgeCapacity *= 2 // Every forward edge has a residual reverse edge.
	sparse := w.IsSparse()
	f := workspace.reset(w, nodeCapacity, edgeCapacity, w.CellCount(), sparse)
	source, sink := f.node(), f.node()
	for _, cc := range preConduits {
		i := int(cc.tile)
		inNode := f.node()
		outNode := f.node() // outNode == inNode + 1
		workspace.setNode(i, inNode)
		usedAt := 0.0
		if used != nil {
			usedAt = used[i]
		}
		e := f.edge(inNode, outNode, math.Max(0, ConduitCapacity(field, int(cc.level))-usedAt))
		workspace.conduits = append(workspace.conduits, edgeRef{int32(i), int32(e)})
	}
	size := w.Size
	sizeMinus1 := size - 1
	for idx, ref := range workspace.conduits {
		i := int(ref.tile)
		outNode := 2 + idx*2 + 1 // matches inNode+1 from sequential conduit creation
		x, y := i%size, i/size
		if x > 0 {
			if inJ := workspace.inputAt(i - 1); inJ >= 0 {
				f.edge(outNode, inJ, 1e9)
			}
		}
		if x < sizeMinus1 {
			if inJ := workspace.inputAt(i + 1); inJ >= 0 {
				f.edge(outNode, inJ, 1e9)
			}
		}
		if y > 0 {
			if inJ := workspace.inputAt(i - size); inJ >= 0 {
				f.edge(outNode, inJ, 1e9)
			}
		}
		if y < sizeMinus1 {
			if inJ := workspace.inputAt(i + size); inJ >= 0 {
				f.edge(outNode, inJ, 1e9)
			}
		}
	}
	connectNode := func(i int, addEdge func(inNode int)) {
		b := w.TileAt(i).Building
		fw, fh := ToolFootprint(string(b))
		if fw == 1 && fh == 1 {
			if inJ := workspace.inputAt(i); inJ >= 0 {
				addEdge(inJ)
			}
			x, y := i%size, i/size
			if x > 0 {
				if inJ := workspace.inputAt(i - 1); inJ >= 0 {
					addEdge(inJ)
				}
			}
			if x < sizeMinus1 {
				if inJ := workspace.inputAt(i + 1); inJ >= 0 {
					addEdge(inJ)
				}
			}
			if y > 0 {
				if inJ := workspace.inputAt(i - size); inJ >= 0 {
					addEdge(inJ)
				}
			}
			if y < sizeMinus1 {
				if inJ := workspace.inputAt(i + size); inJ >= 0 {
					addEdge(inJ)
				}
			}
			return
		}
		seen := map[int]bool{}
		for _, j := range append(FootprintCells(w, i), BuildingAdjacent(w, i)...) {
			if inJ := workspace.inputAt(j); inJ >= 0 && !seen[j] {
				seen[j] = true
				addEdge(inJ)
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
		e := f.edge(source, node, capacity)
		ref := edgeRef{int32(p.i), int32(e)}
		workspace.sources = append(workspace.sources, ref)
		if p.storage {
			workspace.storageSources = append(workspace.storageSources, ref)
			workspace.storageAmounts = append(workspace.storageAmounts, p.amount)
		} else {
			workspace.liveSourceEdges = append(workspace.liveSourceEdges, int32(e))
		}
		connectNode(p.i, func(inJ int) { f.edge(node, inJ, 1e9) })
	}
	sorted := make([]demand, 0, len(consumers))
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
		connectNode(c.i, func(inJ int) { f.edge(inJ+1, node, 1e9) })
		e := f.edge(node, sink, 0)
		workspace.receivers = append(workspace.receivers, edgeRef{int32(c.i), int32(e)})
	}
	hasStorage := len(workspace.storageSources) > 0
	for start := 0; start < len(sorted); {
		end := start
		for end < len(sorted) && sorted[end].priority == sorted[start].priority {
			f.capacity[workspace.receivers[end].edge] += sorted[end].amount
			end++
		}
		// Skip priority pass if all live sources are already tapped out.
		liveOpen := false
		for _, e := range workspace.liveSourceEdges {
			if f.capacity[e] > 1e-8 {
				liveOpen = true
				break
			}
		}
		// Live generation/pumping serves each priority tier before reserves are opened.
		if hasStorage {
			for _, ref := range workspace.storageSources {
				f.capacity[ref.edge] = 0
			}
		}
		if liveOpen {
			f.max(source, sink)
		}
		if hasStorage {
			storageOpen := false
			for idx, ref := range workspace.storageSources {
				rem := math.Max(0, workspace.storageAmounts[idx]-f.capacity[ref.edge^1])
				f.capacity[ref.edge] = rem
				if rem > 1e-8 {
					storageOpen = true
				}
			}
			if storageOpen {
				f.max(source, sink)
			}
		} else if !liveOpen {
			break
		}
		start = end
	}
	amounts := func(refs []edgeRef) map[int]float64 {
		r := make(map[int]float64, minInt(len(refs), 64))
		for _, ref := range refs {
			if v := f.capacity[ref.edge^1]; v > 0 {
				r[int(ref.tile)] = v
			}
		}
		return r
	}
	out.delivered = amounts(workspace.receivers)
	out.supplied = amounts(workspace.sources)
	out.used = amounts(workspace.conduits)
	return out
}
func combineUsage(a, b map[int]float64) map[int]float64 {
	if len(b) == 0 {
		return a
	}
	r := copyMap(a)
	for i, n := range b {
		r[i] += n
	}
	return r
}
func chargeStorage(w *World, field string, sources []supply, main flowResult, stores []store, workspace *utilityWorkspace, preConduits []conduitCell) flowResult {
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
	return solveUtilityConduits(w, field, remaining, targets, main.used, workspace, preConduits)
}
func AnalyzeUtilities(w *World, status map[int]*Status) UtilityAnalysis {
	workspace := &utilityWorkspace{}
	stocks := factoryStocks(w)
	sparse := w.IsSparse()
	var pDemands, wDemands, genCap, pumpCap, treatCap []float64
	var spDemands, swDemands, sGenCap, sPumpCap, sTreatCap map[int]float64
	if sparse {
		spDemands = make(map[int]float64, len(status))
		swDemands = make(map[int]float64, len(status))
		sGenCap = map[int]float64{}
		sPumpCap = map[int]float64{}
		sTreatCap = map[int]float64{}
	} else {
		cellCount := w.CellCount()
		pDemands = make([]float64, cellCount)
		wDemands = make([]float64, cellCount)
		genCap = make([]float64, cellCount)
		pumpCap = make([]float64, cellCount)
		treatCap = make([]float64, cellCount)
	}
	getP := func(i int) float64 {
		if sparse {
			return spDemands[i]
		}
		return pDemands[i]
	}
	getW := func(i int) float64 {
		if sparse {
			return swDemands[i]
		}
		return wDemands[i]
	}
	type bldgInfo struct {
		i        int
		building Key
		road     bool
	}
	allBuildings := make([]bldgInfo, 0, len(status))
	cableConduits := make([]conduitCell, 0, len(status))
	pipeConduits := make([]conduitCell, 0, len(status))
	sewerConduits := make([]conduitCell, 0, len(status))
	consumers := make([]demand, 0, len(status))
	generators := []supply{}
	batteries, tanks := []store{}, []store{}
	solarFactor := 8 * (.65 + .35*math.Cos(float64(w.Month%12)/12*math.Pi*2))
	w.ForEachActiveTile(func(i int, t *Tile) {
		if u := t.U; u != 0 {
			if lvl := u & 3; lvl > 0 {
				cableConduits = append(cableConduits, conduitCell{int32(i), lvl})
			}
			if lvl := (u >> 2) & 3; lvl > 0 {
				pipeConduits = append(pipeConduits, conduitCell{int32(i), lvl})
			}
			if lvl := (u >> 4) & 3; lvl > 0 {
				sewerConduits = append(sewerConduits, conduitCell{int32(i), lvl})
			}
		}
		st := status[i]
		if st == nil {
			return
		}
		allBuildings = append(allBuildings, bldgInfo{i: i, building: t.Building, road: st.Road})
		p, d := UtilityDemand(*t)
		if t.Building == "factory" {
			factor := factoryPlan(w, *t, stocks[i]).UtilityFactor
			p *= factor
			d *= factor
		}
		if sparse {
			spDemands[i] = p
			swDemands[i] = d
		} else {
			pDemands[i] = p
			wDemands[i] = d
		}
		if !st.Road {
			return
		}
		consumers = append(consumers, demand{i, p, utilityPriority(t.Building)})
		switch t.Building {
		case "power":
			generators = append(generators, supply{i, 30, false})
			if sparse {
				sGenCap[i] = 30
			} else {
				genCap[i] = 30
			}
		case "solar":
			generators = append(generators, supply{i, solarFactor, false})
			if sparse {
				sGenCap[i] = solarFactor
			} else {
				genCap[i] = solarFactor
			}
		case "battery":
			batteries = append(batteries, store{i, t.Energy})
		case "tank":
			tanks = append(tanks, store{i, t.StoredWater})
		}
	})
	powerSources := append([]supply{}, generators...)
	for _, s := range batteries {
		powerSources = append(powerSources, supply{s.i, math.Min(8, s.stored), true})
	}
	power := solveUtilityConduits(w, "cable", powerSources, consumers, nil, workspace, cableConduits)
	powerCharge := chargeStorage(w, "cable", powerSources, power, batteries, workspace, cableConduits)
	powered := func(i int) bool {
		need := getP(i)
		return need == 0 || power.delivered[i] >= need-1e-7
	}
	pumps, treatment := []supply{}, []supply{}
	waterDemand := make([]demand, 0, len(consumers))
	for _, b := range allBuildings {
		if !b.road {
			continue
		}
		i := b.i
		if powered(i) {
			switch b.building {
			case "water":
				pumps = append(pumps, supply{i, 30, false})
				treatment = append(treatment, supply{i, 30, false})
				if sparse {
					sPumpCap[i] = 30
					sTreatCap[i] = 30
				} else {
					pumpCap[i] = 30
					treatCap[i] = 30
				}
			case "well":
				pumps = append(pumps, supply{i, 60, false})
				if sparse {
					sPumpCap[i] = 60
				} else {
					pumpCap[i] = 60
				}
			case "sewage":
				treatment = append(treatment, supply{i, 80, false})
				if sparse {
					sTreatCap[i] = 80
				} else {
					treatCap[i] = 80
				}
			}
		}
		waterDemand = append(waterDemand, demand{i, getW(i), utilityPriority(b.building)})
	}
	waterSources := append([]supply{}, pumps...)
	for _, s := range tanks {
		waterSources = append(waterSources, supply{s.i, math.Min(8, s.stored), true})
	}
	water := solveUtilityConduits(w, "pipe", waterSources, waterDemand, nil, workspace, pipeConduits)
	waterCharge := chargeStorage(w, "pipe", waterSources, water, tanks, workspace, pipeConduits)
	sewageDemand := make([]demand, len(waterDemand))
	for idx, c := range waterDemand {
		ratio := .8
		if w.TileAt(c.i).Building == "farm" {
			ratio = .1
		}
		sewageDemand[idx] = demand{c.i, water.delivered[c.i] * ratio, c.priority}
	}
	sewage := solveUtilityConduits(w, "sewer", treatment, sewageDemand, nil, workspace, sewerConduits)
	out := UtilityAnalysis{Services: make(map[int]UtilityService, len(status)), NetworkUsage: map[string]map[int]float64{"cable": combineUsage(power.used, powerCharge.used), "pipe": combineUsage(water.used, waterCharge.used), "sewer": sewage.used}, BatteryChanges: []Change{}, TankChanges: []Change{}}
	for _, b := range allBuildings {
		i := b.i
		p, d := getP(i), getW(i)
		ratio := .8
		if b.building == "farm" {
			ratio = .1
		}
		wDel := water.delivered[i]
		waste := wDel * ratio
		sDel := sewage.delivered[i]
		var gOut, pOut, tOut float64
		if sparse {
			gOut, pOut, tOut = sGenCap[i], sPumpCap[i], sTreatCap[i]
		} else {
			gOut, pOut, tOut = genCap[i], pumpCap[i], treatCap[i]
		}
		out.Services[i] = UtilityService{
			Power:          powered(i),
			Water:          wDel >= d-1e-7,
			Sewer:          sDel >= waste-1e-7,
			PowerDemand:    p,
			PowerDelivered: power.delivered[i],
			WaterDemand:    d,
			WaterDelivered: wDel,
			SewageDemand:   waste,
			SewageTreated:  sDel,
			PowerOutput:    gOut,
			WaterOutput:    pOut,
			SewageOutput:   tOut,
		}
	}
	r := &out.Report
	// Aggregate through the existing deterministic consumer/storage lists.
	// Map iteration makes floating totals vary across otherwise identical runs.
	for _, g := range generators {
		r.Power.Available += g.amount
		r.Power.Generated += power.supplied[g.i] + powerCharge.supplied[g.i]
	}
	for _, c := range consumers {
		r.Power.Delivered += power.delivered[c.i]
		r.Power.Demand += c.amount
	}
	for _, s := range batteries {
		r.Power.Charged += powerCharge.delivered[s.i]
		r.Power.Discharged += power.supplied[s.i]
		r.Power.Stored += s.stored
		r.Power.StorageCapacity += 24
		out.BatteryChanges = append(out.BatteryChanges, Change{s.i, powerCharge.delivered[s.i] - power.supplied[s.i]})
	}
	for _, p := range pumps {
		r.Water.Available += p.amount
		r.Water.Pumped += water.supplied[p.i] + waterCharge.supplied[p.i]
	}
	for _, c := range waterDemand {
		r.Water.Delivered += water.delivered[c.i]
		r.Water.Demand += c.amount
	}
	for _, s := range tanks {
		r.Water.Charged += waterCharge.delivered[s.i]
		r.Water.Discharged += water.supplied[s.i]
		r.Water.Stored += s.stored
		r.Water.StorageCapacity += 24
		out.TankChanges = append(out.TankChanges, Change{s.i, waterCharge.delivered[s.i] - water.supplied[s.i]})
	}
	for _, s := range treatment {
		r.Sewage.Capacity += s.amount
	}
	for _, c := range sewageDemand {
		r.Sewage.Treated += sewage.delivered[c.i]
		r.Sewage.Demand += c.amount
	}
	return out
}
func AdvanceStorage(w *World, a UtilityAnalysis) {
	for _, c := range a.BatteryChanges {
		t := w.MutTile(c.I)
		t.Energy = math.Max(0, math.Min(24, t.Energy+c.Delta))
	}
	for _, c := range a.TankChanges {
		t := w.MutTile(c.I)
		t.StoredWater = math.Max(0, math.Min(24, t.StoredWater+c.Delta))
	}
}
