package main

import (
	"encoding/json"
	"math"
	"testing"
)

func expresswayCity(t *testing.T) *World {
	t.Helper()
	w := NewWorld()
	w.Money = 100000
	w.Goods = 100
	for x := 21; x <= 24; x++ {
		put(t, w, x, 64, "road")
	}
	for x := 34; x <= 38; x++ {
		put(t, w, x, 64, "road")
	}
	for x := 18; x <= 38; x++ {
		for _, k := range []string{"cable", "pipe", "sewer"} {
			put(t, w, x, 64, k)
		}
	}
	put(t, w, 18, 63, "power")
	put(t, w, 19, 63, "water")
	put(t, w, 23, 63, "home")
	w.Tiles[63*Size+23].Pop = 20
	put(t, w, 35, 63, "factory")
	put(t, w, 36, 63, "shop")
	for x := 24; x <= 34; x++ {
		put(t, w, x, 60, "highway")
	}
	for y := 61; y <= 63; y++ {
		put(t, w, 24, y, "highway")
		put(t, w, 34, y, "highway")
	}
	w.Population = Population(w)
	return w
}
func connectRamps(t *testing.T, w *World) {
	t.Helper()
	put(t, w, 24, 63, "ramp")
	put(t, w, 34, 63, "ramp")
}
func TestExpresswayRequiresRampsForJobsAndResourceAccess(t *testing.T) {
	w := expresswayCity(t)
	a := Analyze(w)
	if a.Status[63*Size+23].Component == a.Status[63*Size+35].Component {
		t.Fatal("street/highway touch joined districts")
	}
	report, _ := PlanTransport(w, a, false)
	if report.Served != 0 {
		t.Fatal("workers entered highway without ramps")
	}
	if r := Redirect(w, a, "Harbor", "goods", 20); r.OK {
		t.Fatal("disconnected producer obtained outside road access")
	}
	put(t, w, 24, 63, "ramp")
	if !math.IsInf(makeRouteTree(w, Analyze(w), "car", nil).distance[64*Size+23], 1) {
		t.Fatal("one ramp bypassed missing destination access")
	}
	put(t, w, 34, 63, "ramp")
	a = Analyze(w)
	if a.Status[63*Size+23].Component != a.Status[63*Size+35].Component {
		t.Fatal("ramps failed to join vehicle districts")
	}
	report, _ = PlanTransport(w, a, false)
	if report.Served != 10 || report.Car != 10 {
		t.Fatalf("ramp commute unavailable: %+v", report)
	}
	for _, mode := range []string{"walk", "bike"} {
		if !math.IsInf(makeRouteTree(w, a, mode, nil).distance[64*Size+23], 1) {
			t.Fatalf("%s entered highway/ramp", mode)
		}
	}
	if r := Redirect(w, a, "Harbor", "goods", 20); !r.OK {
		t.Fatal(r.Reason)
	}
	put(t, w, 34, 63, "bulldoze")
	report, _ = PlanTransport(w, Analyze(w), false)
	if report.Served != 0 {
		t.Fatal("ramp demolition did not remove remote job access")
	}
}
func TestExpresswayBusCivicAndFreightUseSameAccessRules(t *testing.T) {
	w := expresswayCity(t)
	put(t, w, 22, 65, "busStop")
	put(t, w, 37, 65, "busStop")
	put(t, w, 20, 65, "busDepot")
	if path, _ := roadPath(w, 65*Size+22, 65*Size+37); len(path) != 0 {
		t.Fatal("bus bypassed missing ramps")
	}
	if civicReach(w, 63*Size+23).distance[64*Size+37] >= 0 {
		t.Fatal("emergency road reach bypassed missing ramps")
	}
	connectRamps(t, w)
	if path, _ := roadPath(w, 65*Size+22, 65*Size+37); len(path) == 0 {
		t.Fatal("bus did not use connected ramps")
	}
	if len(Analyze(w).Lines) != 1 {
		t.Fatal("bus service did not activate across ramps")
	}
	if civicReach(w, 63*Size+23).distance[64*Size+37] < 0 {
		t.Fatal("emergency road reach did not use ramps")
	}
	freight := expresswayCity(t)
	put(t, freight, 22, 65, "freightTerminal")
	put(t, freight, 22, 66, "rail")
	if _, ok := Analyze(freight).Freight.catchments[63*Size+35]; ok {
		t.Fatal("freight catchment crossed blocked highway entrance")
	}
	connectRamps(t, freight)
	if owner := Analyze(freight).Freight.catchments[63*Size+35]; owner != 65*Size+22 {
		t.Fatal("freight road catchment failed to use ramps")
	}
}
func TestRampConstructionFrontageUtilitiesAndPersistence(t *testing.T) {
	w := expresswayCity(t)
	before := w.Money
	connectRamps(t, w)
	closeNumber(t, before-w.Money, 120)
	if w.Tiles[63*Size+24].U != 0 {
		t.Fatal("new ramp installed local utility conduits")
	}
	put(t, w, 25, 63, "home") // Adjacent only to a ramp, no local road.
	if Analyze(w).Status[63*Size+25].Road {
		t.Fatal("ramp provided building frontage")
	}
	if r := Build(w, 24, 63, "tram"); r.OK {
		t.Fatal("tram permitted on ramp")
	}
	if r := Build(w, 24, 63, "rail"); r.OK {
		t.Fatal("level crossing permitted on ramp")
	}
	raw, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadWorld(raw)
	if err != nil {
		t.Fatal(err)
	}
	h := Analyze(loaded).Highways
	if len(h.Ramps) != 2 || !h.Ramps[0].Connected || !h.Ramps[1].Connected {
		t.Fatal("save/load changed ramp access")
	}
	local := loaded.Tiles[64*Size+24]
	highway := loaded.Tiles[62*Size+24]
	if RoadConnection(local, highway) || RoadConnection(highway, local) {
		t.Fatal("direct street/highway edge is not blocked symmetrically")
	}
	put(t, loaded, 34, 63, "road")
	if Analyze(loaded).Status[63*Size+23].Component == Analyze(loaded).Status[63*Size+35].Component {
		t.Fatal("replacing ramp with street retained highway access")
	}
}

func TestRampDiagnosticsFollowRampCorridorNotWholeCity(t *testing.T) {
	w := expresswayCity(t)
	connectRamps(t, w)
	put(t, w, 20, 65, "ramp") // Spur touching the city street, but not the highway corridor.
	put(t, w, 30, 55, "ramp") // Neither endpoint is present.
	h := Analyze(w).Highways
	foundSpur, foundIsolated := false, false
	for _, r := range h.Ramps {
		if r.Tile == 65*Size+20 {
			foundSpur = true
			if r.Connected {
				t.Fatal("ramp spur inherited another interchange's connected status")
			}
		}
		if r.Tile == 55*Size+30 {
			foundIsolated = true
			if r.Connected || r.Reason != "Isolated ramp: connect this corridor to both a local street and an expressway." {
				t.Fatal("isolated ramp failed to name both missing connections")
			}
		}
	}
	if !foundSpur || !foundIsolated {
		t.Fatal("missing ramp diagnostics")
	}
}
