package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestFactoryStorageFillsClipsAndRecoversAfterSales(t *testing.T) {
	w := staffedFactoryCity(t)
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
	w := staffedFactoryCity(t)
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
			w := staffedFactoryCity(t)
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

func staffedFactoryCity(t *testing.T) *World {
	w := starter(t)
	for x := 28; x <= 35; x++ {
		put(t, w, x, 63, "home")
		w.Tiles[63*Size+x].Pop = 20
	}
	w.Population = 160
	for x := 20; x <= 36; x++ {
		for _, k := range []string{"cable", "pipe", "sewer"} {
			put(t, w, x, 64, k)
		}
	}
	return w
}
func TestFactoryNeedsReachableStaffAndSharesLaborWithFarms(t *testing.T) {
	w := starter(t)
	Step(w)
	f := w.Last.Goods.Factories[63*Size+23]
	closeNumber(t, f.Produced, 0)
	closeNumber(t, f.Staffing.Staff, 0)
	closeNumber(t, f.Staffing.LaborBlocked, 10)
	for n := 0; n < 4; n++ {
		Step(w)
	}
	f = w.Last.Goods.Factories[63*Size+23]
	if f.Produced <= 0 || f.Staffing.Staff <= 0 {
		t.Fatal("resident industry did not start production")
	}
	w = staffedFactoryCity(t)
	a := Analyze(w)
	assignments, transport := planProductionStaff(w, a, &transportWorkspace{})
	expected := computeLabor(w, a, transport, 0)
	for _, sector := range expected.Sectors {
		if sector.Sector != "agriculture" && sector.Sector != "industry" {
			continue
		}
		got := 0
		for _, jobs := range assignments.Employed {
			got += jobs[sector.Sector]
		}
		if got != sector.Employed {
			t.Fatal("production uses different worker allocation", sector.Sector)
		}
	}
	Step(w)
	f = w.Last.Goods.Factories[63*Size+23]
	closeNumber(t, f.Staffing.Factor, 1)
	closeNumber(t, f.Produced, 10)
}

func TestFactoryStaffingFollowsPassengerAccessAndSaves(t *testing.T) {
	w := immigrationMetroCity(t)
	put(t, w, 60, 63, "bulldoze")
	put(t, w, 22, 63, "home")
	w.Tiles[63*Size+22].Pop = 20
	w.Population = 20
	id := Analyze(w).Lines[0].ID
	ConfigureLine(w, id, 1, 0)
	factory := 63*Size + 57
	Step(w)
	if w.Last.GoodsProduction <= 0 || w.Last.Goods.Factories[factory].Staffing.Staff <= 0 {
		t.Fatal("passenger access did not staff industry")
	}
	data, _ := json.Marshal(w)
	loaded, err := LoadWorld(data)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(w.Last.Goods.Factories)
	after, _ := json.Marshal(loaded.Last.Goods.Factories)
	if string(before) != string(after) {
		t.Fatal("save lost industrial staffing")
	}
	ConfigureLine(w, id, 0, 0)
	Step(w)
	closeNumber(t, w.Last.GoodsProduction, 0)
	closeNumber(t, w.Last.Goods.Factories[factory].Staffing.Staff, 0)
	ConfigureLine(w, id, 1, 0)
	Step(w)
	if w.Last.GoodsProduction <= 0 {
		t.Fatal("restored passenger access failed to restart industry")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
func TestFactoryStaffingRejectsInvalidAndAcceptsHistoricalRecords(t *testing.T) {
	w := staffedFactoryCity(t)
	Step(w)
	factory := 63*Size + 23
	for _, kind := range []string{"staff", "factor", "required", "laborBlocked", "nonfinite", "total"} {
		bad := w.Clone()
		r := *bad.Last.Goods
		r.Factories = copyMap(r.Factories)
		f := r.Factories[factory]
		staff := *f.Staffing
		f.Staffing = &staff
		switch kind {
		case "staff":
			staff.Staff++
		case "factor":
			staff.Factor = .5
		case "required":
			staff.Required++
		case "laborBlocked":
			staff.LaborBlocked++
		case "nonfinite":
			staff.Factor = math.Inf(1)
		case "total":
			bad.Last.GoodsProduction++
		}
		r.Factories[factory] = f
		bad.Last.Goods = &r
		if ValidateWorld(bad) == nil {
			t.Fatal("invalid industry staffing accepted", kind)
		}
	}
	legacy := w.Clone()
	r := *legacy.Last.Goods
	r.Factories = copyMap(r.Factories)
	f := r.Factories[factory]
	f.Staffing = nil
	r.Factories[factory] = f
	legacy.Last.Goods = &r
	if err := ValidateWorld(legacy); err != nil {
		t.Fatal("historical full-staff report rejected", err)
	}
}
