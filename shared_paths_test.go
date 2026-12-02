package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func sharedPathCity(t *testing.T) *World {
	t.Helper()
	w := NewWorld()
	for x := 21; x <= 25; x++ {
		put(t, w, x, 64, "road")
	}
	for x := 40; x <= 50; x++ {
		put(t, w, x, 64, "road")
	}
	for _, p := range []struct {
		x int
		k string
	}{{24, "home"}, {40, "power"}, {41, "water"}, {42, "farm"}, {43, "factory"}} {
		put(t, w, p.x, 63, p.k)
	}
	for x := 26; x < 40; x++ {
		put(t, w, x, 64, "sharedPath")
	}
	for _, k := range []string{"cable", "pipe", "sewer"} {
		for x := 24; x <= 43; x++ {
			put(t, w, x, 64, k)
		}
	}
	w.Tiles[63*Size+24].Pop = 20
	w.Population = Population(w)
	return w
}
func TestSharedPathCommutesWithoutVehicleOrFreightAccess(t *testing.T) {
	w := sharedPathCity(t)
	home := 63*Size + 24
	cut := 64*Size + 32
	a := Analyze(w)
	if !a.Status[home].Active {
		t.Fatal(a.Status[home].Reason)
	}
	if a.RoadLabels[64*Size+24] == a.RoadLabels[64*Size+40] {
		t.Fatal("path merged vehicle districts")
	}
	p := PreviewCommute(w, a, home)
	if !p.OK || len(p.Choices) != 2 || p.Choices[0].Mode != "bike" {
		t.Fatalf("path commute missing: %+v", p)
	}
	for _, c := range p.Choices {
		found := false
		for _, i := range c.Path {
			if i == cut {
				found = true
			}
		}
		if !found || c.Mode == "car" {
			t.Fatal("choice bypassed path or allowed driving")
		}
	}
	r, _ := PlanTransport(w, a, false)
	if r.Served != 10 || r.Bike != 10 || r.Car != 0 {
		t.Fatalf("actual commuters failed: %+v", r)
	}
	if path, _ := newGoodsRouter(w).path(home, 63*Size+43); len(path) > 0 {
		t.Fatal("goods crossed nonmotor path")
	}
	c, reserved := roadTrafficCapacity(w.Tiles[cut])
	if c != 0 || reserved != 0 {
		t.Fatal("motor capacity on path")
	}
	if RoadConnection(w.Tiles[cut], w.Tiles[cut+1]) {
		t.Fatal("path admitted vehicles")
	}
	before := w.Tiles[cut].U
	put(t, w, 32, 64, "bulldoze")
	if w.Tiles[cut].U != before {
		t.Fatal("path demolition removed independent utilities")
	}
	r, _ = PlanTransport(w, Analyze(w), false)
	if r.Served != 0 {
		t.Fatal("workers crossed missing path")
	}
	put(t, w, 32, 64, "sharedPath")
	r, _ = PlanTransport(w, Analyze(w), false)
	if r.Bike != 10 {
		t.Fatal("repair did not recover cycling")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	var restored World
	if err = json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	if err = ValidateWorld(&restored); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(restored.Tiles, w.Tiles) {
		t.Fatal("path/utility state changed on round trip")
	}
}
func TestSharedPathConstructionHasNoFrontageOrConduits(t *testing.T) {
	w := NewWorld()
	i := 60*Size + 30
	put(t, w, 30, 60, "sharedPath")
	put(t, w, 0, 60, "sharedPath")
	for _, g := range Analyze(w).PassengerGateways {
		for _, cell := range g.Cells {
			if cell == 60*Size {
				t.Fatal("boundary path created an immigration checkpoint")
			}
		}
	}
	if w.Tiles[i].U != 0 || Front(w.Tiles[i].Road) || IsRoad(w.Tiles[i].Road) {
		t.Fatal("path granted vehicle frontage/conduits")
	}
	put(t, w, 30, 59, "home")
	if Analyze(w).Status[59*Size+30].Road {
		t.Fatal("path supplied building road access")
	}
	put(t, w, 31, 60, "road")
	money := w.Money
	if Build(w, 31, 60, "sharedPath").OK || w.Money != money {
		t.Fatal("path silently replaced road")
	}
	if Build(w, 30, 60, "rail").OK || Build(w, 30, 60, "tram").OK {
		t.Fatal("surface rail occupied path")
	}
	put(t, w, 30, 60, "metro")
	put(t, w, 32, 60, "rail")
	if Build(w, 32, 60, "sharedPath").OK {
		t.Fatal("path occupied surface rail")
	}
	for j, tile := range w.Tiles {
		if tile.Terrain == "water" {
			put(t, w, j%Size, j/Size, "sharedPath")
			if w.Tiles[j].U != 0 {
				t.Fatal("bridge created conduits")
			}
			break
		}
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}

func TestSharedPathWalkingAccessToImmigrationTransit(t *testing.T) {
	w := immigrationMetroCity(t)
	put(t, w, 10, 64, "bulldoze")
	put(t, w, 10, 64, "sharedPath")
	Step(w)
	r := w.Last.Immigration
	if r.TransitSettled != 4 || len(r.Journeys) != 1 {
		t.Fatalf("path walking catchment blocked transit: %+v", r)
	}
	found := false
	for _, i := range r.Journeys[0].Path {
		if i == 64*Size+10 {
			found = true
		}
	}
	if !found {
		t.Fatal("arrival itinerary omitted walking path")
	}
	if r.RoadPasses[64*Size+10] != 0 {
		t.Fatal("immigrant cars crossed walking path")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
