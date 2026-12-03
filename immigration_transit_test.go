package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func immigrationMetroCity(t *testing.T) *World {
	t.Helper()
	w := gatewayRoadWorld()
	for x := 0; x <= 25; x++ {
		put(t, w, x, 64, "road")
	}
	for x := 55; x <= 70; x++ {
		put(t, w, x, 64, "road")
	}
	for _, p := range []struct {
		x int
		k string
	}{{18, "power"}, {19, "water"}, {55, "power"}, {56, "water"}, {57, "factory"}, {58, "farm"}, {60, "home"}} {
		put(t, w, p.x, 63, p.k)
	}
	for x := 20; x <= 65; x++ {
		put(t, w, x, 66, "metro")
	}
	put(t, w, 20, 65, "stationMetro")
	put(t, w, 65, 65, "stationMetro")
	addFoodStock(w, 63*Size+58, "farm", 20)
	w.Food += 20 // Established reserve before passenger-only access.
	return w
}
func TestImmigrationMetroReachesRoadDisconnectedHomes(t *testing.T) {
	w := immigrationMetroCity(t)
	home := 63*Size + 60
	Step(w)
	r := w.Last.Immigration
	if w.Tiles[home].Pop != 4 || r.TransitSettled != 4 || len(r.Journeys) != 1 || r.Journeys[0].Mode != "transit" {
		t.Fatalf("metro failed to connect arrivals: %+v", r)
	}
	if !reflect.DeepEqual(r.Journeys[0].Stops, []int{65*Size + 20, 65*Size + 65}) {
		t.Fatalf("boarding/alighting stops reversed or omitted: %+v", r.Journeys[0].Stops)
	}
	line := w.Last.Transport.Lines[0]
	if line.ImmigrationPassengers != 4 || line.Passengers < 4 || line.Passengers > line.Capacity {
		t.Fatalf("shared seat ledger wrong: %+v", line)
	}
	if len(r.RoadPasses) != 1 || r.RoadPasses[64*Size] != 2 {
		t.Fatal("transit arrival fabricated driving across disconnected roads")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
	a := Analyze(w)
	id := a.Lines[0].ID
	ConfigureLine(w, id, 0, 0)
	Step(w)
	if w.Last.Immigration.Settled != 0 || w.Tiles[home].Pop != 4 {
		t.Fatal("suspended metro admitted passengers or erased working households")
	}
	if h := w.Last.Immigration.Homes[home]; h.Service != id || !strings.Contains(h.Reason, "fleet 0") {
		t.Fatalf("suspension not diagnosed: %+v", h)
	}
	ConfigureLine(w, id, 1, 0)
	Step(w)
	if w.Last.Immigration.TransitSettled != 4 {
		t.Fatal("restored metro did not resume admissions")
	}
}
func TestImmigrationTransitProtectsExistingCommuterSeats(t *testing.T) {
	w := immigrationMetroCity(t)
	a := Analyze(w)
	l := a.Lines[0]
	home := 63*Size + 60
	demand := &TransportReport{Lines: []RouteLineStats{{ID: l.ID, Passengers: l.Capacity*2 - 2, Capacity: l.Capacity * 2}}}
	movement := NewMigration(0)
	r := AllocateImmigration(w, a, map[int]int{home: 4}, movement, demand)
	if r.TransitSettled != 2 || r.Waiting != 2 || r.TransitBoardings[l.ID] != 2 {
		t.Fatalf("existing commuter seats were double-booked: %+v", r)
	}
	tr, _ := PlanTransport(w, a, false, r.TransitBoardings)
	if tr.Lines[0].ImmigrationPassengers != 2 || tr.Lines[0].Passengers > tr.Lines[0].Capacity {
		t.Fatal("actual commuter pass discarded immigration reservation")
	}
}
func TestImmigrationRepeatedBoardingsConsumeSeatsPerBoarding(t *testing.T) {
	model := &immigrationTransit{seats: map[string]int{"metro:1": 5, "rail:2": 3}}
	route := immigrationTransitRoute{boardings: []string{"metro:1", "metro:1", "rail:2"}}
	if got := model.available(route, 4, map[string]int{"metro:1": 1}); got != 2 {
		t.Fatalf("repeated boarding capacity=%d, want2", got)
	}
}
func TestImmigrationAirportTransitNeedsNoFabricatedCars(t *testing.T) {
	w := immigrationMetroCity(t)
	w.Tiles[64*Size].Road = ""
	put(t, w, 22, 62, "airport")
	Step(w)
	r := w.Last.Immigration
	if r.TransitSettled != 4 || len(r.RoadPasses) != 0 || r.Journeys[0].Cars != 0 {
		t.Fatalf("airport transit invented car movements: %+v", r)
	}
	if w.Last.Aviation.ImmigrationFlights != 1 || w.Last.Aviation.ImmigrantArrivals != 4 {
		t.Fatal("airport arrivals missing")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}

func TestImmigrationTransfersReserveEveryService(t *testing.T) {
	w := gatewayRoadWorld()
	for _, span := range [][2]int{{0, 25}, {45, 65}, {88, 100}} {
		for x := span[0]; x <= span[1]; x++ {
			put(t, w, x, 64, "road")
		}
	}
	for _, x := range []int{18, 45, 88} {
		put(t, w, x, 63, "power")
		put(t, w, x+1, 63, "water")
	}
	put(t, w, 90, 63, "factory")
	put(t, w, 92, 63, "home")
	put(t, w, 94, 63, "farm") // Passenger rail is not a food freight link.
	addFoodStock(w, 63*Size+94, "farm", 20)
	w.Food += 20
	for x := 20; x <= 50; x++ {
		put(t, w, x, 66, "metro")
	}
	for x := 60; x <= 90; x++ {
		put(t, w, x, 66, "lrt")
	}
	put(t, w, 20, 65, "stationMetro")
	put(t, w, 50, 65, "stationMetro")
	put(t, w, 60, 65, "stationLrt")
	put(t, w, 90, 65, "stationLrt")
	Step(w)
	r := w.Last.Immigration
	if r.TransitSettled != 4 || len(r.TransitBoardings) != 2 {
		t.Fatalf("metro/LRT transfer failed: %+v", r)
	}
	for _, n := range r.TransitBoardings {
		if n != 4 {
			t.Fatal("transfer omitted a boarding reservation")
		}
	}
	if len(r.Journeys) != 1 || len(r.Journeys[0].Boardings) != 2 {
		t.Fatal("transfer itinerary lost")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
func TestImmigrationCanUseBusWhenCarRoadHasBacklog(t *testing.T) {
	w := starter(t)
	put(t, w, 28, 63, "busDepot")
	put(t, w, 8, 65, "busStop")
	put(t, w, 35, 65, "busStop")
	id := Analyze(w).Lines[0].ID
	ConfigureLine(w, id, 1, 2)
	w.Traffic = &TrafficState{Queues: map[int]TrafficBacklog{64*Size + 10: {Load: TrafficLoad{Freight: 30}, Since: 1}}}
	Step(w)
	r := w.Last.Immigration
	if r.TransitSettled != 8 || r.TransitFares != 16 || len(r.RoadPasses) != 1 {
		t.Fatalf("bus did not provide onward arrival route: %+v", r)
	}
	if w.Last.Transport.Lines[0].ImmigrationPassengers != 8 {
		t.Fatal("bus arrival occupancy missing")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}

func TestImmigrationDoesNotDeadlockOnHypotheticalFutureCommuters(t *testing.T) {
	w := immigrationMetroCity(t)
	Build(w, 57, 63, "bulldoze")
	Build(w, 58, 63, "bulldoze")
	put(t, w, 17, 63, "factory")
	a := Analyze(w)
	a.Lines[0].Capacity = 2
	home := 63*Size + 60
	forecast, support := PlanTransport(w, a, true)
	if forecast.Lines[0].Passengers != 4 || support[home] < 4 {
		t.Fatal("test did not saturate projected commuter budget")
	}
	current, _ := PlanTransport(w, a, false)
	r := AllocateImmigration(w, a, map[int]int{home: 4}, NewMigration(0), current)
	if r.TransitSettled != 4 {
		t.Fatal("hypothetical future riders blocked every initial arrival")
	}
	actual, _ := PlanTransport(w, a, false, r.TransitBoardings)
	if actual.Lines[0].Passengers != 4 || actual.Lines[0].ImmigrationPassengers != 4 || actual.Served != 0 {
		t.Fatal("arrival seats were double-booked by new commuters")
	}
	next, _ := PlanTransport(w, a, false)
	if next.Served != 2 {
		t.Fatal("settled workers could not commute after the one-time arrival reservation")
	}
}

func TestImmigrationTransitReservationsSurviveRestartOnce(t *testing.T) {
	w := immigrationMetroCity(t)
	Step(w)
	data, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	e := newEngineTest(t, dir)
	defer func() {
		if e != nil {
			e.Close()
		}
	}()
	if r := doCommand(t, e, Command{Type: "import", Data: data}); !r.OK {
		t.Fatal(r.Reason)
	}
	e.Close()
	e = nil
	e, err = NewEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(stateOf(t, e).World.Last.Immigration.TransitBoardings, w.Last.Immigration.TransitBoardings) {
		t.Fatal("restart lost boarding ledger")
	}
	doCommand(t, e, Command{Type: "step"})
	next := stateOf(t, e).World
	if next.Population != 8 || next.Last.Immigration.TransitSettled != 4 || next.Last.Transport.Lines[0].ImmigrationPassengers != 4 {
		t.Fatal("restart replayed or lost one-time reservations")
	}
}
func TestImmigrationTransitLedgerRejectsTampering(t *testing.T) {
	w := immigrationMetroCity(t)
	Step(w)
	data, _ := json.Marshal(w)
	edits := []func(*World){
		func(c *World) {
			for id := range c.Last.Immigration.TransitBoardings {
				c.Last.Immigration.TransitBoardings[id]++
			}
		},
		func(c *World) { c.Last.Transport.Lines[0].Passengers = c.Last.Transport.Lines[0].Capacity + 1 },
		func(c *World) { c.Last.Immigration.TransitFares = 10000 },
		func(c *World) { c.Last.Immigration.TransitSettled++ },
	}
	for _, edit := range edits {
		var c World
		if err := json.Unmarshal(data, &c); err != nil {
			t.Fatal(err)
		}
		edit(&c)
		if ValidateWorld(&c) == nil {
			t.Fatal("inconsistent transit allocation accepted")
		}
	}
}

func TestStationPlacementExplainsRoadConflict(t *testing.T) {
	w := NewWorld()
	money := w.Money
	result := Build(w, 20, 64, "stationMetro")
	if result.OK || !strings.Contains(result.Reason, "clear land") || !strings.Contains(result.Reason, "local road") || w.Money != money {
		t.Fatalf("unhelpful or charged invalid station placement: %+v", result)
	}
}

func TestDenseTransitBenchmarkHasServicedMetro(t *testing.T) {
	a := Analyze(DenseTransitWorld())
	if len(a.Lines) != 1 || a.Lines[0].Mode != "metro" || a.Lines[0].Fleet == 0 || len(a.Lines[0].Legs) == 0 {
		t.Fatal("dense transit benchmark has no operating metro")
	}
}
func TestImmigrationGatewaySearchIsDeterministic(t *testing.T) {
	w := immigrationMetroCity(t)
	a := Analyze(w)
	duplicate := a.Lines[0]
	duplicate.ID = "metro:2"
	a.Lines = append(a.Lines, duplicate)
	g := DiscoverPassengerGateways(w, a)[0]
	home := 63*Size + 60
	first, ok := newImmigrationTransit(w, a, nil).route(g, home)
	if !ok {
		t.Fatal("no transit route")
	}
	for n := 0; n < 12; n++ {
		next, ok := newImmigrationTransit(w, a, nil).route(g, home)
		if !ok || !reflect.DeepEqual(first, next) {
			t.Fatal("equal-cost services changed deterministic routing")
		}
	}
}
