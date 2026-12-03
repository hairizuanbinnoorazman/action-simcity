package main

import (
	"math"
	"sort"
)

type FoodStoreState struct {
	Stored   float64 `json:"stored"`
	Capacity float64 `json:"capacity"`
	Handling float64 `json:"handling"`
	Active   bool    `json:"active"`
	Reason   string  `json:"reason"`
}

func foodStoreLimits(t Tile) FoodStoreState {
	def := catalog.Tools["foodStore"]
	level := float64(BuildingLevel(t))
	return FoodStoreState{Capacity: def.FoodCapacity * level, Handling: def.FoodHandling * level}
}
func foodAtStore(w *World, at int) float64 {
	total := 0.0
	for _, lot := range w.FoodStocks {
		if lot.Origin == at && lot.Kind == "foodStore" {
			total += lot.Amount
		}
	}
	return total
}
func analyzeFoodStores(w *World, a *Analysis) map[int]FoodStoreState {
	stores := map[int]FoodStoreState{}
	for i, st := range a.Status {
		t := w.TileAt(i)
		if t.Building != "foodStore" {
			continue
		}
		store := foodStoreLimits(t)
		store.Stored = foodAtStore(w, i)
		store.Active = st.Active
		switch {
		case !st.Active:
			store.Reason = st.Reason
		case store.Stored >= store.Capacity-1e-7:
			store.Reason = "Full; households can draw from this reserve."
		default:
			store.Reason = "Collects reachable farm surplus after household meals; homes can use this reserve."
		}
		stores[i] = store
	}
	return stores
}

// Food transfers change its origin, never the city balance. Stores collect only
// farm surplus after current residents and accepted newcomers receive meals.
// Other stores and anonymous/border reserves are never chased as refill stock.
func fillFoodStores(w *World, a *Analysis, report *FoodReport) {
	var router *goodsRouter
	stores := a.FoodSupply
	if stores == nil {
		stores = AnalyzeFoodSupply(w, a)
	}
	indices := make([]int, 0, len(stores.Stores))
	for at := range stores.Stores {
		indices = append(indices, at)
	}
	sort.Ints(indices)
	for _, to := range indices {
		t := w.TileAt(to)
		if t.Building != "foodStore" || a.Status[to] == nil || !a.Status[to].Active {
			continue
		}
		store := foodStoreLimits(t)
		room := math.Min(store.Handling, math.Max(0, store.Capacity-foodAtStore(w, to)))
		if room <= 1e-7 {
			continue
		}
		if router == nil {
			router = newGoodsRouter(w)
			router.food = true
			router.foodFarmOnly = true
		}
		for room > 1e-7 {
			j, path, minutes := router.nearest(a, to, "food storage", -1)
			if j < 0 {
				break
			}
			lot := &w.FoodStocks[j]
			amount := math.Min(room, lot.Amount)
			from := lot.Origin
			lot.Amount -= amount
			empty := lot.Amount <= 1e-7
			if empty {
				router.invalidateOrigins()
				compactFoodStocks(w)
			}
			addFoodStock(w, to, "foodStore", amount)
			room -= amount
			report.Stored += amount
			if report.ByStore == nil {
				report.ByStore = map[int]float64{}
			}
			report.ByStore[to] += amount
			for _, cell := range path {
				report.RoadPasses[cell] += amount / 6 * 2
			}
			if len(report.Movements) < 120 {
				report.Movements = append(report.Movements, GoodsMovement{from, to, amount, "food storage", append([]int{}, path...), minutes})
			}
		}
	}
}
