package main

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

func TestFoodImportsArriveAtDeclaredGateways(t *testing.T) {
	for _, c := range []struct {
		kind        string
		tile, delay int
		cost, cap   float64
	}{{"border", 64 * Size, 2, 3, 48}, {"cargoPort", 62*Size + 88, 3, 2, 24}, {"cargoAirport", 62*Size + 45, 1, 4, 12}} {
		w := goodsGatewayCity(t)
		w.Food = 0
		w.FoodStocks = nil
		a := Analyze(w)
		money, goods := w.Money, w.Goods
		if !OrderFoodImport(w, a, c.tile, 30).OK {
			t.Fatal("food order refused", c.kind)
		}
		closeNumber(t, w.Money, money-30*c.cost)
		for m := 1; m < c.delay; m++ {
			f := advanceCargoImports(w, a, newGoodsReport(w))
			w.Month++
			closeNumber(t, f.Imported, 0)
			closeNumber(t, w.Food, 0)
		}
		g := newGoodsReport(w)
		f := advanceCargoImports(w, a, g)
		w.Month++
		closeNumber(t, f.Imported, math.Min(30, c.cap))
		closeNumber(t, w.Food, f.Imported)
		closeNumber(t, w.Goods, goods)
		if len(w.FoodStocks) != 1 || w.FoodStocks[0].Origin != c.tile || w.FoodStocks[0].Kind != c.kind || len(f.RoadPasses) != 0 || g.Imported != 0 {
			t.Fatal("food arrived at wrong origin or invented domestic movement")
		}
		for w.GoodsImports[0].Status != "delivered" {
			advanceCargoImports(w, a, newGoodsReport(w))
			w.Month++
		}
		closeNumber(t, w.Food, 30)
		if err := ValidateWorld(w); err != nil {
			t.Fatal(err)
		}
	}
}
func TestFoodAndGoodsShareGatewayCapacityInQueueOrder(t *testing.T) {
	for _, foodFirst := range []bool{true, false} {
		w := NewWorld()
		a := Analyze(w)
		gate := 64 * Size
		if foodFirst {
			OrderFoodImport(w, a, gate, 40)
			OrderGoodsImport(w, a, gate, 20)
		} else {
			OrderGoodsImport(w, a, gate, 40)
			OrderFoodImport(w, a, gate, 20)
		}
		beforeFood, beforeGoods := w.Food, w.Goods
		w.Month = 1
		g := newGoodsReport(w)
		f := advanceCargoImports(w, a, g)
		closeNumber(t, f.Imported+g.Imported, 48)
		if foodFirst {
			closeNumber(t, f.Imported, 40)
			closeNumber(t, g.Imported, 8)
		} else {
			closeNumber(t, g.Imported, 40)
			closeNumber(t, f.Imported, 8)
		}
		closeNumber(t, w.Food, beforeFood+f.Imported)
		closeNumber(t, w.Goods, beforeGoods+g.Imported)
		closeNumber(t, w.GoodsImports[1].Remaining, 12)
		w.Month++
		g = newGoodsReport(w)
		f = advanceCargoImports(w, a, g)
		closeNumber(t, f.Imported+g.Imported, 12)
		if err := ValidateWorld(w); err != nil {
			t.Fatal(err)
		}
	}
}
func TestFoodImportWaitSaveRepairAndPartialRefund(t *testing.T) {
	w := NewWorld()
	gate := 64 * Size
	if !OrderFoodImport(w, Analyze(w), gate, 60).OK {
		t.Fatal("food order refused")
	}
	w.Month = 1
	put(t, w, 0, 64, "bulldoze")
	f := advanceCargoImports(w, Analyze(w), newGoodsReport(w))
	closeNumber(t, f.Imported, 0)
	if w.GoodsImports[0].Status != "waiting" {
		t.Fatal("missing road did not hold shipment")
	}
	data, _ := json.Marshal(w)
	loaded, err := LoadWorld(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded.GoodsImports, w.GoodsImports) {
		t.Fatal("food order resource lost on save")
	}
	w = loaded
	clone := w.Clone()
	clone.GoodsImports[0].Remaining--
	if clone.GoodsImports[0].Remaining == w.GoodsImports[0].Remaining {
		t.Fatal("clone aliases import queue")
	}
	put(t, w, 0, 64, "road")
	f = advanceCargoImports(w, Analyze(w), newGoodsReport(w))
	closeNumber(t, f.Imported, 48)
	beforeFood, money := w.Food, w.Money
	if !CancelGoodsImport(w, w.GoodsImports[0].ID).OK {
		t.Fatal("partial food cancellation failed")
	}
	closeNumber(t, w.Money, money+36)
	closeNumber(t, w.Food, beforeFood)
	if CancelGoodsImport(w, w.GoodsImports[0].ID).OK {
		t.Fatal("duplicate refund allowed")
	}
	w.Month++
	f = advanceCargoImports(w, Analyze(w), newGoodsReport(w))
	closeNumber(t, f.Imported, 0)
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
func TestImportedFoodFeedsHomesThroughRealRoads(t *testing.T) {
	w := starter(t)
	put(t, w, 22, 63, "bulldoze")
	w.Food = 0
	w.FoodStocks = nil
	w.Tiles[63*Size+24].Pop = 4
	w.Population = 4
	OrderFoodImport(w, Analyze(w), 64*Size, 60)
	Step(w)
	closeNumber(t, w.Last.FoodLogistics.Imported, 0)
	before := w.Food
	Step(w)
	r := w.Last.FoodLogistics
	closeNumber(t, r.Imported, 48)
	closeNumber(t, w.Food, before+r.Imported+w.Last.FoodProduction-w.Last.FoodConsumption-r.Lost)
	if r.Delivered <= 0 || len(r.Movements) == 0 {
		t.Fatal("arrived food did not reach households")
	}
	for _, m := range r.Movements {
		if m.From != 64*Size || len(m.Path) == 0 {
			t.Fatal("imported meal lost gateway provenance")
		}
	}
	data, _ := json.Marshal(w)
	loaded, err := LoadWorld(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded.Last.FoodLogistics, r) {
		t.Fatal("food arrival report lost on save")
	}
	bad := w.Clone()
	report := *r
	report.Imported++
	bad.Last.FoodLogistics = &report
	if ValidateWorld(bad) == nil {
		t.Fatal("unreconciled food receipts accepted")
	}
}
func TestFoodAirCargoSharesArrivalAndExportSlots(t *testing.T) {
	w := goodsGatewayCity(t)
	put(t, w, 23, 63, "factory")
	w.Goods = 60
	w.GoodsStocks = []GoodsStock{{63*Size + 23, "factory", 60}}
	if !OrderFoodImport(w, Analyze(w), 62*Size+45, 12).OK {
		t.Fatal("air food order refused")
	}
	Step(w)
	if w.Last.Aviation.AirCargoImported != 12 || w.Last.Aviation.CargoArrivalFlights != 4 || w.Last.Aviation.FlightsHandled > 6 || w.Last.Goods.Imported != 0 {
		t.Fatal("food cargo missing from shared flight accounting", w.Last.Aviation)
	}
	closeNumber(t, w.Last.FoodLogistics.ImportsByGateway[62*Size+45], 12)
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
func TestFoodImportRejectsInvalidSavedResourceAndPrice(t *testing.T) {
	w := NewWorld()
	OrderFoodImport(w, Analyze(w), 64*Size, 12)
	for _, kind := range []string{"resource", "price", "amount"} {
		bad := w.Clone()
		switch kind {
		case "resource":
			bad.GoodsImports[0].Resource = "unknown"
		case "price":
			bad.GoodsImports[0].UnitCost = 6
		case "amount":
			bad.GoodsImports[0].Remaining = 13
		}
		if ValidateWorld(bad) == nil {
			t.Fatal("invalid food import accepted", kind)
		}
	}
}

func TestFoodImportTerminalRemovalRetiresStockAndHoldsRemainingCargo(t *testing.T) {
	w := goodsGatewayCity(t)
	gate := 62*Size + 45
	if !OrderFoodImport(w, Analyze(w), gate, 30).OK {
		t.Fatal("food order refused")
	}
	Step(w)
	before := w.Food
	closeNumber(t, w.Last.FoodLogistics.Imported, 12)
	put(t, w, 45, 62, "bulldoze")
	closeNumber(t, w.Food, before-12)
	for _, lot := range w.FoodStocks {
		if lot.Origin == gate {
			t.Fatal("demolished food terminal retained stock")
		}
	}
	Step(w)
	closeNumber(t, w.Last.FoodLogistics.Imported, 0)
	if w.GoodsImports[0].Status != "waiting" || w.GoodsImports[0].Remaining != 18 {
		t.Fatal("remaining food bypassed removed terminal")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
