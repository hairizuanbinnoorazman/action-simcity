package main

import (
	"fmt"
	"math"
)

// GoodsStock is part of Goods, not additional inventory. Missing provenance in
// older saves remains unlocated stock; it never creates a road movement.
type GoodsStock struct {
	Origin int     `json:"origin"`
	Kind   string  `json:"kind"`
	Amount float64 `json:"amount"`
}
type GoodsMovement struct {
	From    int     `json:"from"`
	To      int     `json:"to"`
	Amount  float64 `json:"amount"`
	Purpose string  `json:"purpose"`
	Path    []int   `json:"path"`
	Minutes float64 `json:"minutes"`
}
type GoodsDemand struct {
	To      int     `json:"to"`
	Amount  float64 `json:"amount"`
	Purpose string  `json:"purpose"`
}
type GoodsReport struct {
	Factories          map[int]FactoryProduction `json:"factories,omitempty"`
	ImportsByGateway   map[int]float64           `json:"importsByGateway,omitempty"`
	UnmetBySite        map[int]float64           `json:"unmetBySite,omitempty"`
	UnlocatedPurchases map[int]float64           `json:"unlocatedPurchases,omitempty"`
	Unmet              float64                   `json:"unmet"`
	Unsupplied         []GoodsDemand             `json:"unsupplied"`
	Imported           float64                   `json:"imported"`
	Delivered          float64                   `json:"delivered"`
	UnlocatedUsed      float64                   `json:"unlocatedUsed"`
	// All movements count here, even when the display sample is full. Six goods
	// per lorry load, plus an empty return, expressed as monthly pass equivalents.
	RoadPasses map[int]float64 `json:"roadPasses"`
	Movements  []GoodsMovement `json:"movements"`
	router     *goodsRouter
	shopSales  map[int]float64
}

func newGoodsReport(w *World) *GoodsReport {
	return &GoodsReport{Factories: map[int]FactoryProduction{}, RoadPasses: map[int]float64{}, Movements: []GoodsMovement{}, router: newGoodsRouter(w), shopSales: map[int]float64{}}
}
func locatedGoods(w *World) float64 {
	total := 0.0
	for _, lot := range w.GoodsStocks {
		total += lot.Amount
	}
	return total
}
func addGoodsStock(w *World, origin int, kind string, amount float64) {
	if amount <= 0 {
		return
	}
	for j := range w.GoodsStocks {
		lot := &w.GoodsStocks[j]
		if lot.Origin == origin && lot.Kind == kind {
			lot.Amount += amount
			return
		}
	}
	w.GoodsStocks = append(w.GoodsStocks, GoodsStock{origin, kind, amount})
}
func compactGoodsStocks(w *World) {
	stocks := w.GoodsStocks[:0]
	for _, lot := range w.GoodsStocks {
		if lot.Amount > 1e-7 {
			stocks = append(stocks, lot)
		}
	}
	w.GoodsStocks = stocks
}
func detachGoodsStock(w *World, at int) {
	for j := range w.GoodsStocks {
		if w.GoodsStocks[j].Origin == at {
			w.GoodsStocks[j].Amount = 0
		}
	}
	compactGoodsStocks(w)
}

// Non-road consumption (e.g. rocket construction) must retire provenance too.
func consumeGoods(w *World, amount float64) {
	amount = math.Min(amount, w.Goods)
	unknown := math.Max(0, w.Goods-locatedGoods(w))
	remaining := math.Max(0, amount-unknown)
	for j := range w.GoodsStocks {
		used := math.Min(remaining, w.GoodsStocks[j].Amount)
		w.GoodsStocks[j].Amount -= used
		remaining -= used
	}
	w.Goods -= amount
	compactGoodsStocks(w)
}
func goodsSourceOpen(w *World, a *Analysis, lot GoodsStock) bool {
	if !w.validTile(lot.Origin) {
		return false
	}
	if lot.Kind == "border" {
		i := lot.Origin
		return (i%w.Size == 0 || i%w.Size == w.Size-1 || i/w.Size == 0 || i/w.Size == w.Size-1) && IsRoad(w.TileAt(i).Road)
	}
	st := a.Status[lot.Origin]
	return w.TileAt(lot.Origin).Building == Key(lot.Kind) && st != nil && st.Active
}

// Legacy local purchases remain usable, but are explicitly unlocated. Gateways
// and train dispatch never turn anonymous stock into a claimed freight origin.
func deliverGoods(w *World, a *Analysis, r *GoodsReport, to int, need float64, purpose string, legacy bool, onlyOrigin int) float64 {
	delivered := 0.0
	if legacy {
		used := math.Min(need, math.Max(0, w.Goods-locatedGoods(w)))
		w.Goods -= used
		need -= used
		delivered += used
		r.UnlocatedUsed += used
		if used > 0 {
			if r.UnlocatedPurchases == nil {
				r.UnlocatedPurchases = map[int]float64{}
			}
			r.UnlocatedPurchases[to] += used
		}
	}

	emptied := false
	for need > 1e-7 && w.Goods > 1e-7 {
		j, path, minutes := r.router.nearest(a, to, purpose, onlyOrigin)
		if j < 0 {
			break
		}
		lot := &w.GoodsStocks[j]
		amount := math.Min(w.Goods, math.Min(need, lot.Amount))
		lot.Amount -= amount
		w.Goods -= amount
		need -= amount
		delivered += amount
		if lot.Amount <= 1e-7 {
			emptied = true
			r.router.invalidateOrigins()
		}
		recordGoodsMovement(r, lot.Origin, to, amount, purpose, path, minutes)
	}
	if emptied {
		compactGoodsStocks(w)
	}
	if need > 1e-7 && (purpose == "shop" || purpose == "mall") {
		r.Unmet += need
		if r.UnmetBySite == nil {
			r.UnmetBySite = map[int]float64{}
		}
		r.UnmetBySite[to] += need
		if len(r.Unsupplied) < 120 {
			r.Unsupplied = append(r.Unsupplied, GoodsDemand{to, need, purpose})
		}
	}
	return delivered
}
func recordGoodsMovement(r *GoodsReport, from, to int, amount float64, purpose string, path []int, minutes float64) {
	if amount <= 0 || from == to {
		return
	}
	r.Delivered += amount
	for _, cell := range path {
		r.RoadPasses[cell] += amount / 6 * 2
	}
	if len(r.Movements) < 120 {
		r.Movements = append(r.Movements, GoodsMovement{from, to, amount, purpose, append([]int{}, path...), minutes})
	}
}

// Reuse Dijkstra scratch across deliveries. Every building frontage is seeded,
// including 2x2 gateways; border-road endpoints are road cells themselves.
type goodsRouter struct {
	nearestDist                       []float64
	nearestPrev                       []int32
	nearestSeen                       []uint32
	nearestEpoch                      uint32
	food                              bool
	foodFarmOnly                      bool
	sparse                            bool
	touched, targetCells, originCells []int
	car                               bool
	costs                             []float64
	sparseCosts                       map[int]float64
	costsCar                          bool
	w                                 *World
	dist                              []float64
	prev                              []int
	targets                           []bool
	labels                            []int
	sparseLabels                      map[int]int
	originsOnRoad                     []int
	sparseDist                        map[int]float64
	sparsePrev                        map[int]int
	sparseTargets                     map[int]bool
	sparseOrigins                     map[int]int
	originsValid                      bool
	originsFactoryOnly                bool
	originsOnly                       int
	originsStockLen                   int
	originsStockPtr                   *GoodsStock
	originsAnalysis                   *Analysis
	compHasOrigin                     []bool
	frontages                         map[int][]int
	heap                              routeHeap
	compact                           *compactRoadGraph
}

// Generation markers reuse road-sized scratch without clearing the entire map.
func (r *goodsRouter) startNearestGraph(g *compactRoadGraph) {
	if len(r.nearestDist) != g.nodeCount {
		r.nearestDist = make([]float64, g.nodeCount)
		r.nearestPrev = make([]int32, g.nodeCount)
		r.nearestSeen = make([]uint32, g.nodeCount)
	}
	r.nearestEpoch++
	if r.nearestEpoch == 0 {
		clear(r.nearestSeen)
		r.nearestEpoch = 1
	}
}
func (r *goodsRouter) visitNearest(u int, cost float64, prev int) {
	r.nearestSeen[u] = r.nearestEpoch
	r.nearestDist[u] = cost
	r.nearestPrev[u] = int32(prev)
}

func (r *goodsRouter) invalidateOrigins() {
	r.originsValid = false
}

func newGoodsRouter(w *World) *goodsRouter {
	if w.IsSparse() {
		return &goodsRouter{
			sparse:        true,
			w:             w,
			sparseDist:    map[int]float64{},
			sparsePrev:    map[int]int{},
			sparseTargets: map[int]bool{},
			sparseOrigins: map[int]int{},
			sparseCosts:   map[int]float64{},
			frontages:     map[int][]int{},
		}
	}
	r := &goodsRouter{w: w, dist: make([]float64, w.CellCount()), prev: make([]int, w.CellCount()), targets: make([]bool, w.CellCount()), originsOnRoad: make([]int, w.CellCount()), frontages: map[int][]int{}}
	for i := range r.dist {
		r.dist[i] = math.Inf(1)
		r.prev[i] = -1
		r.originsOnRoad[i] = -1
	}
	return r
}

func (r *goodsRouter) ensureLabels(a *Analysis) {
	if r.sparse {
		if r.sparseLabels == nil {
			if a != nil && a.SparseRoadLabels != nil {
				r.sparseLabels = a.SparseRoadLabels
			} else {
				r.sparseLabels, _ = RoadComponentsSparse(r.w)
			}
		}
		return
	}
	if r.labels == nil {
		if a != nil && len(a.RoadLabels) == r.w.CellCount() {
			r.labels = a.RoadLabels
		} else {
			r.labels, _ = RoadComponents(r.w)
		}
	}
}

func (r *goodsRouter) labelOf(i int) int {
	if r.sparse {
		if c, ok := r.sparseLabels[i]; ok {
			return c
		}
		return -1
	}
	return r.labels[i]
}

// Only cells touched by the prior search need their scratch cleared. Targets
// and stock-origin indices have separate lifetimes; neither survives a query.
func (r *goodsRouter) resetSearch() {
	if r.sparse {
		clear(r.sparseDist)
		clear(r.sparsePrev)
		clear(r.sparseTargets)
		r.heap = r.heap[:0]
		return
	}
	for _, i := range r.touched {
		r.dist[i] = math.Inf(1)
		r.prev[i] = -1
	}
	r.touched = r.touched[:0]
	for _, i := range r.targetCells {
		r.targets[i] = false
	}
	r.targetCells = r.targetCells[:0]
	r.heap = r.heap[:0]
}
func (r *goodsRouter) visit(i int, cost float64, previous int) {
	if r.sparse {
		r.sparseDist[i] = cost
		r.sparsePrev[i] = previous
		return
	}
	if math.IsInf(r.dist[i], 1) {
		r.touched = append(r.touched, i)
	}
	r.dist[i] = cost
	r.prev[i] = previous
}

func (r *goodsRouter) distOf(i int) float64 {
	if r.sparse {
		if d, ok := r.sparseDist[i]; ok {
			return d
		}
		return math.Inf(1)
	}
	return r.dist[i]
}

func (r *goodsRouter) prevOf(i int) int {
	if r.sparse {
		return r.sparsePrev[i]
	}
	return r.prev[i]
}

func goodsEntrances(w *World, at int) []int {
	t := w.TileAt(at)
	if IsRoad(t.Road) && t.Building == "" {
		return []int{at}
	}
	out := []int{}
	for _, i := range BuildingAdjacent(w, at) {
		if nt := w.TilePtr(i); nt != nil && Front(nt.Road) {
			out = append(out, i)
		}
	}
	return out
}
func lorryStep(t Tile) float64 {
	speed := 1.6
	switch t.Road {
	case "highway":
		speed = .6
	case "ramp":
		speed = 1.2
	case "busLane":
		speed = 2.2
	case "avenue":
		speed = 1.4
	}
	return speed + roadCrossingWait(t)
}

// Roads and published congestion stay fixed for a router's monthly pass.
// Keep this cache private to the pass; commands and future months get a fresh
// router so road upgrades, crossings and queue changes are always re-read.
func (r *goodsRouter) stepCost(i int) float64 {
	if r.sparse {
		if r.costsCar != r.car {
			clear(r.sparseCosts)
			r.costsCar = r.car
		}
		if cost, ok := r.sparseCosts[i]; ok {
			return cost
		}
		t := r.w.TileAt(i)
		cost := 0.0
		if !r.car {
			cost = lorryStep(t) + trafficDelay(r.w, i, "freight")
		} else {
			cost = .8
			switch t.Road {
			case "highway":
				cost = .3
			case "ramp":
				cost = .65
			case "busLane":
				cost = 1.2
			}
			cost = cost + roadCrossingWait(t) + trafficDelay(r.w, i, "car")
		}
		r.sparseCosts[i] = cost
		return cost
	}
	if r.costs == nil {
		r.costs = make([]float64, r.w.CellCount())
		r.costsCar = r.car
	} else if r.costsCar != r.car {
		clear(r.costs)
		r.costsCar = r.car
	}
	if cost := r.costs[i]; cost > 0 {
		return cost
	}
	t := r.w.Tiles[i]
	cost := 0.0
	if !r.car {
		cost = lorryStep(t) + trafficDelay(r.w, i, "freight")
	} else {
		cost = .8
		switch t.Road {
		case "highway":
			cost = .3
		case "ramp":
			cost = .65
		case "busLane":
			cost = 1.2
		}
		cost = cost + roadCrossingWait(t) + trafficDelay(r.w, i, "car")
	}
	r.costs[i] = cost
	return cost
}

func (r *goodsRouter) path(from, to int) ([]int, float64) {
	starts, ends := r.frontage(from), r.frontage(to)
	if len(starts) == 0 || len(ends) == 0 {
		return nil, 0
	}

	// Roads are immutable within one monthly delivery pass. Reject disconnected
	// source candidates before resetting/searching the whole map.
	r.ensureLabels(nil)
	connected := false
	for _, s := range starts {
		ls := r.labelOf(s)
		if ls < 0 {
			continue
		}
		for _, e := range ends {
			if ls == r.labelOf(e) {
				connected = true
				break
			}
		}
	}
	if !connected {
		return nil, 0
	}
	r.resetSearch()
	for _, i := range ends {
		if r.sparse {
			r.sparseTargets[i] = true
		} else {
			r.targets[i] = true
			r.targetCells = append(r.targetCells, i)
		}
	}
	for _, i := range starts {
		c := r.stepCost(i)
		r.visit(i, c, i)
		r.heap.push(heapEntry{c, i})
	}
	for r.heap.Len() > 0 {
		cur := r.heap.pop()
		if cur.cost > r.distOf(cur.node) {
			continue
		}
		hit := false
		if r.sparse {
			hit = r.sparseTargets[cur.node]
		} else {
			hit = r.targets[cur.node]
		}
		if hit {
			path := []int{cur.node}
			for r.prevOf(path[len(path)-1]) != path[len(path)-1] {
				path = append(path, r.prevOf(path[len(path)-1]))
			}
			reverseInts(path)
			return path, cur.cost
		}
		ct := r.w.TileAt(cur.node)
		for _, nb := range r.w.Adjacent(cur.node) {
			nt := r.w.TilePtr(nb)
			if nt == nil || !RoadConnection(ct, *nt) {
				continue
			}
			next := cur.cost + r.stepCost(nb)
			if next < r.distOf(nb) {
				r.visit(nb, next, cur.node)
				r.heap.push(heapEntry{next, nb})
			}
		}
	}
	return nil, 0
}

// compactRoadGraph indexes only active road tiles (0..R-1) with flat CSR adjacency
// and precomputed per-node traversal costs. All Dijkstras run on L2-friendly flat slices
// with zero map lookups and exact physical-tile tie-breaking order.
type compactRoadGraph struct {
	car        bool
	sparse     bool
	nodeCount  int
	nodeToTile []int
	tileToNode map[int]int
	denseMap   []int32
	adjOffset  []int32
	adj        []int32
	cost       []float64
}

func (g *compactRoadGraph) nodeOf(tile int) int {
	if g == nil {
		return -1
	}
	if g.sparse {
		if u, ok := g.tileToNode[tile]; ok {
			return u
		}
		return -1
	}
	if tile < 0 || tile >= len(g.denseMap) {
		return -1
	}
	return int(g.denseMap[tile])
}

func (r *goodsRouter) compactGraph() *compactRoadGraph {
	if r.compact != nil && r.compact.car == r.car {
		return r.compact
	}
	w := r.w
	g := &compactRoadGraph{car: r.car, sparse: r.sparse}
	if r.sparse {
		g.tileToNode = map[int]int{}
		w.ForEachActiveTile(func(i int, t *Tile) {
			if IsRoad(t.Road) {
				u := len(g.nodeToTile)
				g.tileToNode[i] = u
				g.nodeToTile = append(g.nodeToTile, i)
			}
		})
	} else {
		g.denseMap = make([]int32, w.CellCount())
		for i := range g.denseMap {
			g.denseMap[i] = -1
		}
		for i := range w.Tiles {
			if IsRoad(w.Tiles[i].Road) {
				u := len(g.nodeToTile)
				g.denseMap[i] = int32(u)
				g.nodeToTile = append(g.nodeToTile, i)
			}
		}
	}
	n := len(g.nodeToTile)
	g.nodeCount = n
	g.adjOffset = make([]int32, n+1)
	g.adj = make([]int32, 0, n*4)
	g.cost = make([]float64, n)
	for u, tile := range g.nodeToTile {
		t := w.TileAt(tile)
		if !r.car {
			g.cost[u] = lorryStep(t) + trafficDelay(w, tile, "freight")
		} else {
			c := .8
			switch t.Road {
			case "highway":
				c = .3
			case "ramp":
				c = .65
			case "busLane":
				c = 1.2
			}
			g.cost[u] = c + roadCrossingWait(t) + trafficDelay(w, tile, "car")
		}
		g.adjOffset[u] = int32(len(g.adj))
		for _, nb := range w.Adjacent(tile) {
			v := g.nodeOf(nb)
			if v < 0 {
				continue
			}
			if RoadConnection(t, w.TileAt(nb)) {
				g.adj = append(g.adj, int32(v))
			}
		}
	}
	g.adjOffset[n] = int32(len(g.adj))
	r.compact = g
	return g
}

// gatewayTree stores a single-source road Dijkstra tree from one origin (e.g. a
// passenger gateway), preserving exact tie-breaking via heap pop order.
type gatewayTree struct {
	graph *compactRoadGraph
	dist  []float64
	prev  []int32
	order []int32
}

func (g *compactRoadGraph) treeFrom(starts []int) *gatewayTree {
	var h routeHeap
	return g.treeFromWithHeap(starts, &h)
}

func (g *compactRoadGraph) treeFromWithHeap(starts []int, hp *routeHeap) *gatewayTree {
	if g == nil || g.nodeCount == 0 || len(starts) == 0 {
		return nil
	}
	n := g.nodeCount
	dist := make([]float64, n)
	slab := make([]int32, n*2)
	prev := slab[:n]
	order := slab[n:]
	inf := math.Inf(1)
	for i := 0; i < n; i++ {
		dist[i] = inf
		prev[i] = -1
		order[i] = -1
	}
	h := (*hp)[:0]
	for _, s := range starts {
		u := g.nodeOf(s)
		if u < 0 {
			continue
		}
		c := g.cost[u]
		if c < dist[u] {
			dist[u] = c
			prev[u] = int32(u)
			h.push(heapEntry{c, u})
		}
	}
	var popRank int32
	adjOffset := g.adjOffset
	adj := g.adj
	cost := g.cost
	for h.Len() > 0 {
		cur := h.pop()
		u := cur.node
		if cur.cost > dist[u] {
			continue
		}
		if order[u] < 0 {
			order[u] = popRank
			popRank++
		}
		for e := adjOffset[u]; e < adjOffset[u+1]; e++ {
			v := int(adj[e])
			next := cur.cost + cost[v]
			if next < dist[v] {
				dist[v] = next
				prev[v] = int32(u)
				h.push(heapEntry{next, v})
			}
		}
	}
	*hp = h
	return &gatewayTree{graph: g, dist: dist, prev: prev, order: order}
}

func (r *goodsRouter) treeFrom(from int) *gatewayTree {
	starts := r.frontage(from)
	if len(starts) == 0 {
		return nil
	}
	return r.compactGraph().treeFrom(starts)
}

func (t *gatewayTree) bestEnd(ends []int) (int, float64) {
	if t == nil || t.graph == nil {
		return -1, 0
	}
	bestU, bestOrd := -1, int32(-1)
	for _, e := range ends {
		u := t.graph.nodeOf(e)
		if u < 0 {
			continue
		}
		ord := t.order[u]
		if ord >= 0 && (bestOrd < 0 || ord < bestOrd) {
			bestOrd = ord
			bestU = u
		}
	}
	if bestU < 0 {
		return -1, 0
	}
	return t.graph.nodeToTile[bestU], t.dist[bestU]
}

func (t *gatewayTree) pathTo(ends []int) ([]int, float64) {
	if t == nil || t.graph == nil {
		return nil, 0
	}
	bestU, bestOrd := -1, int32(-1)
	for _, e := range ends {
		u := t.graph.nodeOf(e)
		if u < 0 {
			continue
		}
		ord := t.order[u]
		if ord >= 0 && (bestOrd < 0 || ord < bestOrd) {
			bestOrd = ord
			bestU = u
		}
	}
	if bestU < 0 {
		return nil, 0
	}
	nodeToTile := t.graph.nodeToTile
	path := []int{nodeToTile[bestU]}
	cur := int32(bestU)
	for t.prev[cur] != cur {
		cur = t.prev[cur]
		path = append(path, nodeToTile[cur])
	}
	reverseInts(path)
	return path, t.dist[bestU]
}

func validateGoodsStocks(w *World) error {
	if len(w.GoodsStocks) > w.CellCount() {
		return fmt.Errorf("too many goods origins")
	}
	seen := map[int]bool{}
	for _, s := range w.GoodsStocks {
		if !w.validTile(s.Origin) || !finite(s.Amount) || s.Amount <= 0 || seen[s.Origin] {
			return fmt.Errorf("invalid goods stock")
		}
		seen[s.Origin] = true
		switch s.Kind {
		case "factory", "cargoPort", "cargoAirport", "freightTerminal":
			if w.TileAt(s.Origin).Building != Key(s.Kind) {
				return fmt.Errorf("goods origin no longer exists")
			}
		case "border":
			i := s.Origin
			if i%w.Size != 0 && i%w.Size != w.Size-1 && i/w.Size != 0 && i/w.Size != w.Size-1 {
				return fmt.Errorf("goods border origin is not on map edge")
			}
			// A demolished border keeps its stranded stock until rebuilt; no route is fabricated.
		default:
			return fmt.Errorf("invalid goods origin kind")
		}
	}
	if locatedGoods(w) > w.Goods+1e-6 {
		return fmt.Errorf("located goods exceed available goods")
	}
	return nil
}

func validateGoodsReport(w *World, r *GoodsReport) error {
	if r == nil {
		return nil
	}
	if err := validateFactoryProduction(w, r.Factories); err != nil {
		return err
	}
	for _, v := range []float64{r.Delivered, r.UnlocatedUsed, r.Imported, r.Unmet} {
		if !finite(v) || v < 0 || v > 1e12 {
			return fmt.Errorf("invalid goods report total")
		}
	}
	if len(r.Movements) > 120 || len(r.RoadPasses) > w.CellCount() || len(r.Unsupplied) > 120 {
		return fmt.Errorf("invalid goods report size")
	}
	for cell, n := range r.RoadPasses {
		if !w.validTile(cell) || !finite(n) || n < 0 || n > 1e12 {
			return fmt.Errorf("invalid road freight passes")
		}
	}
	for _, m := range r.Movements {
		if !w.validTile(m.From) || !w.validTile(m.To) || !finite(m.Amount) || m.Amount <= 0 || !finite(m.Minutes) || m.Minutes < 0 || len(m.Path) == 0 || len(m.Path) > w.CellCount() {
			return fmt.Errorf("invalid goods movement")
		}
		switch m.Purpose {
		case "shop", "mall", "port export", "air export", "rail first mile", "rail last mile":
		default:
			return fmt.Errorf("invalid goods movement purpose")
		}
		for j, cell := range m.Path {
			if !w.validTile(cell) || (j > 0 && absInt(cell%w.Size-m.Path[j-1]%w.Size)+absInt(cell/w.Size-m.Path[j-1]/w.Size) != 1) {
				return fmt.Errorf("invalid goods road path")
			}
		}
	}
	if len(r.UnlocatedPurchases) > w.CellCount() || len(r.UnmetBySite) > w.CellCount() || len(r.ImportsByGateway) > w.CellCount() {
		return fmt.Errorf("invalid unlocated purchase count")
	}
	imported := 0.0
	for i, n := range r.ImportsByGateway {
		if !w.validTile(i) || !finite(n) || n <= 0 || n > 48 {
			return fmt.Errorf("invalid gateway imports")
		}
		imported += n
	}
	if math.Abs(imported-r.Imported) > 1e-6 {
		return fmt.Errorf("gateway imports do not reconcile")
	}
	for i, n := range r.UnmetBySite {
		if !w.validTile(i) || !finite(n) || n < 0 || n > 1e12 {
			return fmt.Errorf("invalid unmet goods demand")
		}
	}
	for i, n := range r.UnlocatedPurchases {
		if !w.validTile(i) || !finite(n) || n < 0 || n > 1e12 {
			return fmt.Errorf("invalid unlocated purchase")
		}
	}
	for _, u := range r.Unsupplied {
		if !w.validTile(u.To) || !finite(u.Amount) || u.Amount <= 0 || (u.Purpose != "shop" && u.Purpose != "mall") {
			return fmt.Errorf("invalid unserved goods demand")
		}
	}
	return nil
}

// Reverse multi-source search stops at the cheapest reachable inventory site.
// This avoids both distant FIFO sourcing and all-pairs origin/destination paths.
func (r *goodsRouter) nearest(a *Analysis, to int, purpose string, onlyOrigin int) (int, []int, float64) {
	stocks := r.w.GoodsStocks
	if r.food {
		stocks = r.w.FoodStocks
	}
	ends := r.frontage(to)
	if len(ends) == 0 {
		return -1, nil, 0
	}
	r.ensureLabels(a)
	factoryOnly := purpose == "port export" || purpose == "air export"
	var stockPtr *GoodsStock
	if len(stocks) > 0 {
		stockPtr = &stocks[0]
	}
	if !r.originsValid || r.originsFactoryOnly != factoryOnly || r.originsOnly != onlyOrigin || r.originsStockLen != len(stocks) || r.originsStockPtr != stockPtr || r.originsAnalysis != a {
		if r.sparse {
			clear(r.sparseOrigins)
		} else {
			for _, i := range r.originCells {
				r.originsOnRoad[i] = -1
			}
			r.originCells = r.originCells[:0]
		}
		clear(r.compHasOrigin)
		for j, lot := range stocks {
			if r.foodFarmOnly && lot.Kind != "farm" {
				continue
			}
			if lot.Amount <= 1e-7 || (onlyOrigin >= 0 && lot.Origin != onlyOrigin) || !goodsSourceOpen(r.w, a, lot) {
				continue
			}
			if factoryOnly && lot.Kind != "factory" {
				continue
			}
			for _, start := range r.frontage(lot.Origin) {
				already := false
				if r.sparse {
					_, already = r.sparseOrigins[start]
					if !already {
						r.sparseOrigins[start] = j
					}
				} else {
					already = r.originsOnRoad[start] >= 0
					if !already {
						r.originsOnRoad[start] = j
						r.originCells = append(r.originCells, start)
					}
				}
				if !already {
					c := r.labelOf(start)
					if c >= 0 {
						if c >= len(r.compHasOrigin) {
							grown := make([]bool, c+1)
							copy(grown, r.compHasOrigin)
							r.compHasOrigin = grown
						}
						r.compHasOrigin[c] = true
					}
				}
			}
		}
		r.originsValid = true
		r.originsFactoryOnly = factoryOnly
		r.originsOnly = onlyOrigin
		r.originsStockLen = len(stocks)
		r.originsStockPtr = stockPtr
		r.originsAnalysis = a
	}
	candidates := false
	for _, end := range ends {
		if c := r.labelOf(end); c >= 0 && c < len(r.compHasOrigin) && r.compHasOrigin[c] {
			candidates = true
			break
		}
	}
	if !candidates {
		return -1, nil, 0
	}
	// The first popped frontage can return without graph construction. On first
	// expansion, remap heap IDs in place: costs/insertion order remain intact,
	// preserving the heap's cost-only ties and original neighbor/addition order.
	var graph *compactRoadGraph
	r.resetSearch()
	for _, end := range ends {
		c := r.stepCost(end)
		r.visit(end, c, end)
		r.heap.push(heapEntry{c, end})
	}
	for r.heap.Len() > 0 {
		cur := r.heap.pop()
		tile, u := cur.node, -1
		if graph == nil {
			if cur.cost > r.distOf(tile) {
				continue
			}
		} else {
			u = cur.node
			tile = graph.nodeToTile[u]
			if cur.cost > r.nearestDist[u] {
				continue
			}
		}
		origin := -1
		if r.sparse {
			if o, ok := r.sparseOrigins[tile]; ok {
				origin = o
			}
		} else {
			origin = r.originsOnRoad[tile]
		}
		if origin >= 0 {
			// Guard against any external stock mutation without invalidateOrigins.
			if origin < len(stocks) && stocks[origin].Amount > 1e-7 {
				path := []int{tile}
				if graph == nil {
					for r.prevOf(path[len(path)-1]) != path[len(path)-1] {
						path = append(path, r.prevOf(path[len(path)-1]))
					}
				} else {
					for int(r.nearestPrev[u]) != u {
						u = int(r.nearestPrev[u])
						path = append(path, graph.nodeToTile[u])
					}
				}
				return origin, path, cur.cost
			}
		}
		if graph == nil {
			graph = r.compactGraph()
			r.startNearestGraph(graph)
			for _, end := range ends {
				v := graph.nodeOf(end)
				r.visitNearest(v, r.distOf(end), v)
			}
			for j := range r.heap {
				r.heap[j].node = graph.nodeOf(r.heap[j].node)
			}
			u = graph.nodeOf(tile)
		}
		for e := graph.adjOffset[u]; e < graph.adjOffset[u+1]; e++ {
			v := int(graph.adj[e])
			next := cur.cost + graph.cost[v]
			if r.nearestSeen[v] != r.nearestEpoch || next < r.nearestDist[v] {
				r.visitNearest(v, next, u)
				r.heap.push(heapEntry{next, v})
			}
		}
	}
	return -1, nil, 0
}

func (r *goodsRouter) frontage(at int) []int {
	if cells, ok := r.frontages[at]; ok {
		return cells
	}
	cells := goodsEntrances(r.w, at)
	r.frontages[at] = cells
	return cells
}
