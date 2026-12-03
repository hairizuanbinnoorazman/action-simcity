package main

import (
	"reflect"
	"testing"
)

// Preserved pre-optimization grid search. This deliberately retains the old
// adjacency and cost traversal as an exact route/source/time oracle.
func (r *goodsRouter) nearestReference(a *Analysis, to int, purpose string, onlyOrigin int) (int, []int, float64) {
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
	r.resetSearch()
	for _, end := range ends {
		c := r.stepCost(end)
		r.visit(end, c, end)
		r.heap.push(heapEntry{c, end})
	}
	for r.heap.Len() > 0 {
		cur := r.heap.pop()
		if cur.cost > r.distOf(cur.node) {
			continue
		}
		origin := -1
		if r.sparse {
			if o, ok := r.sparseOrigins[cur.node]; ok {
				origin = o
			}
		} else {
			origin = r.originsOnRoad[cur.node]
		}
		if origin >= 0 {
			// Guard against any external stock mutation without invalidateOrigins.
			if origin < len(stocks) && stocks[origin].Amount > 1e-7 {
				path := []int{cur.node}
				for r.prevOf(path[len(path)-1]) != path[len(path)-1] {
					path = append(path, r.prevOf(path[len(path)-1]))
				}
				return origin, path, cur.cost
			}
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
	return -1, nil, 0
}

func TestNearestCompactGraphMatchesOriginalGridSearch(t *testing.T) {
	for _, size := range []int{128, 1024} {
		w := newWorld(size)
		w.Money = 1000000
		for y := 60; y <= 70; y++ {
			for x := 20; x <= 40; x++ {
				if w.TileAt(y*size+x).Road == "" {
					put(t, w, x, y, "road")
				}
				if x%4 == 0 {
					put(t, w, x, y, "avenue")
				}
				for _, k := range []string{"cable", "pipe", "sewer"} {
					put(t, w, x, y, k)
				}
			}
		}
		for _, p := range []struct {
			x, y int
			kind string
		}{{20, 59, "power"}, {21, 59, "water"}, {22, 59, "factory"}, {38, 59, "factory"}, {30, 59, "shop"}, {22, 71, "farm"}, {38, 71, "foodStore"}, {30, 71, "cargoAirport"}, {30, 64, "rail"}} {
			put(t, w, p.x, p.y, p.kind)
		}
		w.Traffic = &TrafficState{Queues: map[int]TrafficBacklog{64*size + 29: {Load: TrafficLoad{Cars: 30, Freight: 10}, Since: 0}}}
		a := Analyze(w)
		left, right, farm, store := 59*size+22, 59*size+38, 71*size+22, 71*size+38
		for _, source := range []int{left, right, farm, store} {
			if a.Status[source] == nil || !a.Status[source].Active {
				t.Fatal("reference fixture source lacks services", size, source)
			}
		}
		w.GoodsStocks = []GoodsStock{{left, "factory", 20}, {right, "factory", 20}}
		w.FoodStocks = []GoodsStock{{farm, "farm", 20}, {store, "foodStore", 20}}
		for _, car := range []bool{false, true, false} {
			for _, food := range []bool{false, true} {
				for _, farmOnly := range []bool{false, true} {
					got, want := newGoodsRouter(w), newGoodsRouter(w)
					got.car = car
					want.car = car
					got.food = food
					want.food = food
					got.foodFarmOnly = farmOnly
					want.foodFarmOnly = farmOnly
					for _, to := range []int{59*size + 30, 71*size + 30, left, right, store} {
						for _, purpose := range []string{"shop", "air export", "food", "food storage"} {
							for _, only := range []int{-1, left, right, farm} {
								i, path, cost := got.nearest(a, to, purpose, only)
								j, expected, time := want.nearestReference(a, to, purpose, only)
								if i != j || !reflect.DeepEqual(path, expected) || cost != time {
									t.Fatalf("route/source/time changed: size%d car%v food%v farmOnly%v destination%d purpose%s origin%d: %d/%d %v/%v %.17g/%.17g", size, car, food, farmOnly, to, purpose, only, i, j, path, expected, cost, time)
								}
							}
						}
					}
				}
			}
		}
	}
}

func TestNearestSharedFrontageDoesNotBuildWholeRoadGraph(t *testing.T) {
	w := starter(t)
	put(t, w, 22, 65, "home")
	farm, home := 63*Size+22, 65*Size+22
	w.FoodStocks = []GoodsStock{{farm, "farm", 10}}
	a := Analyze(w)
	r, old := newGoodsRouter(w), newGoodsRouter(w)
	r.food = true
	old.food = true
	i, path, cost := r.nearest(a, home, "food", -1)
	j, expected, time := old.nearestReference(a, home, "food", -1)
	if i != j || i < 0 || !reflect.DeepEqual(path, expected) || cost != time || len(path) != 1 {
		t.Fatal("shared-frontage delivery changed", path, expected)
	}
	if r.compact != nil {
		t.Fatal("zero-expansion delivery built a whole-network graph")
	}
}

func TestNearestCompactScratchWrapsWithoutStaleDistances(t *testing.T) {
	for _, size := range []int{128, 1024} {
		w := newWorld(size)
		y := size / 2
		for x := 21; x <= 40; x++ {
			put(t, w, x, y, "road")
		}
		for _, p := range []struct {
			x    int
			kind string
		}{{20, "power"}, {21, "water"}, {23, "factory"}, {26, "shop"}, {35, "factory"}} {
			put(t, w, p.x, y-1, p.kind)
		}
		left, right, to := (y-1)*size+23, (y-1)*size+35, (y-1)*size+26
		w.GoodsStocks = []GoodsStock{{left, "factory", 20}, {right, "factory", 20}}
		a := Analyze(w)
		r := newGoodsRouter(w)
		if i, _, _ := r.nearest(a, to, "shop", -1); i < 0 || r.compact == nil {
			t.Fatal("fixture did not traverse the road graph")
		}
		if len(r.nearestDist) != r.compact.nodeCount {
			t.Fatal("search scratch is not road-sized")
		}
		r.nearestEpoch = ^uint32(0)
		for u := range r.nearestSeen {
			r.nearestSeen[u] = 1
			r.nearestDist[u] = 0
		}
		i, path, cost := r.nearest(a, to, "shop", right)
		old := newGoodsRouter(w)
		j, expected, time := old.nearestReference(a, to, "shop", right)
		if i < 0 || i != j || !reflect.DeepEqual(path, expected) || cost != time || r.nearestEpoch != 1 {
			t.Fatal("wrapped search reused stale distances", size, path, expected)
		}
	}
}
