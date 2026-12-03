package main

import "fmt"

// Empty Resource preserves legacy manufactured-goods orders in the shared queue.
type CargoImport struct {
	Resource  string  `json:"resource,omitempty"`
	ID        int     `json:"id"`
	Gateway   int     `json:"gateway"`
	Kind      string  `json:"kind"`
	Amount    float64 `json:"amount"`
	Remaining float64 `json:"remaining"`
	UnitCost  float64 `json:"unitCost"`
	Arrival   int     `json:"arrival"`
	Status    string  `json:"status"`
}

// GoodsImport is retained for source/save compatibility; Resource tags food orders.
type GoodsImport = CargoImport

func importSpec(w *World, at int) (string, float64, int, float64) {
	if !w.validTile(at) {
		return "", 0, 0, 0
	}
	t := w.TileAt(at)
	if (at%w.Size == 0 || at%w.Size == w.Size-1 || at/w.Size == 0 || at/w.Size == w.Size-1) && IsRoad(t.Road) {
		return "border", 6, 2, 48
	}
	switch t.Building {
	case "cargoPort":
		return "cargoPort", 5, 3, 24
	case "cargoAirport":
		return "cargoAirport", 8, 1, 12
	}
	return "", 0, 0, 0
}
func importResource(o GoodsImport) string {
	if o.Resource == "food" {
		return "food"
	}
	return "goods"
}
func cargoImportSpec(w *World, at int, resource string) (string, float64, int, float64) {
	kind, cost, delay, capacity := importSpec(w, at)
	if resource == "food" {
		switch kind {
		case "border":
			cost = 3
		case "cargoPort":
			cost = 2
		case "cargoAirport":
			cost = 4
		}
	}
	return kind, cost, delay, capacity
}
func OrderFoodImport(w *World, a *Analysis, at int, amount float64) Result {
	return orderCargoImport(w, a, at, amount, "food")
}
func OrderGoodsImport(w *World, a *Analysis, at int, amount float64) Result {
	return orderCargoImport(w, a, at, amount, "goods")
}
func orderCargoImport(w *World, a *Analysis, at int, amount float64, resource string) Result {
	if !finite(amount) || amount < 1 || amount > 60 || amount != float64(int(amount)) {
		return failure("Order 1–60 whole units of " + resource + ".")
	}
	kind, cost, delay, _ := cargoImportSpec(w, at, resource)
	if kind == "" || !goodsSourceOpen(w, a, GoodsStock{Origin: at, Kind: kind}) {
		return failure("Choose an active cargo port, cargo airport or road on the map border.")
	}
	active := 0
	for _, o := range w.GoodsImports {
		if o.Status == "transit" || o.Status == "waiting" {
			active++
		}
	}
	if active >= 100 {
		return failure("At most 100 undelivered import orders are allowed.")
	}
	if w.Money < amount*cost {
		return failure(fmt.Sprintf("Import costs $%.0f, paid when ordered.", amount*cost))
	}
	if w.NextGoodsImportID < 1 {
		w.NextGoodsImportID = 1
	}
	// Retain every active order and the latest 100 completed/cancelled orders.
	finished := 0
	for i := len(w.GoodsImports) - 1; i >= 0; i-- {
		if w.GoodsImports[i].Status == "delivered" || w.GoodsImports[i].Status == "cancelled" {
			finished++
		}
		if finished > 100 && (w.GoodsImports[i].Status == "delivered" || w.GoodsImports[i].Status == "cancelled") {
			w.GoodsImports = append(w.GoodsImports[:i], w.GoodsImports[i+1:]...)
		}
	}
	tag := ""
	if resource == "food" {
		tag = "food"
	}
	w.GoodsImports = append(w.GoodsImports, GoodsImport{ID: w.NextGoodsImportID, Gateway: at, Kind: kind, Amount: amount, Remaining: amount, UnitCost: cost, Arrival: w.Month + delay, Status: "transit", Resource: tag})
	w.NextGoodsImportID++
	w.Money -= amount * cost
	return success(fmt.Sprintf("Import #%d ordered: %.0f %s, $%.0f, first arrival month %d. Food and goods share gateway handling in queue order.", w.NextGoodsImportID-1, amount, resource, amount*cost, w.Month+delay))
}
func CancelGoodsImport(w *World, id int) Result {
	for j := range w.GoodsImports {
		o := &w.GoodsImports[j]
		if o.ID != id {
			continue
		}
		if o.Status != "transit" && o.Status != "waiting" {
			return failure("Only undelivered cargo can be cancelled.")
		}
		refund := o.Remaining * o.UnitCost
		w.Money += refund
		o.Status = "cancelled"
		return success(fmt.Sprintf("Undelivered cargo cancelled; $%.0f refunded. Delivered cargo remains in stock.", refund))
	}
	return failure("Import order not found.")
}
func advanceCargoImports(w *World, a *Analysis, r *GoodsReport) *FoodReport {
	food := &FoodReport{}
	handled := map[int]float64{}
	for j := range w.GoodsImports {
		o := &w.GoodsImports[j]
		if (o.Status != "transit" && o.Status != "waiting") || o.Arrival > w.Month+1 {
			continue
		}
		o.Status = "waiting"
		kind, _, _, capacity := importSpec(w, o.Gateway)
		if kind != o.Kind || !goodsSourceOpen(w, a, GoodsStock{Origin: o.Gateway, Kind: o.Kind}) {
			continue
		}
		amount := min(o.Remaining, max(0, capacity-handled[o.Gateway]))
		if amount <= 0 {
			continue
		}
		handled[o.Gateway] += amount
		o.Remaining -= amount
		if importResource(*o) == "food" {
			w.Food += amount
			addFoodStock(w, o.Gateway, o.Kind, amount)
			food.Imported += amount
			if food.ImportsByGateway == nil {
				food.ImportsByGateway = map[int]float64{}
			}
			food.ImportsByGateway[o.Gateway] += amount
		} else {
			w.Goods += amount
			addGoodsStock(w, o.Gateway, o.Kind, amount)
			r.Imported += amount
			if r.ImportsByGateway == nil {
				r.ImportsByGateway = map[int]float64{}
			}
			r.ImportsByGateway[o.Gateway] += amount
		}
		if o.Remaining <= 1e-7 {
			o.Remaining = 0
			o.Status = "delivered"
		}
	}
	return food
}
func validateGoodsImports(w *World) error {
	if len(w.GoodsImports) > 201 || w.NextGoodsImportID < 0 {
		return fmt.Errorf("invalid goods import history")
	}
	seen := map[int]bool{}
	active := 0
	for _, o := range w.GoodsImports {
		if o.ID < 1 || o.ID >= w.NextGoodsImportID || seen[o.ID] || !w.validTile(o.Gateway) || !finite(o.Amount) || o.Amount < 1 || o.Amount > 60 || !finite(o.Remaining) || o.Remaining < 0 || o.Remaining > o.Amount || o.Arrival < 1 {
			return fmt.Errorf("invalid goods import")
		}
		seen[o.ID] = true
		if o.Resource != "" && o.Resource != "goods" && o.Resource != "food" {
			return fmt.Errorf("invalid import resource")
		}
		expected := 5.0
		switch o.Kind {
		case "border":
			if o.Gateway%w.Size != 0 && o.Gateway%w.Size != w.Size-1 && o.Gateway/w.Size != 0 && o.Gateway/w.Size != w.Size-1 {
				return fmt.Errorf("invalid border import")
			}
			expected = 6
		case "cargoAirport":
			expected = 8
		case "cargoPort":
		default:
			return fmt.Errorf("invalid goods import gateway")
		}
		if importResource(o) == "food" {
			switch o.Kind {
			case "border":
				expected = 3
			case "cargoPort":
				expected = 2
			case "cargoAirport":
				expected = 4
			}
		}
		if o.UnitCost != expected {
			return fmt.Errorf("invalid goods import price")
		}
		switch o.Status {
		case "transit", "waiting":
			active++
			if o.Remaining <= 0 {
				return fmt.Errorf("empty pending import")
			}
		case "delivered":
			if o.Remaining != 0 {
				return fmt.Errorf("incomplete delivered import")
			}
		case "cancelled":
			if o.Remaining <= 0 {
				return fmt.Errorf("empty cancelled import")
			}
		default:
			return fmt.Errorf("invalid goods import status")
		}
	}
	if active > 100 {
		return fmt.Errorf("too many active goods imports")
	}
	return nil
}
