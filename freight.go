package main

import (
	"fmt"
	"math"
	"sort"
)

const freightStorage = 48.0
const freightThroughput = 12.0
const freightSpeed = 24

type FreightOrder struct {
	ID        int     `json:"id"`
	From      int     `json:"from"`
	To        int     `json:"to"`
	Amount    float64 `json:"amount"`
	Path      []int   `json:"path"`
	Remaining int     `json:"remaining"`
	Blocked   bool    `json:"blocked"`
}
type FreightState struct {
	NextID int            `json:"nextId"`
	Orders []FreightOrder `json:"orders"`
}
type FreightReport struct {
	catchments    map[int]int
	handled       map[int]float64
	Loaded        float64 `json:"loaded"`
	Unloaded      float64 `json:"unloaded"`
	RailSales     float64 `json:"railSales"`
	RoadSales     float64 `json:"roadSales"`
	Stored        float64 `json:"stored"`
	InTransit     float64 `json:"inTransit"`
	Blocked       int     `json:"blocked"`
	OperatingCost float64 `json:"operatingCost"`
}

type FreightTerminalAnalysis struct {
	Tile      int    `json:"tile"`
	Factories int    `json:"factories"`
	Shops     int    `json:"shops"`
	Peers     int    `json:"peers"`
	Reason    string `json:"reason"`
}
type FreightAnalysis struct {
	Assignments   map[int]int               `json:"assignments,omitempty"`
	NextPositions map[int]int               `json:"nextPositions,omitempty"`
	Terminals     []FreightTerminalAnalysis `json:"terminals"`
	catchments    map[int]int
}

func AnalyzeFreight(w *World, a *Analysis) *FreightAnalysis {
	out := &FreightAnalysis{NextPositions: map[int]int{}}
	if w.Freight != nil {
		for _, o := range w.Freight.Orders {
			position := len(o.Path) - 1 - o.Remaining
			if freightRouteOpen(w, a, o) {
				position = freightNextPosition(w, o)
			}
			out.NextPositions[o.ID] = position
		}
	}
	w.ForEachActiveTile(func(i int, t *Tile) {
		if t.Building == "freightTerminal" {
			out.Terminals = append(out.Terminals, FreightTerminalAnalysis{Tile: i, Reason: a.Status[i].Reason})
		}
	})
	if len(out.Terminals) == 0 {
		return nil
	}
	out.catchments = freightCatchments(w, a)
	out.Assignments = out.catchments
	var labels []int
	var sparseLabels map[int]int
	if w.IsSparse() {
		sparseLabels, _ = sparseComponentsWithEdges(w, func(t *Tile) bool { return t.Track == "rail" }, nil)
	} else {
		labels, _ = Components(w, func(t *Tile) bool { return t.Track == "rail" })
	}
	components := map[int]int{}
	members := map[int]int{}
	for _, t := range out.Terminals {
		if a.Status[t.Tile].Active {
			for _, nb := range w.Adjacent(t.Tile) {
				if nt := w.TilePtr(nb); nt != nil && nt.Track == "rail" {
					cid := -1
					if sparseLabels != nil {
						cid = sparseLabels[nb]
					} else {
						cid = labels[nb]
					}
					components[t.Tile] = cid
					members[cid]++
					break
				}
			}
		}
	}
	factories, shops := map[int]int{}, map[int]int{}
	for building, owner := range out.catchments {
		if w.TileAt(building).Building == "factory" {
			factories[owner]++
		} else {
			shops[owner]++
		}
	}
	for j := range out.Terminals {
		t := &out.Terminals[j]
		t.Factories, t.Shops = factories[t.Tile], shops[t.Tile]
		if component, ok := components[t.Tile]; ok {
			t.Peers = members[component] - 1
		}
		if a.Status[t.Tile].Active {
			if t.Peers == 0 {
				t.Reason = "Connect another supplied freight terminal with continuous heavy railway."
			} else if t.Factories == 0 && t.Shops == 0 {
				t.Reason = "No supplied factories or shops in this terminal's road catchment."
			}
		}
	}
	return out
}

// Assign factories and shops to their nearest supplied terminal over actual roads.
// Sorted terminal seeds make equal-distance choices deterministic.
func freightCatchments(w *World, a *Analysis) map[int]int {
	if w.IsSparse() {
		owner := map[int]int{}
		distance := map[int]int{}
		queue := []int{}
		w.ForEachActiveTile(func(i int, t *Tile) {
			st := a.Status[i]
			if t.Building != "freightTerminal" || st == nil || !st.Active {
				return
			}
			for _, road := range w.Adjacent(i) {
				if rt := w.TilePtr(road); rt != nil && Front(rt.Road) {
					if _, seen := owner[road]; !seen {
						owner[road] = i
						distance[road] = 0
						queue = append(queue, road)
					}
				}
			}
		})
		for q := 0; q < len(queue); q++ {
			cur := queue[q]
			ct := w.TileAt(cur)
			d := distance[cur]
			ow := owner[cur]
			for _, nb := range w.Adjacent(cur) {
				if _, seen := owner[nb]; seen {
					continue
				}
				if nt := w.TilePtr(nb); nt != nil && RoadConnection(ct, *nt) {
					owner[nb] = ow
					distance[nb] = d + 1
					queue = append(queue, nb)
				}
			}
		}
		out := map[int]int{}
		w.ForEachActiveTile(func(i int, t *Tile) {
			st := a.Status[i]
			if st == nil || !st.Active || (t.Building != "shop" && t.Building != "factory") {
				return
			}
			best, dist := -1, w.CellCount()+1
			for _, road := range BuildingAdjacent(w, i) {
				if rt := w.TilePtr(road); rt != nil && Front(rt.Road) {
					if ow, ok := owner[road]; ok && distance[road] < dist {
						best, dist = ow, distance[road]
					}
				}
			}
			if best >= 0 {
				out[i] = best
			}
		})
		return out
	}
	owner, distance := make([]int, w.CellCount()), make([]int, w.CellCount())
	for i := range owner {
		owner[i] = -1
	}
	queue := []int{}
	for i := range w.Tiles {
		st := a.Status[i]
		if w.Tiles[i].Building != "freightTerminal" || st == nil || !st.Active {
			continue
		}
		for _, road := range w.Adjacent(i) {
			if Front(w.Tiles[road].Road) && owner[road] < 0 {
				owner[road] = i
				queue = append(queue, road)
			}
		}
	}
	for q := 0; q < len(queue); q++ {
		cur := queue[q]
		for _, nb := range w.Adjacent(cur) {
			if owner[nb] < 0 && RoadConnection(w.Tiles[cur], w.Tiles[nb]) {
				owner[nb] = owner[cur]
				distance[nb] = distance[cur] + 1
				queue = append(queue, nb)
			}
		}
	}
	out := map[int]int{}
	for i := range w.Tiles {
		st := a.Status[i]
		if st == nil || !st.Active || (w.Tiles[i].Building != "shop" && w.Tiles[i].Building != "factory") {
			continue
		}
		best, dist := -1, w.CellCount()+1
		for _, road := range BuildingAdjacent(w, i) {
			if Front(w.Tiles[road].Road) && owner[road] >= 0 && distance[road] < dist {
				best, dist = owner[road], distance[road]
			}
		}
		if best >= 0 {
			out[i] = best
		}
	}
	return out
}

// AdvanceFreight unloads existing cargo before local shops buy from terminal stores.
// Citywide available stock excludes both terminal stores and cargo on trains.
func AdvanceFreight(w *World, a *Analysis, reports ...*GoodsReport) *FreightReport {
	var goods *GoodsReport
	if len(reports) > 0 {
		goods = reports[0]
	} else {
		goods = newGoodsReport(w)
	}
	hasTerminal := false
	w.ForEachActiveTile(func(_ int, t *Tile) {
		if t.Building == "freightTerminal" {
			hasTerminal = true
		}
	})
	if !hasTerminal && w.Freight == nil {
		return nil
	}
	if w.Freight == nil {
		w.Freight = &FreightState{NextID: 1, Orders: []FreightOrder{}}
	}
	r := &FreightReport{catchments: map[int]int{}, handled: map[int]float64{}}
	if a.Freight != nil {
		r.catchments = a.Freight.catchments
	}
	unloaded := r.handled
	pending := make([]FreightOrder, 0, len(w.Freight.Orders))
	for _, order := range w.Freight.Orders {
		order.Blocked = !freightRouteOpen(w, a, order)
		if !order.Blocked {
			order.Remaining = len(order.Path) - 1 - freightNextPosition(w, order)
		}
		if !order.Blocked && order.Remaining == 0 {
			toTile := w.MutTile(order.To)
			amount := math.Min(order.Amount, math.Min(freightThroughput-unloaded[order.To], freightStorage-toTile.CargoGoods))
			if amount > 0 {
				toTile.CargoGoods += amount
				order.Amount -= amount
				unloaded[order.To] += amount
				r.Unloaded += amount
			}
		}
		if order.Amount > 1e-7 {
			pending = append(pending, order)
		}
	}
	w.Freight.Orders = pending

	used := map[int]float64{}
	w.ForEachActiveTile(func(i int, t *Tile) {
		if t.Building != "shop" || a.Status[i] == nil || !a.Status[i].Active {
			return
		}
		terminal, ok := r.catchments[i]
		if !ok {
			return
		}
		path, minutes := goods.router.path(terminal, i)
		if len(path) == 0 {
			return
		}
		termTile := w.MutTile(terminal)
		amount := math.Min(ShopDemand(*t), math.Min(termTile.CargoGoods, freightThroughput-used[terminal]))
		if amount <= 0 {
			return
		}
		termTile.CargoGoods -= amount
		used[terminal] += amount
		goods.shopSales[i] += amount
		r.RailSales += amount
		recordGoodsMovement(goods, terminal, i, amount, "rail last mile", path, minutes)
	})
	return r
}

// DispatchFreight reserves only this month's output from factories on the source
// road component. Passenger lines never qualify as a cargo connection.
func DispatchFreight(w *World, a *Analysis, available map[int]float64, r *FreightReport, goods *GoodsReport) {
	if r == nil {
		return
	}
	terminals := []int{}
	production := map[int]float64{}
	for factory, amount := range available {
		if terminal, ok := r.catchments[factory]; ok {
			production[terminal] += amount
		}
	}
	demand := map[int]float64{}
	reserved := map[int]float64{}
	for _, order := range w.Freight.Orders {
		reserved[order.To] += order.Amount
	}
	w.ForEachActiveTile(func(i int, t *Tile) {
		st := a.Status[i]
		if st == nil || !st.Active {
			return
		}
		if t.Building == "shop" {
			if terminal, ok := r.catchments[i]; ok {
				demand[terminal] += ShopDemand(*t)
			}
		}
		if t.Building == "freightTerminal" {
			terminals = append(terminals, i)
		}
	})
	factoriesSorted := make([]int, 0, len(available))
	for factory, amt := range available {
		if amt > 0 {
			factoriesSorted = append(factoriesSorted, factory)
		}
	}
	sort.Ints(factoriesSorted)
	loaded := copyMap(r.handled)
	for _, to := range terminals {
		target := w.TileAt(to)
		need := math.Min(freightStorage, 2*math.Max(0, demand[to]-production[to])) - target.CargoGoods - reserved[to]
		for _, from := range terminals {
			if from == to || need <= 1e-7 {
				continue
			}
			supply := math.Max(0, production[from]-demand[from])
			amount := math.Min(need, math.Min(supply, math.Min(freightThroughput-loaded[from], freightThroughput-loaded[to])))
			amount = math.Min(amount, math.Max(0, w.Goods-10))
			if amount <= 1e-7 {
				continue
			}
			path := trackPath(w, from, to, "rail")
			if len(path) < 2 {
				continue
			}

			requested := amount
			amount = 0
			// Draw only located factory stock, including earlier output, once, with a drayage path.
			for _, factory := range factoriesSorted {
				if r.catchments[factory] != from || available[factory] <= 0 {
					continue
				}
				moved := deliverGoods(w, a, goods, from, math.Min(requested-amount, available[factory]), "rail first mile", false, factory)
				available[factory] -= moved
				amount += moved
				if amount >= requested-1e-7 {
					break
				}
			}
			if amount <= 1e-7 {
				continue
			}
			production[from] -= amount
			loaded[from] += amount
			loaded[to] += amount
			need -= amount
			w.Freight.Orders = append(w.Freight.Orders, FreightOrder{ID: w.Freight.NextID, From: from, To: to, Amount: amount, Path: path, Remaining: len(path) - 1})
			w.Freight.NextID++
			r.Loaded += amount
			r.OperatingCost += 6 + float64(len(path))*.05
		}
	}
	for _, order := range w.Freight.Orders {
		r.InTransit += order.Amount
		if order.Blocked {
			r.Blocked++
		}
	}
	w.ForEachActiveTile(func(_ int, t *Tile) {
		r.Stored += t.CargoGoods
	})
}

// Demolition salvages local stock and incoming reservations before a replacement
// terminal can inherit them. Cargo that has already left this source keeps moving.
func removeFreightTerminal(w *World, at int) {
	t := w.MutTile(at)
	w.Goods += t.CargoGoods
	t.CargoGoods = 0
	if w.Freight == nil {
		return
	}
	pending := make([]FreightOrder, 0, len(w.Freight.Orders))
	for _, o := range w.Freight.Orders {
		if o.To == at {
			w.Goods += o.Amount
		} else {
			pending = append(pending, o)
		}
	}
	w.Freight.Orders = pending
}

func validateFreight(w *World) error {
	if w.Freight == nil {
		return nil
	}
	f := w.Freight
	if f.NextID < 1 || len(f.Orders) > w.CellCount()*4 {
		return fmt.Errorf("invalid freight state")
	}
	seen := map[int]bool{}
	reserved := map[int]float64{}
	for _, o := range f.Orders {
		if o.ID < 1 || o.ID >= f.NextID || seen[o.ID] || !w.validTile(o.From) || !w.validTile(o.To) || o.From == o.To || w.TileAt(o.To).Building != "freightTerminal" || !finite(o.Amount) || o.Amount <= 0 || o.Amount > freightThroughput || len(o.Path) < 2 || len(o.Path) > w.CellCount() || o.Remaining < 0 || o.Remaining > len(o.Path) {
			return fmt.Errorf("invalid freight order")
		}
		seen[o.ID] = true
		for j, cell := range o.Path {
			if !w.validTile(cell) {
				return fmt.Errorf("invalid freight path")
			}
			if j > 0 && absInt(cell%w.Size-o.Path[j-1]%w.Size)+absInt(cell/w.Size-o.Path[j-1]/w.Size) != 1 {
				return fmt.Errorf("discontinuous freight path")
			}
		}
		if absInt(o.From%w.Size-o.Path[0]%w.Size)+absInt(o.From/w.Size-o.Path[0]/w.Size) != 1 || absInt(o.To%w.Size-o.Path[len(o.Path)-1]%w.Size)+absInt(o.To/w.Size-o.Path[len(o.Path)-1]/w.Size) != 1 {
			return fmt.Errorf("invalid freight endpoints")
		}
		reserved[o.To] += o.Amount
	}
	for to, amount := range reserved {
		if amount+w.TileAt(to).CargoGoods > freightStorage+1e-7 {
			return fmt.Errorf("overbooked freight storage")
		}
	}
	return nil
}
