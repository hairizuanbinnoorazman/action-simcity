package main

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

func TestFoodStoreIntakeNeedsBeginningWorkers(t *testing.T) {
	w, store := foodStoreCity(t)
	farm := 63*Size + 22
	w.Food = 500
	w.FoodStocks = []GoodsStock{{farm, "farm", 500}}
	Step(w)
	h := w.Last.FoodLogistics.StoreHandling[store]
	closeNumber(t, h.Staff, 0)
	closeNumber(t, h.Limit, 0)
	closeNumber(t, w.Last.FoodLogistics.Stored, 0)
	closeNumber(t, foodAtStore(w, store), 0)
	if w.Population == 0 {
		t.Fatal("initial supply failed to admit future workers")
	}
	// Existing residents, rather than this month's newcomers, staff intake.
	w.Tiles[63*Size+24].Pop = 20
	w.Population = Population(w)
	before := w.Food
	Step(w)
	h = w.Last.FoodLogistics.StoreHandling[store]
	if h.Staff <= 0 || h.Staff >= float64(h.Required) {
		t.Fatal("controlled startup did not yield partial logistics staffing")
	}
	closeNumber(t, h.Limit, 48*h.Staff/float64(h.Required))
	closeNumber(t, w.Last.FoodLogistics.ByStore[store], h.Limit)
	closeNumber(t, w.Food, before+w.Last.FoodProduction-w.Last.FoodConsumption)
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
func TestFoodStoresShareActualLogisticsSectorAllocation(t *testing.T) {
	w, first := foodStoreCity(t)
	put(t, w, 31, 63, "foodStore")
	second := 63*Size + 31
	w.Tiles[63*Size+24].Pop = 20
	w.Tiles[63*Size+25].Pop = 20
	w.Population = 40
	w.Food = 500
	w.FoodStocks = []GoodsStock{{63*Size + 22, "farm", 500}}
	a := Analyze(w)
	staff, transport := planProductionStaff(w, a, &transportWorkspace{})
	expected := 0
	for _, s := range computeLabor(w, a, transport, 0).Sectors {
		if s.Sector == "transport" {
			expected = s.Employed
		}
	}
	r := newFoodReport()
	fillFoodStores(w, a, r, staff)
	h1, h2 := r.StoreHandling[first], r.StoreHandling[second]
	closeNumber(t, h1.Staff+h2.Staff, float64(expected))
	closeNumber(t, h1.Staff, h2.Staff)
	closeNumber(t, r.ByStore[first], h1.Limit)
	closeNumber(t, r.ByStore[second], h2.Limit)
	closeNumber(t, w.Food, 500)
	closeNumber(t, locatedFood(w), 500)
	if h1.Factor >= 1 || h1.Factor <= 0 {
		t.Fatal("shared staffing scenario did not exercise partial credits")
	}
}
func TestFoodStoreIntakeFollowsTransitWorkersAndSuspension(t *testing.T) {
	w := immigrationMetroCity(t)
	put(t, w, 60, 63, "bulldoze")
	put(t, w, 59, 63, "foodStore")
	put(t, w, 22, 63, "home")
	w.Tiles[63*Size+22].Pop = 20
	w.Population = 20
	store := 63*Size + 59
	id := Analyze(w).Lines[0].ID
	ConfigureLine(w, id, 1, 0)
	Step(w)
	if w.Last.FoodLogistics.StoreHandling[store].Staff <= 0 || foodAtStore(w, store) <= 0 {
		t.Fatal("transit workers failed to load locally reachable farm stock")
	}
	before := foodAtStore(w, store)
	ConfigureLine(w, id, 0, 0)
	Step(w)
	closeNumber(t, w.Last.FoodLogistics.StoreHandling[store].Staff, 0)
	closeNumber(t, w.Last.FoodLogistics.ByStore[store], 0)
	closeNumber(t, foodAtStore(w, store), before)
	for _, m := range w.Last.FoodLogistics.Movements {
		if m.Purpose == "food storage" {
			t.Fatal("suspended workers still loaded a store")
		}
	}
	ConfigureLine(w, id, 1, 0)
	Step(w)
	if w.Last.FoodLogistics.ByStore[store] <= 0 {
		t.Fatal("restored worker transit failed to resume store intake")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
func TestFoodStoreStaffingPersistsAndRejectsBadIntake(t *testing.T) {
	w, store := foodStoreCity(t)
	w.Tiles[63*Size+24].Pop = 20
	w.Population = 20
	w.Food = 500
	w.FoodStocks = []GoodsStock{{63*Size + 22, "farm", 500}}
	Step(w)
	data, _ := json.Marshal(w)
	loaded, err := LoadWorld(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(w.Last.FoodLogistics, loaded.Last.FoodLogistics) {
		t.Fatal("handling ledger lost on load")
	}
	for _, kind := range []string{"staff", "factor", "limit", "nominal", "missing", "nonfinite"} {
		bad := w.Clone()
		r := *bad.Last.FoodLogistics
		r.StoreHandling = copyMap(r.StoreHandling)
		h := r.StoreHandling[store]
		switch kind {
		case "staff":
			h.Staff++
		case "factor":
			h.Factor = 0
		case "limit":
			h.Limit++
		case "nominal":
			h.Nominal++
		case "nonfinite":
			h.Staff = math.Inf(1)
		}
		r.StoreHandling[store] = h
		if kind == "missing" {
			delete(r.StoreHandling, store)
		}
		bad.Last.FoodLogistics = &r
		if ValidateWorld(bad) == nil {
			t.Fatal("bad intake staffing accepted", kind)
		}
	}
	legacy := w.Clone()
	r := *legacy.Last.FoodLogistics
	r.StoreHandling = nil
	legacy.Last.FoodLogistics = &r
	if err := ValidateWorld(legacy); err != nil {
		t.Fatal("historical store receipt rejected", err)
	}
}
