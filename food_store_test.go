package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func foodStoreCity(t *testing.T) (*World, int) {
	t.Helper()
	w := starter(t)
	put(t, w, 30, 63, "foodStore")
	return w, 63*Size + 30
}
func TestFoodStoreTransfersConserveStockAndRespectCapacity(t *testing.T) {
	w, store := foodStoreCity(t)
	for x := 32; x <= 39; x++ {
		put(t, w, x, 63, "home")
		w.Tiles[63*Size+x].Pop = 20
	}
	w.Population = Population(w)
	for x := 20; x <= 40; x++ {
		for _, k := range []string{"cable", "pipe", "sewer"} {
			put(t, w, x, 64, k)
		}
	}
	farm := 63*Size + 22
	w.Food = 500
	w.FoodStocks = []GoodsStock{{farm, "farm", 500}}
	for month := 0; month < 6; month++ {
		r := newFoodReport()
		a := Analyze(w)
		staff, _ := planProductionStaff(w, a, &transportWorkspace{})
		fillFoodStores(w, a, r, staff)
		if month < 5 {
			closeNumber(t, r.Stored, 48)
			closeNumber(t, r.ByStore[store], 48)
		} else if r.Stored != 0 {
			t.Fatal("full store kept loading")
		}
		closeNumber(t, w.Food, 500)
		closeNumber(t, locatedFood(w), 500)
		w.Last.FoodLogistics = r
		w.Last.FoodConsumption = 0
		if err := ValidateWorld(w); err != nil {
			t.Fatal(err)
		}
	}
	closeNumber(t, foodAtStore(w, store), 240)
	bad := w.Clone()
	for j := range bad.FoodStocks {
		if bad.FoodStocks[j].Kind == "foodStore" {
			bad.FoodStocks[j].Amount++
			bad.Food++
		}
	}
	if err := ValidateWorld(bad); err == nil {
		t.Fatal("overfilled store accepted")
	}
	// A second store must not pull from an existing store or anonymous reserves.
	put(t, w, 31, 63, "foodStore")
	w.FoodStocks = []GoodsStock{{store, "foodStore", 100}}
	w.Food = 500
	r := newFoodReport()
	a := Analyze(w)
	staff, _ := planProductionStaff(w, a, &transportWorkspace{})
	fillFoodStores(w, a, r, staff)
	if r.Stored != 0 || foodAtStore(w, 63*Size+31) != 0 {
		t.Fatal("store moved stock from another store or anonymous reserves")
	}
}
func TestFoodStoreBuffersFarmRoadCutAndRequiresServices(t *testing.T) {
	w, store := foodStoreCity(t)
	home := 63*Size + 32
	put(t, w, 32, 63, "home")
	w.Tiles[home].Pop = 4
	w.Tiles[63*Size+24].Pop = 20
	w.Tiles[63*Size+25].Pop = 20
	w.Population = Population(w)
	Step(w)
	if foodAtStore(w, store) <= 0 || w.Last.FoodLogistics.Stored <= 0 {
		t.Fatal("farm surplus did not enter store")
	}
	closeNumber(t, w.Food, 200+w.Last.FoodProduction-w.Last.FoodConsumption)
	put(t, w, 29, 64, "bulldoze")
	Step(w)
	if !Analyze(w).Status[home].Active || w.Last.FoodLogistics.Unmet > 1e-7 || w.Last.FoodLogistics.Stored != 0 {
		t.Fatal("buffer failed or loaded through cut")
	}
	delivered := false
	for _, m := range w.Last.FoodLogistics.Movements {
		if m.From == store && m.To == home && m.Purpose == "food" {
			delivered = true
		}
	}
	if !delivered {
		t.Fatal("home did not consume located store inventory")
	}
	put(t, w, 30, 64, "cutCable")
	Step(w)
	if Analyze(w).Status[store].Active {
		t.Fatal("unpowered store remained active")
	}
	for _, m := range w.Last.FoodLogistics.Movements {
		if m.From == store || m.To == store {
			t.Fatal("unpowered store handled food")
		}
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
func TestFoodStoresFillAfterMealsAndPersist(t *testing.T) {
	w, store := foodStoreCity(t)
	w.Tiles[63*Size+24].Pop = 20
	w.Population = 20
	Step(w)
	closeNumber(t, w.Last.FoodLogistics.Unmet, 0)
	if w.Last.FoodLogistics.Stored > 24-w.Last.FoodConsumption+1e-6 {
		t.Fatal("storage took food ahead of residents")
	}
	data, _ := json.Marshal(w)
	restored, err := LoadWorld(data)
	if err != nil {
		t.Fatal(err)
	}
	closeNumber(t, foodAtStore(restored, store), foodAtStore(w, store))
	if !reflect.DeepEqual(restored.Last.FoodLogistics, w.Last.FoodLogistics) {
		t.Fatal("saved store transfer report changed")
	}
	bad := w.Clone()
	copyReport := *bad.Last.FoodLogistics
	copyReport.Stored++
	bad.Last.FoodLogistics = &copyReport
	if err := ValidateWorld(bad); err == nil {
		t.Fatal("unreconciled store receipts accepted")
	}
	before := w.Food
	stored := foodAtStore(w, store)
	put(t, w, 30, 63, "bulldoze")
	closeNumber(t, w.Food, before-stored)
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
