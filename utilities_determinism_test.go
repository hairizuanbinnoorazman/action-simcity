package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestUtilityReportIsExactlyRepeatableWithFractionalLoads(t *testing.T) {
	for _, w := range []*World{denseWorld(128), districtWorld(1024, 64)} {
		w.ForEachActiveTile(func(i int, tile *Tile) {
			if tile.Building == "home" {
				tile.Pop = 1 + i%19
			}
		})
		w.Population = Population(w)
		a := Analyze(w)
		expected := a.Utilities
		if expected.Report.Power.Delivered <= 0 || expected.Report.Water.Delivered <= 0 || expected.Report.Sewage.Treated <= 0 {
			t.Fatal("fixture does not deliver utility services")
		}
		before, _ := json.Marshal(w)
		for n := 0; n < 8; n++ {
			got := AnalyzeUtilities(w, a.Status)
			if !reflect.DeepEqual(got, expected) {
				t.Fatalf("utility analysis differs across identical runs on map%d", w.Size)
			}
		}
		after, _ := json.Marshal(w)
		if string(before) != string(after) {
			t.Fatal("utility reporting mutated city")
		}
	}
}
func TestUtilityChargingTotalsAreRepeatableAndConserved(t *testing.T) {
	w := starter(t)
	for n, x := range []int{32, 33, 34} {
		put(t, w, x, 63, "battery")
		w.Tiles[63*Size+x].Energy = []float64{23.7, 22.9, 23.4}[n]
		put(t, w, x+3, 63, "tank")
		w.Tiles[63*Size+x+3].StoredWater = []float64{23.7, 22.9, 23.4}[n]
	}
	a := Analyze(w)
	if a.Utilities.Report.Power.Charged <= 0 || a.Utilities.Report.Water.Charged <= 0 {
		t.Fatal("fixture did not charge storage")
	}
	for n := 0; n < 16; n++ {
		if !reflect.DeepEqual(AnalyzeUtilities(w, a.Status), a.Utilities) {
			t.Fatal("fractional storage charging is not exactly repeatable")
		}
	}
	energy, water := 0.0, 0.0
	for _, c := range a.Utilities.BatteryChanges {
		energy += c.Delta
	}
	for _, c := range a.Utilities.TankChanges {
		water += c.Delta
	}
	closeNumber(t, energy, a.Utilities.Report.Power.Charged-a.Utilities.Report.Power.Discharged)
	closeNumber(t, water, a.Utilities.Report.Water.Charged-a.Utilities.Report.Water.Discharged)
	AdvanceStorage(w, a.Utilities)
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
