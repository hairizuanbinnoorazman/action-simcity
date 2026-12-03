package main

import (
	"encoding/json"
	"math"
	"testing"
)

func freightCity(t *testing.T) *World {
	t.Helper()
	w := NewWorld()
	w.Money = 200000
	w.Goods = 50
	w.GoodsStocks = nil // Fixture stock deliberately has no recorded origin.
	for x := 21; x <= 60; x++ {
		put(t, w, x, 64, "road")
	}
	for x := 18; x <= 60; x++ {
		for _, k := range []string{"cable", "pipe", "sewer"} {
			put(t, w, x, 64, k)
		}
	}
	put(t, w, 18, 63, "power")
	put(t, w, 19, 63, "water")
	put(t, w, 20, 63, "farm")
	put(t, w, 23, 63, "factory")
	for x := 52; x <= 54; x++ {
		put(t, w, x, 63, "shop")
	}
	for x := 24; x <= 54; x++ {
		put(t, w, x, 66, "rail")
	}
	put(t, w, 24, 65, "freightTerminal")
	put(t, w, 54, 65, "freightTerminal")
	// An established workforce supplies the cargo under test.
	for x := 26; x <= 35; x++ {
		put(t, w, x, 63, "home")
		w.Tiles[63*Size+x].Pop = 20
	}
	w.Population = 200
	a := Analyze(w)
	if !a.Status[65*Size+24].Active || !a.Status[65*Size+54].Active || len(a.Lines) != 0 {
		t.Fatal("freight should operate without creating a passenger line")
	}
	return w
}
func totalFreightGoods(w *World) float64 {
	total := w.Goods
	for _, tile := range w.Tiles {
		total += tile.CargoGoods
	}
	if w.Freight != nil {
		for _, o := range w.Freight.Orders {
			total += o.Amount
		}
	}
	return total
}
func freightMonth(t *testing.T, w *World) {
	t.Helper()
	before := totalFreightGoods(w)
	Step(w)
	closeNumber(t, totalFreightGoods(w), before+w.Last.GoodsProduction-w.Last.GoodsConsumption)
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
func TestFreightLoadsTravelsAndSuppliesLocalShops(t *testing.T) {
	w := freightCity(t)
	baseline := w.Clone()
	put(t, baseline, 40, 66, "bulldoze")
	freightMonth(t, w)
	if w.Last.Freight.Loaded != 10 || w.Last.Freight.Unloaded != 0 || w.Last.Freight.RailSales != 0 || len(w.Freight.Orders) != 1 {
		t.Fatalf("cargo did not reserve and depart: %+v", w.Last.Freight)
	}
	copy := w.Clone()
	copy.Freight.Orders[0].Path[0] = 0
	if w.Freight.Orders[0].Path[0] == 0 {
		t.Fatal("clone shares freight path memory")
	}
	freightMonth(t, w)
	if w.Last.Freight.Unloaded != 0 {
		t.Fatal("31-cell cargo path arrived before two travel months")
	}
	freightMonth(t, w)
	if w.Last.Freight.Unloaded != 10 || w.Last.Freight.RailSales != 9 || w.Last.Freight.RoadSales != 0 || w.Tiles[65*Size+54].CargoGoods != 1 {
		t.Fatalf("delivery failed to supply local stores: %+v", w.Last.Freight)
	}
	for m := 0; m < 3; m++ {
		freightMonth(t, baseline)
	}
	if baseline.Last.Freight.Loaded != 0 || baseline.Last.Freight.RailSales != 0 || baseline.Last.Freight.RoadSales != 9 {
		t.Fatalf("isolated track supplied cargo: %+v", baseline.Last.Freight)
	}
	if w.Last.Freight.OperatingCost <= 0 && w.Last.Freight.Loaded > 0 {
		t.Fatal("cargo dispatched for free")
	}
}
func TestFreightTrackCutSaveRecoveryAndDemolition(t *testing.T) {
	w := freightCity(t)
	freightMonth(t, w)
	put(t, w, 40, 66, "bulldoze")
	remaining := w.Freight.Orders[0].Remaining
	for m := 0; m < 3; m++ {
		freightMonth(t, w)
	}
	if w.Last.Freight.Blocked != 1 || w.Freight.Orders[0].Remaining != remaining || w.Last.Freight.Unloaded != 0 {
		t.Fatal("broken track did not hold cargo")
	}
	raw, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := LoadWorld(raw)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Freight.Orders[0].Remaining != remaining || restored.Freight.Orders[0].Amount != 10 {
		t.Fatal("save/load changed reserved cargo")
	}
	put(t, restored, 40, 66, "rail")
	freightMonth(t, restored)
	freightMonth(t, restored)
	if restored.Last.Freight.RailSales != 9 {
		t.Fatal("repair did not resume cargo")
	}
	before := totalFreightGoods(restored)
	put(t, restored, 54, 65, "bulldoze")
	closeNumber(t, totalFreightGoods(restored), before)
	if restored.Tiles[65*Size+54].CargoGoods != 0 || len(restored.Freight.Orders) != 0 {
		t.Fatal("demolition left orphaned cargo")
	}
	if err := ValidateWorld(restored); err != nil {
		t.Fatal(err)
	}
}
func TestFreightRejectsInvalidSaves(t *testing.T) {
	base := freightCity(t)
	freightMonth(t, base)
	for name, damage := range map[string]func(*World){
		"negative store":         func(w *World) { w.Tiles[65*Size+54].CargoGoods = -1 },
		"store without terminal": func(w *World) { w.Tiles[0].CargoGoods = 1 },
		"over capacity":          func(w *World) { w.Tiles[65*Size+54].CargoGoods = 48 },
		"teleport":               func(w *World) { w.Freight.Orders[0].Path[1] += Size },
		"wrong destination":      func(w *World) { w.Freight.Orders[0].To = 0 },
		"duplicate id":           func(w *World) { w.Freight.Orders = append(w.Freight.Orders, w.Freight.Orders[0]) },
		"nonfinite cargo":        func(w *World) { w.Freight.Orders[0].Amount = math.NaN() },
		"negative ledger":        func(w *World) { r := *w.Last.Freight; r.RailSales = -1; w.Last.Freight = &r },
	} {
		t.Run(name, func(t *testing.T) {
			w := base.Clone()
			damage(w)
			if ValidateWorld(w) == nil {
				t.Fatal("accepted corrupt freight state")
			}
		})
	}
}

func TestFreightDestinationOutageHoldsCargo(t *testing.T) {
	w := freightCity(t)
	freightMonth(t, w)
	put(t, w, 54, 64, "bulldoze") // Remove the receiver's only local frontage; utility conduits remain.
	before := totalFreightGoods(w)
	r := AdvanceFreight(w, Analyze(w))
	if r.Unloaded != 0 || !w.Freight.Orders[0].Blocked {
		t.Fatal("disconnected receiver accepted cargo")
	}
	closeNumber(t, totalFreightGoods(w), before)
	put(t, w, 54, 64, "road")
	AdvanceFreight(w, Analyze(w))
	r = AdvanceFreight(w, Analyze(w))
	if r.Unloaded != 10 || r.RailSales != 9 {
		t.Fatal("receiver did not recover after frontage restoration")
	}
}

func TestFreightRequiresLocalOutputButCanBridgeRoadDistricts(t *testing.T) {
	w := freightCity(t)
	put(t, w, 40, 64, "bulldoze") // Utilities remain connected while road districts split.
	a := Analyze(w)
	if a.Status[65*Size+24].Component == a.Status[65*Size+54].Component {
		t.Fatal("road districts did not split")
	}
	freightMonth(t, w)
	if w.Last.Freight.Loaded != 10 {
		t.Fatal("heavy railway failed to carry goods across disconnected road districts")
	}
	noOutput := freightCity(t)
	put(t, noOutput, 23, 64, "bulldoze") // Factory has no frontage; other city goods remain available.
	freightMonth(t, noOutput)
	if noOutput.Last.Freight.Loaded != 0 || len(noOutput.Freight.Orders) != 0 {
		t.Fatal("terminal loaded pooled stock without local factory output")
	}
}
