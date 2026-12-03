package main

import (
	"fmt"
	"math"
	"sort"
)

type FoodStoreHandling struct {
	Required int     `json:"required"`
	Staff    float64 `json:"staff"`
	Factor   float64 `json:"factor"`
	Nominal  float64 `json:"nominal"`
	Limit    float64 `json:"limit"`
	Reason   string  `json:"reason"`
}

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
			store.Reason = "Services ready; farm-surplus intake also needs beginning-of-month logistics workers. Homes can draw from existing stock."
		}
		stores[i] = store
	}
	return stores
}

// Food transfers change its origin, never the city balance. Stores collect only
// farm surplus after current residents and accepted newcomers receive meals.
// Other stores and anonymous/border reserves are never chased as refill stock.
func fillFoodStores(w *World, a *Analysis, report *FoodReport, staff *laborAssignments) {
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
	if len(indices) > 0 {
		report.StoreHandling = map[int]FoodStoreHandling{}
	}
	for _, to := range indices {
		t := w.TileAt(to)
		if t.Building != "foodStore" {
			continue
		}
		store := foodStoreLimits(t)
		h := FoodStoreHandling{Required: BuildingJobs(w, t), Nominal: store.Handling}
		st := a.Status[to]
		if st != nil {
			h.Reason = st.Reason
			if st.Active {
				h.Factor = staff.fraction(st.Component, "transport")
				h.Staff = float64(h.Required) * h.Factor
				h.Reason = "Intake uses pooled beginning-of-month logistics staffing."
				if h.Factor == 0 {
					h.Reason = "No reachable logistics workers allocated at month start."
				}
			}
		}
		h.Limit = h.Nominal * h.Factor
		report.StoreHandling[to] = h
		if st == nil || !st.Active {
			continue
		}
		room := math.Min(h.Limit, math.Max(0, store.Capacity-foodAtStore(w, to)))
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

func validateFoodStoreHandling(w *World, r *FoodReport) error {
	if r.StoreHandling == nil {
		return nil
	} // Historical intake reports predate staffing.
	if len(r.StoreHandling) > w.CellCount() {
		return fmt.Errorf("too many food-store handling records")
	}
	for i, h := range r.StoreHandling {
		level := h.Required / 8
		if !w.validTile(i) || h.Required < 8 || h.Required > 24 || h.Required%8 != 0 || !nonnegative(h.Staff, h.Factor, h.Nominal, h.Limit) || !finite(h.Staff) || !finite(h.Factor) || !finite(h.Nominal) || !finite(h.Limit) || h.Factor > 1 || h.Nominal != catalog.Tools["foodStore"].FoodHandling*float64(level) || math.Abs(h.Staff-float64(h.Required)*h.Factor) > 1e-7 || math.Abs(h.Limit-h.Nominal*h.Factor) > 1e-7 || r.ByStore[i] > h.Limit+1e-7 {
			return fmt.Errorf("invalid food-store staffing or intake")
		}
	}
	for i := range r.ByStore {
		if _, ok := r.StoreHandling[i]; !ok {
			return fmt.Errorf("food store receipt without handling record")
		}
	}
	return nil
}
