package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestCrossingConstructionCostsLayersAndSave(t *testing.T) {
	for _, track := range []string{"rail", "lrt"} {
		t.Run(track, func(t *testing.T) {
			w := NewWorld()
			before := w.Money
			put(t, w, 15, 64, track)
			closeNumber(t, before-w.Money, catalog.Tools[track].Cost+crossingBuildCost)
			if !LevelCrossing(w.Tiles[64*Size+15]) {
				t.Fatal("road-first crossing missing")
			}
			put(t, w, 25, 66, track)
			before = w.Money
			put(t, w, 25, 66, "road")
			closeNumber(t, before-w.Money, catalog.Tools["road"].Cost+crossingBuildCost)
			before = w.Money
			put(t, w, 25, 66, "avenue")
			closeNumber(t, before-w.Money, catalog.Tools["avenue"].Cost)
			raw, err := json.Marshal(w)
			if err != nil {
				t.Fatal(err)
			}
			loaded, err := LoadWorld(raw)
			if err != nil {
				t.Fatal(err)
			}
			if !LevelCrossing(loaded.Tiles[66*Size+25]) {
				t.Fatal("save/load lost crossing")
			}
			put(t, loaded, 25, 66, "bulldoze")
			if loaded.Tiles[66*Size+25].Track != "" || loaded.Tiles[66*Size+25].Road != "avenue" {
				t.Fatal("demolition should remove track and preserve road")
			}
		})
	}
}
func TestCrossingRejectsExpresswaysWaterAndInsufficientFunds(t *testing.T) {
	w := NewWorld()
	put(t, w, 25, 66, "rail")
	put(t, w, 26, 66, "highway")
	tests := []struct {
		x, y int
		kind string
	}{{25, 66, "highway"}, {26, 66, "rail"}}
	for i, tile := range w.Tiles {
		if tile.Terrain == "water" {
			put(t, w, i%Size, i/Size, "road")
			tests = append(tests, struct {
				x, y int
				kind string
			}{i % Size, i / Size, "rail"})
			break
		}
	}
	w.Money = 40
	tests = append(tests, struct {
		x, y int
		kind string
	}{15, 64, "rail"})
	for _, test := range tests {
		before := w.Clone()
		if r := Build(w, test.x, test.y, test.kind); r.OK {
			t.Fatalf("invalid crossing accepted: %+v", test)
		}
		if w.Money != before.Money || !reflect.DeepEqual(w.Tiles, before.Tiles) {
			t.Fatal("rejected crossing charged money or changed map")
		}
	}
	bad := w.Clone()
	bad.Tiles[66*Size+25].Road = "highway"
	if ValidateWorld(bad) == nil {
		t.Fatal("import accepted expressway/rail shared tile")
	}
}
func TestCrossingChangesPassengerAndRoadRoutingTimes(t *testing.T) {
	w := starter(t)
	for x := 25; x <= 40; x++ {
		put(t, w, x, 66, "rail")
	}
	put(t, w, 25, 65, "stationRail")
	put(t, w, 40, 65, "stationRail")
	base := Analyze(w).Lines[0]
	put(t, w, 32, 66, "road")
	crossing := Analyze(w).Lines[0]
	closeNumber(t, crossing.RoundTripMinutes-base.RoundTripMinutes, 1.5)
	closeNumber(t, crossing.Headway-base.Headway, 1.5)

	roadCity := starter(t)
	before := makeRouteTree(roadCity, Analyze(roadCity), "car", nil).distance[64*Size+40]
	put(t, roadCity, 32, 64, "rail")
	after := makeRouteTree(roadCity, Analyze(roadCity), "car", nil).distance[64*Size+40]
	closeNumber(t, after-before, 1.5)

	busCity := starter(t)
	put(t, busCity, 25, 65, "busStop")
	put(t, busCity, 35, 65, "busStop")
	put(t, busCity, 28, 63, "busDepot")
	stops := []int{65*Size + 25, 65*Size + 35}
	busBefore := CompleteBusLine(busCity, stops)
	put(t, busCity, 30, 64, "rail")
	busAfter := CompleteBusLine(busCity, stops)
	closeNumber(t, busAfter.RoundTripMinutes-busBefore.RoundTripMinutes, 3)
}
func TestCrossingSlowsFreightAndPreservesStock(t *testing.T) {
	baseline := freightCity(t)
	// A 24-edge rail trip just fits a normal monthly travel budget.
	put(t, baseline, 54, 65, "bulldoze")
	put(t, baseline, 48, 65, "freightTerminal")
	crossing := baseline.Clone()
	put(t, crossing, 35, 66, "road")
	for _, w := range []*World{baseline, crossing} {
		freightMonth(t, w)
		freightMonth(t, w)
	}
	if baseline.Last.Freight.Unloaded == 0 || crossing.Last.Freight.Unloaded != 0 {
		t.Fatal("crossing did not delay freight beyond the clear route")
	}
	if crossing.Freight.Orders[0].Remaining <= 0 {
		t.Fatal("cargo remaining route invalid")
	}
	forecast := Analyze(crossing).Freight.NextPositions[crossing.Freight.Orders[0].ID]
	freightMonth(t, crossing)
	if crossing.Last.Freight.Unloaded == 0 || forecast != 24 {
		t.Fatal("crossing cargo failed to arrive on forecast step")
	}
}

func TestCrossingUpkeepIsChargedInCityBudget(t *testing.T) {
	crossing, clear := NewWorld(), NewWorld()
	put(t, crossing, 15, 64, "rail")
	put(t, clear, 15, 66, "rail")
	Step(crossing)
	Step(clear)
	closeNumber(t, crossing.Last.Expense-clear.Last.Expense, crossingUpkeep)
}
