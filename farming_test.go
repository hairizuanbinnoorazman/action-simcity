package main

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

func TestFarmHarvestSharesActualAgricultureAllocation(t *testing.T) {
	w := starter(t)
	put(t, w, 28, 63, "farm")
	w.Tiles[63*Size+24].Pop = 20
	w.Tiles[63*Size+25].Pop = 20
	w.Population = 40
	a := Analyze(w)
	before, _ := json.Marshal(w)
	farms, assigned, workers := planFarmHarvest(w, a, &transportWorkspace{})
	after, _ := json.Marshal(w)
	if string(before) != string(after) {
		t.Fatal("staff planning mutated original city")
	}
	expected := computeLabor(w, a, workers, 0)
	agriculture := 0
	for _, sector := range expected.Sectors {
		if sector.Sector == "agriculture" {
			agriculture = sector.Employed
		}
	}
	if assigned != agriculture || assigned <= 0 || assigned > workers.Served {
		t.Fatal("harvest used different worker credits from labor sector allocation")
	}
	total := 0.0
	for _, f := range farms {
		total += f.Staff
		closeNumber(t, f.Produced, f.Potential*f.Staff/float64(f.Required))
		if f.Factor > 1 {
			t.Fatal("overstaffed production")
		}
	}
	closeNumber(t, total, float64(assigned))
	if !reflect.DeepEqual(farms[63*Size+22], farms[63*Size+28]) {
		t.Fatal("same-size farms did not share district staff evenly")
	}
}
func TestFarmHarvestNeedsWorkersButStartingReserveBootstrapsTown(t *testing.T) {
	w := starter(t)
	farm := 63*Size + 22
	Step(w)
	if w.Last.FoodProduction != 0 || w.Last.FoodLogistics.Farms[farm].Staff != 0 || w.Population != 8 {
		t.Fatal("empty farm produced harvest or starter reserve failed to admit residents")
	}
	for n := 0; n < 3; n++ {
		Step(w)
	}
	if w.Last.FoodProduction <= 0 || w.Last.FoodLogistics.HarvestWorkers <= 0 {
		t.Fatal("resident agriculture employment did not start harvest")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
func TestFarmHarvestFollowsTransitStaffAccessAndSuspension(t *testing.T) {
	w := immigrationMetroCity(t)
	put(t, w, 60, 63, "bulldoze")
	put(t, w, 22, 63, "home")
	w.Tiles[63*Size+22].Pop = 20
	w.Population = 20
	a := Analyze(w)
	id := a.Lines[0].ID
	ConfigureLine(w, id, 1, 0)
	farm := 63*Size + 58
	Step(w)
	if w.Last.FoodProduction <= 0 || w.Last.FoodLogistics.Farms[farm].Staff <= 0 || w.Last.Transport.Transit == 0 {
		t.Fatal("transit commuters did not staff road-disconnected agriculture")
	}
	if !Analyze(w).FoodSupply.Farms[farm].Isolated {
		t.Fatal("passenger transit incorrectly created a food-truck route")
	}
	ConfigureLine(w, id, 0, 0)
	stored := locatedFood(w)
	Step(w)
	if w.Last.FoodProduction != 0 || w.Last.FoodLogistics.Farms[farm].Staff != 0 {
		t.Fatal("suspended worker service still harvested")
	}
	if locatedFood(w) > stored+1e-6 {
		t.Fatal("suspended staffing fabricated inventory")
	}
	ConfigureLine(w, id, 1, 0)
	Step(w)
	if w.Last.FoodProduction <= 0 {
		t.Fatal("restored worker transit failed to restart harvest")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
func TestFarmHarvestRecordsRoundTripAndRejectBadCredits(t *testing.T) {
	w := starter(t)
	w.Tiles[63*Size+24].Pop = 20
	w.Population = 20
	Step(w)
	data, _ := json.Marshal(w)
	loaded, err := LoadWorld(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded.Last.FoodLogistics.Farms, w.Last.FoodLogistics.Farms) {
		t.Fatal("save lost staffing-sensitive harvest")
	}
	farm := 63*Size + 22
	for _, kind := range []string{"staff", "produced", "workers", "nonfinite"} {
		bad := w.Clone()
		report := *bad.Last.FoodLogistics
		report.Farms = copyMap(report.Farms)
		f := report.Farms[farm]
		switch kind {
		case "staff":
			f.Staff++
		case "produced":
			f.Produced++
		case "workers":
			report.HarvestWorkers++
		case "nonfinite":
			f.Factor = math.Inf(1)
		}
		report.Farms[farm] = f
		bad.Last.FoodLogistics = &report
		if err := ValidateWorld(bad); err == nil {
			t.Fatal("invalid harvest allocation accepted", kind)
		}
	}
	// Historical reports without a staff ledger remain readable.
	legacy := w.Clone()
	report := *legacy.Last.FoodLogistics
	report.Farms = nil
	report.HarvestWorkers = 0
	legacy.Last.FoodLogistics = &report
	if err := ValidateWorld(legacy); err != nil {
		t.Fatal(err)
	}
}
