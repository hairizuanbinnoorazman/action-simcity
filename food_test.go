package main

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

func TestSourcedFoodCannotCrossDisconnectedRoads(t *testing.T) {
	for _, size := range []int{128, 256, 1024, 16384} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			w := newWorld(size)
			y := size - 12
			for x := size - 30; x <= size-10; x++ {
				for _, row := range []int{y, y - 1} {
					tile := w.MutTile(row*size + x)
					tile.Terrain = "land"
					tile.Elevation = 0
				}
				put(t, w, x, y, "road")
			}
			for _, p := range []struct {
				x int
				k string
			}{{size - 30, "power"}, {size - 29, "water"}, {size - 28, "farm"}, {size - 12, "power"}, {size - 11, "water"}, {size - 10, "factory"}, {size - 13, "home"}} {
				put(t, w, p.x, y-1, p.k)
			}
			home := (y-1)*size + size - 13
			farm := (y-1)*size + size - 28
			cut := y*size + size - 20
			w.Food = 0
			w.FoodStocks = nil
			w.MutTile(home).Pop = 20
			w.Population = Population(w)
			Step(w)
			food := w.Last.FoodLogistics
			if food.Delivered <= 0 || food.Unmet != 0 || len(food.Movements) != 1 || food.Movements[0].From != farm || food.Movements[0].To != home {
				t.Fatalf("farm did not feed deep home: %+v", food)
			}
			for _, tile := range food.Movements[0].Path {
				if !w.validTile(tile) {
					t.Fatal("invalid food road path")
				}
			}
			put(t, w, cut%size, cut/size, "bulldoze")
			before := w.TileAt(home).Pop
			Step(w)
			if w.Food <= 0 || w.Last.FoodLogistics.Unmet <= 0 || w.Last.FoodLogistics.Delivered != 0 || w.TileAt(home).Pop != before-2 {
				t.Fatalf("stranded food fed remote home: food=%g report=%+v pop=%d", w.Food, w.Last.FoodLogistics, w.TileAt(home).Pop)
			}
			if w.Last.Traffic.Arrived.Freight != 0 {
				t.Fatal("disconnected food invented lorries")
			}
			if Analyze(w).FoodSupply.reachable(w, Analyze(w), home) {
				t.Fatal("food-aware growth still sees disconnected farm")
			}
			put(t, w, cut%size, cut/size, "road")
			Step(w)
			if w.Last.FoodLogistics.Unmet != 0 || w.Last.FoodLogistics.Delivered <= 0 {
				t.Fatal("food route repair did not recover")
			}
			if err := ValidateWorld(w); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestFoodStocksAndHouseholdLedgersConserveInventory(t *testing.T) {
	w := starter(t)
	home := 63*Size + 24
	Step(w)
	closeNumber(t, w.Last.FoodProduction, 0) // No workers exist before the first arrivals.
	closeNumber(t, w.Food, 200-w.Last.FoodConsumption)
	Step(w)
	before := w.Food
	Step(w)
	r := w.Last.FoodLogistics
	closeNumber(t, r.Requested, r.Delivered+r.UnlocatedUsed+r.Unmet)
	closeNumber(t, w.Food, before+w.Last.FoodProduction-w.Last.FoodConsumption)
	if len(r.Movements) == 0 || r.Movements[0].From != 63*Size+22 {
		t.Fatal("households did not use nearby farm stock")
	}
	for tile, n := range r.RoadPasses {
		closeNumber(t, w.Last.Traffic.Cells[tile].Arrived.Freight, n+w.Last.Goods.RoadPasses[tile])
	}
	clone := w.Clone()
	clone.FoodStocks[0].Amount--
	if reflect.DeepEqual(clone.FoodStocks, w.FoodStocks) {
		t.Fatal("food stock clone aliases original")
	}
	// Anonymous imported legacy stock is usable, but claims no road origin.
	w.Food = 20
	w.FoodStocks = nil
	a := Analyze(w)
	report := distributeFood(w, a)
	if report.UnlocatedUsed <= 0 || len(report.RoadPasses) != 0 || len(report.Movements) != 0 {
		t.Fatal("legacy reserve fabricated deliveries")
	}
	closeNumber(t, w.Food, 20-report.UnlocatedUsed)
	// The two inventories and router origin caches remain independent.
	w.Food = 10
	w.FoodStocks = []GoodsStock{{64 * Size, "border", 10}}
	goods := append([]GoodsStock{}, w.GoodsStocks...)
	distributeFood(w, Analyze(w))
	if !reflect.DeepEqual(w.GoodsStocks, goods) || w.TileAt(home).Building != "home" {
		t.Fatal("food consumed goods provenance")
	}
}

func TestFoodDemolitionTransfersAndSavedValidation(t *testing.T) {
	w := starter(t)
	Step(w)
	farm := 63*Size + 22
	stored := 0.0
	for _, s := range w.FoodStocks {
		if s.Origin == farm {
			stored += s.Amount
		}
	}
	before := w.Food
	put(t, w, 22, 63, "bulldoze")
	closeNumber(t, w.Food, before-stored)
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
	if r := Redirect(w, Analyze(w), "Harbor", "food", 20); !r.OK {
		t.Fatal(r.Reason)
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(w)
	restored, err := LoadWorld(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(restored.FoodStocks, w.FoodStocks) || !reflect.DeepEqual(restored.Last.FoodLogistics, w.Last.FoodLogistics) {
		t.Fatal("readable save lost food provenance/report")
	}
	for _, stock := range []GoodsStock{{-1, "farm", 1}, {64*Size + 5, "border", 1}, {64 * Size, "factory", 1}, {64 * Size, "border", w.Food + 1}} {
		bad := w.Clone()
		bad.FoodStocks = []GoodsStock{stock}
		raw, _ := json.Marshal(bad)
		if _, err := LoadWorld(raw); err == nil {
			t.Fatal("invalid food origin accepted")
		}
	}
	bad := w.Clone()
	copyReport := *bad.Last.FoodLogistics
	copyReport.Requested++
	bad.Last.FoodLogistics = &copyReport
	if err := ValidateWorld(bad); err == nil {
		t.Fatal("invalid food equation accepted")
	}
}
