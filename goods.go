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
		return (i%w.Size == 0 || i%w.Size == w.Size-1 || i/w.Size == 0 || i/w.Size == w.Size-1) && IsRoad(w.Tiles[i].Road)
	}
	st := a.Status[lot.Origin]
	return w.Tiles[lot.Origin].Building == Key(lot.Kind) && st != nil && st.Active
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
	touched, targetCells, originCells []int
	car                               bool
	costs                             []float64
	costsCar                          bool
	w                                 *World
	dist                              []float64
	prev                              []int
	targets                           []bool
	labels                            []int
	originsOnRoad                     []int
	originsValid                      bool
	originsFactoryOnly                bool
	originsOnly                       int
	originsStockLen                   int
	originsStockPtr                   *GoodsStock
	originsAnalysis                   *Analysis
	compHasOrigin                     []bool
	frontages                         map[int][]int
	heap                              routeHeap
}

func (r *goodsRouter) invalidateOrigins() {
	r.originsValid = false
}

func newGoodsRouter(w *World) *goodsRouter {
	r := &goodsRouter{w: w, dist: make([]float64, w.CellCount()), prev: make([]int, w.CellCount()), targets: make([]bool, w.CellCount()), originsOnRoad: make([]int, w.CellCount()), frontages: map[int][]int{}}
	for i := range r.dist {
		r.dist[i] = math.Inf(1)
		r.prev[i] = -1
		r.originsOnRoad[i] = -1
	}
	return r
}

// Only cells touched by the prior search need their scratch cleared. Targets
// and stock-origin indices have separate lifetimes; neither survives a query.
func (r *goodsRouter) resetSearch() {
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
	if math.IsInf(r.dist[i], 1) {
		r.touched = append(r.touched, i)
	}
	r.dist[i] = cost
	r.prev[i] = previous
}

func goodsEntrances(w *World, at int) []int {
	if IsRoad(w.Tiles[at].Road) && w.Tiles[at].Building == "" {
		return []int{at}
	}
	out := []int{}
	for _, i := range BuildingAdjacent(w, at) {
		if Front(w.Tiles[i].Road) {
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
	cost := 0.0
	if !r.car {
		cost = lorryStep(r.w.Tiles[i]) + trafficDelay(r.w, i, "freight")
	} else {
		cost = .8
		switch r.w.Tiles[i].Road {
		case "highway":
			cost = .3
		case "ramp":
			cost = .65
		case "busLane":
			cost = 1.2
		}
		cost = cost + roadCrossingWait(r.w.Tiles[i]) + trafficDelay(r.w, i, "car")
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
	if r.labels == nil {
		r.labels, _ = RoadComponents(r.w)
	}
	connected := false
	for _, s := range starts {
		for _, e := range ends {
			if r.labels[s] == r.labels[e] {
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
		r.targets[i] = true
		r.targetCells = append(r.targetCells, i)
	}
	for _, i := range starts {
		r.visit(i, r.stepCost(i), i)
		r.heap.push(heapEntry{r.dist[i], i})
	}
	for r.heap.Len() > 0 {
		cur := r.heap.pop()
		if cur.cost > r.dist[cur.node] {
			continue
		}
		if r.targets[cur.node] {
			path := []int{cur.node}
			for r.prev[path[len(path)-1]] != path[len(path)-1] {
				path = append(path, r.prev[path[len(path)-1]])
			}
			reverseInts(path)
			return path, cur.cost
		}
		for _, nb := range r.w.Adjacent(cur.node) {
			if !RoadConnection(r.w.Tiles[cur.node], r.w.Tiles[nb]) {
				continue
			}
			next := cur.cost + r.stepCost(nb)
			if next < r.dist[nb] {
				r.visit(nb, next, cur.node)
				r.heap.push(heapEntry{next, nb})
			}
		}
	}
	return nil, 0
}

// gatewayTree stores a single-source road Dijkstra tree from one origin (e.g. a
// passenger gateway), preserving exact tie-breaking via heap pop order.
type gatewayTree struct {
	dist  []float64
	prev  []int
	order []int
}

func (r *goodsRouter) treeFrom(from int) *gatewayTree {
	starts := r.frontage(from)
	if len(starts) == 0 {
		return nil
	}
	n := r.w.CellCount()
	dist := make([]float64, n)
	prev := make([]int, n)
	order := make([]int, n)
	inf := math.Inf(1)
	for i := range dist {
		dist[i] = inf
		prev[i] = -1
		order[i] = -1
	}
	var h routeHeap
	for _, s := range starts {
		c := r.stepCost(s)
		if c < dist[s] {
			dist[s] = c
			prev[s] = s
			h.push(heapEntry{c, s})
		}
	}
	popRank := 0
	for h.Len() > 0 {
		cur := h.pop()
		if cur.cost > dist[cur.node] {
			continue
		}
		if order[cur.node] < 0 {
			order[cur.node] = popRank
			popRank++
		}
		for _, nb := range r.w.Adjacent(cur.node) {
			if !RoadConnection(r.w.Tiles[cur.node], r.w.Tiles[nb]) {
				continue
			}
			next := cur.cost + r.stepCost(nb)
			if next < dist[nb] {
				dist[nb] = next
				prev[nb] = cur.node
				h.push(heapEntry{next, nb})
			}
		}
	}
	return &gatewayTree{dist: dist, prev: prev, order: order}
}

func (t *gatewayTree) bestEnd(ends []int) (int, float64) {
	if t == nil {
		return -1, 0
	}
	bestEnd, bestOrd := -1, -1
	for _, e := range ends {
		ord := t.order[e]
		if ord >= 0 && (bestOrd < 0 || ord < bestOrd) {
			bestOrd = ord
			bestEnd = e
		}
	}
	if bestEnd < 0 {
		return -1, 0
	}
	return bestEnd, t.dist[bestEnd]
}

func (t *gatewayTree) pathTo(ends []int) ([]int, float64) {
	end, cost := t.bestEnd(ends)
	if end < 0 {
		return nil, 0
	}
	path := []int{end}
	for t.prev[path[len(path)-1]] != path[len(path)-1] {
		path = append(path, t.prev[path[len(path)-1]])
	}
	reverseInts(path)
	return path, cost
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
			if w.Tiles[s.Origin].Building != Key(s.Kind) {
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
	ends := r.frontage(to)
	if len(ends) == 0 {
		return -1, nil, 0
	}
	if r.labels == nil {
		if a != nil && len(a.RoadLabels) == r.w.CellCount() {
			r.labels = a.RoadLabels
		} else {
			r.labels, _ = RoadComponents(r.w)
		}
	}
	factoryOnly := purpose == "port export" || purpose == "air export"
	var stockPtr *GoodsStock
	if len(r.w.GoodsStocks) > 0 {
		stockPtr = &r.w.GoodsStocks[0]
	}
	if !r.originsValid || r.originsFactoryOnly != factoryOnly || r.originsOnly != onlyOrigin || r.originsStockLen != len(r.w.GoodsStocks) || r.originsStockPtr != stockPtr || r.originsAnalysis != a {
		for _, i := range r.originCells {
			r.originsOnRoad[i] = -1
		}
		r.originCells = r.originCells[:0]
		clear(r.compHasOrigin)
		for j, lot := range r.w.GoodsStocks {
			if lot.Amount <= 1e-7 || (onlyOrigin >= 0 && lot.Origin != onlyOrigin) || !goodsSourceOpen(r.w, a, lot) {
				continue
			}
			if factoryOnly && lot.Kind != "factory" {
				continue
			}
			for _, start := range r.frontage(lot.Origin) {
				if r.originsOnRoad[start] < 0 {
					r.originsOnRoad[start] = j
					r.originCells = append(r.originCells, start)
					c := r.labels[start]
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
		r.originsStockLen = len(r.w.GoodsStocks)
		r.originsStockPtr = stockPtr
		r.originsAnalysis = a
	}
	candidates := false
	for _, end := range ends {
		if c := r.labels[end]; c >= 0 && c < len(r.compHasOrigin) && r.compHasOrigin[c] {
			candidates = true
			break
		}
	}
	if !candidates {
		return -1, nil, 0
	}
	r.resetSearch()
	for _, end := range ends {
		r.visit(end, r.stepCost(end), end)
		r.heap.push(heapEntry{r.dist[end], end})
	}
	for r.heap.Len() > 0 {
		cur := r.heap.pop()
		if cur.cost > r.dist[cur.node] {
			continue
		}
		if origin := r.originsOnRoad[cur.node]; origin >= 0 {
			// Guard against any external stock mutation without invalidateOrigins.
			if origin < len(r.w.GoodsStocks) && r.w.GoodsStocks[origin].Amount > 1e-7 {
				path := []int{cur.node}
				for r.prev[path[len(path)-1]] != path[len(path)-1] {
					path = append(path, r.prev[path[len(path)-1]])
				}
				return origin, path, cur.cost
			}
		}
		for _, nb := range r.w.Adjacent(cur.node) {
			if !RoadConnection(r.w.Tiles[cur.node], r.w.Tiles[nb]) {
				continue
			}
			next := cur.cost + r.stepCost(nb)
			if next < r.dist[nb] {
				r.visit(nb, next, cur.node)
				r.heap.push(heapEntry{next, nb})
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
