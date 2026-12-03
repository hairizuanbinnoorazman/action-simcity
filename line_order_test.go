package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func orderedTramCity(t *testing.T) (*World, string, []int) {
	t.Helper()
	w := commuteCity(t)
	put(t, w, 24, 63, "stationTram")
	line := Analyze(w).Lines[0]
	if r := ConfigureLine(w, line.ID, 4, 0); !r.OK {
		t.Fatal(r.Reason)
	}
	return w, line.ID, append([]int{}, line.Stations...)
}

func TestStopOrderChangesRealServiceAndKeepsIdentity(t *testing.T) {
	w, id, original := orderedTramCity(t)
	before := Analyze(w).Lines[0]
	// Grid ordering creates 24->22->40; visit 22->24->40 instead.
	order := []int{original[1], original[0], original[2]}
	if r := ConfigureLineOrder(w, id, order); !r.OK {
		t.Fatal(r.Reason)
	}
	order[0] = -1 // The command must own its input.
	after := Analyze(w).Lines[0]
	if after.ID != id || after.Fleet != before.Fleet || after.Fare != before.Fare || after.RoundTripMinutes >= before.RoundTripMinutes || after.Headway >= before.Headway {
		t.Fatalf("order did not shorten the real service: before %+v after %+v", before, after)
	}
	if after.Legs[0].From != original[1] || after.Legs[0].To != original[0] {
		t.Fatal("routing ignored edited order")
	}
	report, _ := PlanTransport(w, Analyze(w), false)
	if report.Transit == 0 {
		t.Fatalf("ordered service did not carry commuters: %+v preview %+v", report, PreviewCommute(w, Analyze(w), 63*Size+22))
	}
	// A temporary missing intermediate stop must not erase its place on recovery.
	saved := w.Tiles[original[0]].Building
	w.Tiles[original[0]].Building = ""
	absent := Analyze(w).Lines[0]
	if !reflect.DeepEqual(absent.Stations, []int{original[1], original[2]}) {
		t.Fatal("unavailable stop was not skipped")
	}
	w.Tiles[original[0]].Building = saved
	if !reflect.DeepEqual(Analyze(w).Lines[0].Stations, after.Stations) {
		t.Fatal("recovery lost saved stop order")
	}
	clone := w.Clone()
	clone.LineOrders[id][0] = -1
	if w.LineOrders[id][0] != original[1] {
		t.Fatal("cloned world aliases order")
	}
	for _, bad := range [][]int{{original[0]}, {original[0], original[0], original[2]}, {original[0], original[1], w.CellCount()}} {
		prior := append([]int{}, w.LineOrders[id]...)
		if ConfigureLineOrder(w, id, bad).OK || !reflect.DeepEqual(prior, w.LineOrders[id]) {
			t.Fatal("invalid order mutated world")
		}
	}
	if ConfigureLineOrder(w, "bus:0", after.Stations).OK {
		t.Fatal("edited nonexistent service")
	}
	if !ConfigureLineOrder(w, id, nil).OK || !reflect.DeepEqual(Analyze(w).Lines[0].Stations, original) {
		t.Fatal("automatic reset failed")
	}
}

func TestStopOrderPersistsThroughCommandsAndRestart(t *testing.T) {
	w, id, stops := orderedTramCity(t)
	order := []int{stops[1], stops[0], stops[2]}
	data, _ := json.Marshal(w)
	dir := t.TempDir()
	e := newEngineTest(t, dir)
	defer func() { e.Close() }()
	for _, c := range []Command{{Type: "import", Data: data}, {Type: "line-order", ID: id, Stops: order}, {Type: "save"}, {Type: "line-order", ID: id}, {Type: "load"}} {
		if r := doCommand(t, e, c); !r.OK {
			t.Fatal(r.Reason)
		}
	}
	if !reflect.DeepEqual(stateOf(t, e).Analysis.Lines[0].Stations, order) {
		t.Fatal("checkpoint lost order")
	}
	e.Close()
	e = newEngineTest(t, dir)
	if !reflect.DeepEqual(stateOf(t, e).Analysis.Lines[0].Stations, order) {
		t.Fatal("restart lost order")
	}
	for _, bad := range []map[string][]int{{id: {-1, stops[0]}}, {id: {stops[0], stops[0]}}, {"tram:999999999999999999999": stops}, {"invalid": stops}} {
		malformed := w.Clone()
		malformed.LineOrders = bad
		bytes, _ := json.Marshal(malformed)
		if _, err := LoadWorld(bytes); err == nil {
			t.Fatal("malformed order accepted")
		}
	}
}

func TestBusOrderKeepsConfigurationWhenPromotedToBRT(t *testing.T) {
	w := NewWorld()
	for x := 21; x <= 60; x++ {
		put(t, w, x, 64, "road")
	}
	for _, p := range []struct {
		x, y int
		k    string
	}{{20, 63, "power"}, {21, 63, "water"}, {25, 63, "busDepot"}, {22, 63, "busStop"}, {60, 63, "busStop"}, {24, 65, "busStop"}} {
		put(t, w, p.x, p.y, p.k)
	}
	before := Analyze(w).Lines[0]
	if !ConfigureLine(w, before.ID, 4, 0).OK {
		t.Fatal("configure")
	}
	desired := []int{before.Stations[1], before.Stations[0], before.Stations[2]}
	if r := ConfigureLineOrder(w, before.ID, desired); !r.OK {
		t.Fatal(r.Reason)
	}
	line := Analyze(w).Lines[0]
	if line.ID != before.ID || !reflect.DeepEqual(line.Stations, desired) || line.RoundTripMinutes >= before.RoundTripMinutes {
		t.Fatal("bus ignored stop order")
	}
	for x := 21; x <= 60; x++ {
		put(t, w, x, 64, "busLane")
	}
	line = Analyze(w).Lines[0]
	if line.Mode != "brt" || line.ID != before.ID || line.Fleet != 4 || line.Fare != 0 || !reflect.DeepEqual(line.Stations, desired) {
		t.Fatalf("BRT lost edited configuration: %+v", line)
	}
}

func TestRailAndFerryConstructorsUseSavedOrder(t *testing.T) {
	for _, mode := range []string{"rail", "metro", "lrt", "tram", "ferry"} {
		t.Run(mode, func(t *testing.T) {
			w := NewWorld()
			for x := 22; x <= 40; x++ {
				tile := &w.Tiles[64*Size+x]
				if mode == "ferry" {
					tile.Terrain = "water"
					tile.Road = ""
				} else {
					tile.Track = Key(mode)
				}
			}
			stops := []int{63*Size + 24, 65*Size + 22, 65*Size + 40}
			complete := func() Line {
				if mode == "ferry" {
					return CompleteFerryLine(w, append([]int{}, stops...))
				}
				return CompleteLine(w, mode, append([]int{}, stops...))
			}
			before := complete()
			desired := []int{stops[1], stops[0], stops[2]}
			w.LineOrders = map[string][]int{before.ID: desired}
			after := complete()
			if len(after.Legs) != 2 || after.ID != before.ID || !reflect.DeepEqual(after.Stations, desired) || after.RoundTripMinutes >= before.RoundTripMinutes {
				t.Fatalf("saved order failed for %s: before %+v after %+v", mode, before, after)
			}
		})
	}
}
