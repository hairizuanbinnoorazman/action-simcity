package main

import (
	"fmt"
	"math"
)

// FoodStocks are subsets of Food, sharing the provenance record shape with
// goods but using a separate inventory and source-kind validation.
type FoodSupply struct {
	Farms      map[int]FarmDeliveryAccess `json:"farms,omitempty"`
	Stores     map[int]FoodStoreState     `json:"stores,omitempty"`
	Located    float64                    `json:"located"`
	Unlocated  float64                    `json:"unlocated"`
	Components map[int]bool               `json:"components"`
}
type FoodHome struct {
	Need      float64 `json:"need"`
	Delivered float64 `json:"delivered"`
	Unlocated float64 `json:"unlocated"`
}
type FoodReport struct {
	Imported         float64                   `json:"imported,omitempty"`
	ImportsByGateway map[int]float64           `json:"importsByGateway,omitempty"`
	StoreHandling    map[int]FoodStoreHandling `json:"storeHandling,omitempty"`
	Farms            map[int]FarmHarvest       `json:"farms,omitempty"`
	HarvestWorkers   int                       `json:"harvestWorkers,omitempty"`
	Stored           float64                   `json:"stored,omitempty"`
	ByStore          map[int]float64           `json:"byStore,omitempty"`
	Requested        float64                   `json:"requested"`
	Delivered        float64                   `json:"delivered"`
	UnlocatedUsed    float64                   `json:"unlocatedUsed"`
	Unmet            float64                   `json:"unmet"`
	Lost             float64                   `json:"lost"`
	Homes            map[int]FoodHome          `json:"homes"`
	RoadPasses       map[int]float64           `json:"roadPasses"`
	Movements        []GoodsMovement           `json:"movements"`
}

func locatedFood(w *World) float64 {
	total := 0.0
	for _, s := range w.FoodStocks {
		total += s.Amount
	}
	return total
}
func addFoodStock(w *World, at int, kind string, amount float64) {
	if amount <= 0 {
		return
	}
	for j := range w.FoodStocks {
		s := &w.FoodStocks[j]
		if s.Origin == at && s.Kind == kind {
			s.Amount += amount
			return
		}
	}
	w.FoodStocks = append(w.FoodStocks, GoodsStock{at, kind, amount})
}
func compactFoodStocks(w *World) {
	stocks := w.FoodStocks[:0]
	for _, s := range w.FoodStocks {
		if s.Amount > 1e-7 {
			stocks = append(stocks, s)
		}
	}
	w.FoodStocks = stocks
}
func discardFoodStock(w *World, at int) float64 {
	lost := 0.0
	for j := range w.FoodStocks {
		if w.FoodStocks[j].Origin == at {
			lost += w.FoodStocks[j].Amount
			w.FoodStocks[j].Amount = 0
		}
	}
	w.Food = math.Max(0, w.Food-lost)
	compactFoodStocks(w)
	return lost
}

// Regional transfers remain abstract, but must retire the stock they spend.
func consumeFood(w *World, amount float64) {
	amount = math.Min(amount, w.Food)
	remaining := math.Max(0, amount-math.Max(0, w.Food-locatedFood(w)))
	for j := range w.FoodStocks {
		used := math.Min(remaining, w.FoodStocks[j].Amount)
		w.FoodStocks[j].Amount -= used
		remaining -= used
	}
	w.Food -= amount
	compactFoodStocks(w)
}
func AnalyzeFoodSupply(w *World, a *Analysis) *FoodSupply {
	f := &FoodSupply{Located: locatedFood(w), Components: map[int]bool{}}
	f.Unlocated = math.Max(0, w.Food-f.Located)
	f.Stores = analyzeFoodStores(w, a)
	for _, lot := range w.FoodStocks {
		if lot.Amount <= 1e-7 || !goodsSourceOpen(w, a, lot) {
			continue
		}
		for _, front := range goodsEntrances(w, lot.Origin) {
			if c := a.RoadLabel(front); c >= 0 {
				f.Components[c] = true
			}
		}
	}
	return f
}
func (f *FoodSupply) reachable(w *World, a *Analysis, home int) bool {
	if f == nil {
		return false
	}
	if f.Unlocated > 1e-7 {
		return true
	}
	for _, front := range goodsEntrances(w, home) {
		if f.Components[a.RoadLabel(front)] {
			return true
		}
	}
	return false
}
func newFoodReport() *FoodReport {
	return &FoodReport{Homes: map[int]FoodHome{}, RoadPasses: map[int]float64{}, Movements: []GoodsMovement{}}
}
func deliverHouseholdFood(w *World, a *Analysis, router *goodsRouter, r *FoodReport, to int, amount float64) {
	h := r.Homes[to]
	h.Need += amount
	need := amount
	r.Requested += amount
	for need > 1e-7 && w.Food > 1e-7 {
		j, path, minutes := router.nearest(a, to, "food", -1)
		if j < 0 {
			break
		}
		lot := &w.FoodStocks[j]
		used := math.Min(need, math.Min(lot.Amount, w.Food))
		from := lot.Origin
		lot.Amount -= used
		w.Food -= used
		need -= used
		h.Delivered += used
		r.Delivered += used
		for _, cell := range path {
			r.RoadPasses[cell] += used / 6 * 2
		}
		if len(r.Movements) < 120 {
			r.Movements = append(r.Movements, GoodsMovement{from, to, used, "food", append([]int{}, path...), minutes})
		}
		if lot.Amount <= 1e-7 {
			router.invalidateOrigins()
			compactFoodStocks(w)
		}
	}
	if need > 1e-7 {
		used := math.Min(need, math.Max(0, w.Food-locatedFood(w)))
		w.Food -= used
		need -= used
		h.Delivered += used
		h.Unlocated += used
		r.UnlocatedUsed += used
	}
	r.Unmet += math.Max(0, need)
	r.Homes[to] = h
}
func distributeFood(w *World, a *Analysis) *FoodReport {
	report := newFoodReport()
	router := newGoodsRouter(w)
	router.food = true
	w.ForEachActiveTile(func(i int, t *Tile) {
		if t.Building == "home" && t.Pop > 0 {
			deliverHouseholdFood(w, a, router, report, i, float64(t.Pop)*.12)
		}
	})
	return report
}

// One monthly allocation stages food on detached inventory only. Tile/chunk
// geometry is shared read-only, avoiding a second dense or sparse world clone.
// Existing residents eat first; accepted arrivals then consume whole meals from
// the same remaining stock. No reservation survives the monthly update.
type monthlyFoodPlan struct {
	stock    World
	analysis *Analysis
	router   *goodsRouter
	report   *FoodReport
}

func newMonthlyFoodPlan(w *World, a *Analysis) *monthlyFoodPlan {
	p := &monthlyFoodPlan{stock: *w, analysis: a, report: newFoodReport()}
	p.stock.FoodStocks = append([]GoodsStock(nil), w.FoodStocks...)
	p.router = newGoodsRouter(&p.stock)
	p.router.food = true
	w.ForEachActiveTile(func(i int, t *Tile) {
		if t.Building == "home" && t.Pop > 0 {
			deliverHouseholdFood(&p.stock, a, p.router, p.report, i, float64(t.Pop)*.12)
		}
	})
	return p
}
func (p *monthlyFoodPlan) admit(home, requested int) int {
	if requested <= 0 {
		return 0
	}
	w, a := &p.stock, p.analysis
	components := map[int]bool{}
	for _, front := range goodsEntrances(w, home) {
		if c := a.RoadLabel(front); c >= 0 {
			components[c] = true
		}
	}
	available := math.Max(0, w.Food-locatedFood(w))
	for _, lot := range w.FoodStocks {
		if lot.Amount <= 1e-7 || !goodsSourceOpen(w, a, lot) {
			continue
		}
		for _, front := range goodsEntrances(w, lot.Origin) {
			if components[a.RoadLabel(front)] {
				available += lot.Amount
				break
			}
		}
	}
	admitted := minInt(requested, maxInt(0, int(math.Floor((math.Min(available, w.Food)+1e-9)/.12))))
	if admitted > 0 {
		deliverHouseholdFood(w, a, p.router, p.report, home, float64(admitted)*.12)
	}
	return admitted
}
func (p *monthlyFoodPlan) commit(w *World) *FoodReport {
	w.Food = p.stock.Food
	w.FoodStocks = p.stock.FoodStocks
	return p.report
}

func validateFood(w *World) error {
	if len(w.FoodStocks) > w.CellCount() {
		return fmt.Errorf("too many food origins")
	}
	type foodOrigin struct {
		tile int
		kind string
	}
	seen := map[foodOrigin]bool{}
	for _, s := range w.FoodStocks {
		if !w.validTile(s.Origin) || !finite(s.Amount) || s.Amount <= 0 || s.Amount > 1e12 || seen[foodOrigin{s.Origin, s.Kind}] {
			return fmt.Errorf("invalid food stock")
		}
		seen[foodOrigin{s.Origin, s.Kind}] = true
		switch s.Kind {
		case "farm", "foodStore", "cargoPort", "cargoAirport":
			if s.Kind == "foodStore" && s.Amount > foodStoreLimits(w.TileAt(s.Origin)).Capacity+1e-6 {
				return fmt.Errorf("food store over capacity")
			}
			if w.TileAt(s.Origin).Building != Key(s.Kind) {
				return fmt.Errorf("food origin no longer exists")
			}
		case "border":
			i := s.Origin
			if i%w.Size != 0 && i%w.Size != w.Size-1 && i/w.Size != 0 && i/w.Size != w.Size-1 {
				return fmt.Errorf("food border origin is not on map edge")
			}
		default:
			return fmt.Errorf("invalid food origin kind")
		}
	}
	if locatedFood(w) > w.Food+1e-6 {
		return fmt.Errorf("located food exceeds available food")
	}
	r := w.Last.FoodLogistics
	if r == nil {
		return nil
	}
	if err := validateFarmHarvest(w, r); err != nil {
		return err
	}
	if !nonnegative(r.Requested, r.Delivered, r.UnlocatedUsed, r.Unmet, r.Lost, r.Stored) || !finite(r.Requested) || !finite(r.Delivered) || !finite(r.UnlocatedUsed) || !finite(r.Unmet) || !finite(r.Lost) || !finite(r.Stored) || math.Abs(r.Requested-r.Delivered-r.UnlocatedUsed-r.Unmet) > 1e-6 {
		return fmt.Errorf("invalid food ledger")
	}
	if len(r.Homes) > w.CellCount() || len(r.RoadPasses) > w.CellCount() || len(r.Movements) > 120 || len(r.ByStore) > w.CellCount() {
		return fmt.Errorf("invalid food report size")
	}
	requested, delivered, unlocated := 0.0, 0.0, 0.0
	for i, h := range r.Homes {
		if !w.validTile(i) || !nonnegative(h.Need, h.Delivered, h.Unlocated) || !finite(h.Need) || !finite(h.Delivered) || !finite(h.Unlocated) || h.Delivered > h.Need+1e-6 || h.Unlocated > h.Delivered+1e-6 {
			return fmt.Errorf("invalid household food")
		}
		requested += h.Need
		delivered += h.Delivered
		unlocated += h.Unlocated
	}
	if math.Abs(requested-r.Requested) > 1e-6 || math.Abs(delivered-r.Delivered-r.UnlocatedUsed) > 1e-6 || math.Abs(unlocated-r.UnlocatedUsed) > 1e-6 {
		return fmt.Errorf("household food does not reconcile")
	}
	for i, n := range r.RoadPasses {
		if !w.validTile(i) || !finite(n) || n < 0 || n > 1e12 {
			return fmt.Errorf("invalid food road passes")
		}
	}
	if err := validateFoodStoreHandling(w, r); err != nil {
		return err
	}
	if !finite(r.Imported) || r.Imported < 0 || r.Imported > 1e12 || len(r.ImportsByGateway) > w.CellCount() {
		return fmt.Errorf("invalid food imports report")
	}
	imported := 0.0
	for i, n := range r.ImportsByGateway {
		if !w.validTile(i) || !finite(n) || n < 0 || n > 1e12 {
			return fmt.Errorf("invalid food gateway receipts")
		}
		imported += n
	}
	if math.Abs(imported-r.Imported) > 1e-6 {
		return fmt.Errorf("food import receipts do not reconcile")
	}
	stored := 0.0
	for i, n := range r.ByStore {
		if !w.validTile(i) || !finite(n) || n < 0 || n > 1e12 {
			return fmt.Errorf("invalid food store receipts")
		}
		stored += n
	}
	if math.Abs(stored-r.Stored) > 1e-6 {
		return fmt.Errorf("food store receipts do not reconcile")
	}
	sampled, sampledStorage := 0.0, 0.0
	for _, m := range r.Movements {
		if m.Purpose == "food storage" {
			sampledStorage += m.Amount
		} else {
			sampled += m.Amount
		}
		if !w.validTile(m.From) || !w.validTile(m.To) || (m.Purpose != "food" && m.Purpose != "food storage") || !finite(m.Amount) || m.Amount <= 0 || !finite(m.Minutes) || m.Minutes < 0 || len(m.Path) == 0 || len(m.Path) > w.CellCount() {
			return fmt.Errorf("invalid food movement")
		}
		for j, i := range m.Path {
			if !w.validTile(i) || (j > 0 && absInt(i%w.Size-m.Path[j-1]%w.Size)+absInt(i/w.Size-m.Path[j-1]/w.Size) != 1) {
				return fmt.Errorf("invalid food path")
			}
		}
	}
	if sampled > r.Delivered+1e-6 || sampledStorage > r.Stored+1e-6 || math.Abs(w.Last.FoodConsumption-r.Delivered-r.UnlocatedUsed) > 1e-6 {
		return fmt.Errorf("food deliveries do not reconcile")
	}
	return nil
}
