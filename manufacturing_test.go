package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestFactoryStorageFillsClipsAndRecoversAfterSales(t *testing.T) {
	w := starter(t)
	factory := 63*Size + 23
	w.Goods = 59
	w.GoodsStocks = []GoodsStock{{factory, "factory", 59}}
	Step(w)
	p := w.Last.Goods.Factories[factory]
	closeNumber(t, p.Produced, 1)
	closeNumber(t, p.Blocked, 9)
	closeNumber(t, w.Goods, 57)
	closeNumber(t, Analyze(w).Factories[factory].Next, 3)
	Step(w)
	p = w.Last.Goods.Factories[factory]
	closeNumber(t, p.Produced, 3)
	closeNumber(t, p.Blocked, 7)
	closeNumber(t, w.Goods, 57)
	put(t, w, 26, 63, "bulldoze")
	Step(w)
	Step(w)
	closeNumber(t, w.Goods, 60)
	closeNumber(t, w.Last.GoodsProduction, 0)
	bytes, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := LoadWorld(bytes)
	if err != nil {
		t.Fatal(err)
	}
	closeNumber(t, Analyze(restored).Factories[factory].Next, 0)
	put(t, restored, 26, 63, "shop")
	Step(restored)
	closeNumber(t, restored.Last.GoodsProduction, 0)
	closeNumber(t, restored.Goods, 57)
	Step(restored)
	closeNumber(t, restored.Last.GoodsProduction, 3)
	if err := ValidateWorld(restored); err != nil {
		t.Fatal(err)
	}
}
func TestFactoryStoragePreservesOlderExcessAndScalesWithDensity(t *testing.T) {
	w := starter(t)
	factory := 63*Size + 23
	put(t, w, 26, 63, "bulldoze")
	w.Goods = 150
	w.GoodsStocks = []GoodsStock{{factory, "factory", 150}}
	Step(w)
	closeNumber(t, w.Goods, 150)
	closeNumber(t, w.Last.GoodsProduction, 0)
	w.Tiles[factory].Level = 3
	w.Tech = true
	// Capacity expands to 180; current utilities need mains for higher density.
	for _, k := range []string{"cable", "pipe", "sewer"} {
		for x := 20; x <= 25; x++ {
			put(t, w, x, 64, k)
		}
	}
	f := Analyze(w).Factories[factory]
	closeNumber(t, f.Capacity, 180)
	closeNumber(t, f.Nominal, 42)
	closeNumber(t, f.Next, 30)
	Step(w)
	closeNumber(t, w.Goods, 180)
	closeNumber(t, w.Last.GoodsProduction, 30)
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
	put(t, w, 23, 63, "bulldoze")
	closeNumber(t, w.Goods, 180)
	closeNumber(t, locatedGoods(w), 0)
}
func TestFullFactoryCanLoadEarlierStockOntoRail(t *testing.T) {
	w := freightCity(t)
	factory := 63*Size + 23
	w.Goods = 60
	w.GoodsStocks = []GoodsStock{{factory, "factory", 60}}
	put(t, w, 40, 64, "bulldoze")
	before := totalFreightGoods(w)
	Step(w)
	closeNumber(t, w.Last.GoodsProduction, 0)
	if w.Last.Freight.Loaded <= 0 {
		t.Fatal("full factory could not ship stored output")
	}
	closeNumber(t, totalFreightGoods(w), before-w.Last.GoodsConsumption)
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
	Step(w)
	if w.Last.GoodsProduction <= 0 {
		t.Fatal("rail collection did not free production space")
	}
}
func TestFactoryProductionRejectsInvalidLedger(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*FactoryProduction)
	}{
		{"overproduction", func(p *FactoryProduction) { p.Produced++ }},
		{"missing hold", func(p *FactoryProduction) { p.Blocked++ }},
		{"invalid density", func(p *FactoryProduction) { p.Capacity = 61 }},
		{"invalid nominal", func(p *FactoryProduction) { p.Potential = 11; p.Blocked = 1 }},
		{"nonfinite", func(p *FactoryProduction) { p.Before = math.Inf(1) }},
		{"unexplained hold", func(p *FactoryProduction) { p.Produced = 0; p.Blocked = p.Potential }},
	} {
		t.Run(test.name, func(t *testing.T) {
			w := starter(t)
			Step(w)
			factory := 63*Size + 23
			p := w.Last.Goods.Factories[factory]
			test.change(&p)
			w.Last.Goods.Factories[factory] = p
			if ValidateWorld(w) == nil {
				t.Fatal("invalid production ledger accepted")
			}
		})
	}
}
