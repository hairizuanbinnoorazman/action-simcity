package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func admissionMonth(t *testing.T, w *World, wanted map[int]int) *ImmigrationReport {
	t.Helper()
	movement := NewMigration(Population(w))
	r := AllocateImmigration(w, Analyze(w), wanted, movement)
	w.Month++
	movement.After = Population(w)
	w.Population = movement.After
	tr, _ := PlanTransport(w, Analyze(w), false, r.TransitBoardings)
	tr.ImmigrationPasses = r.RoadPasses
	tr.Fares += r.TransitFares
	traffic := StepTraffic(w, tr, nil)
	w.Last = Last{Immigration: r, Migration: movement, Transport: tr, Traffic: traffic}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
	return r
}
func TestImmigrationNoTeleportIntoDisconnectedHousing(t *testing.T) {
	w := starter(t)
	w.Tiles[10+64*Size].Road = ""
	addFoodStock(w, 63*Size+22, "farm", 20)
	w.Food += 20 // Prior harvest isolates the gateway test from food bootstrap.
	Step(w)
	if Population(w) != 0 || w.Last.Migration.Arrived != 0 || w.Last.Immigration.Settled != 0 {
		t.Fatal("residents appeared without gateway route")
	}
	if w.Last.Immigration.Homes[63*Size+24].Reason == "" {
		t.Fatal("missing blocked arrival explanation")
	}
	put(t, w, 10, 64, "road")
	Step(w)
	if w.Last.Immigration.Settled != 8 || w.Last.Migration.Arrived != 8 || len(w.Last.Immigration.RoadPasses) == 0 {
		t.Fatalf("reconnected road did not admit residents: %+v", w.Last.Immigration)
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
func TestImmigrationFreightBacklogHoldsAndReleasesCohorts(t *testing.T) {
	w := starter(t)
	cell := 64*Size + 20
	w.Traffic = &TrafficState{Queues: map[int]TrafficBacklog{cell: {Load: TrafficLoad{Freight: 30}, Since: 1}}}
	wanted := map[int]int{63*Size + 24: 4, 63*Size + 25: 4}
	r := admissionMonth(t, w, wanted)
	if r.Booked != 8 || r.Boarded != 8 || r.Settled != 0 || r.Waiting != 8 || Population(w) != 0 {
		t.Fatalf("freight backlog bypassed: %+v", r)
	}
	r = admissionMonth(t, w, wanted)
	if r.Before != 8 || r.Booked != 0 || r.Settled != 8 || r.After != 0 {
		t.Fatalf("held arrivals did not resume without duplication: %+v", r)
	}
	if w.Last.Traffic.Served.Cars < r.RoadPasses[cell] {
		t.Fatal("arrival route reservation not served")
	}
}
func TestImmigrationRoadReservationsShareFiniteTrafficCapacity(t *testing.T) {
	w := starter(t)
	r := AllocateImmigration(w, Analyze(w), map[int]int{63*Size + 24: 4}, NewMigration(0))
	cell := 64*Size + 20
	w.Month++
	tr := &TransportReport{ImmigrationPasses: r.RoadPasses, CarPasses: map[int]float64{cell: 100}, PublicPasses: map[int]float64{cell: 10}}
	report := StepTraffic(w, tr, &GoodsReport{RoadPasses: map[int]float64{cell: 20}})
	if report.Cells[cell].Served.units() > 60+1e-7 || report.Cells[cell].Served.Cars < r.RoadPasses[cell] || report.Cells[cell].After.units() == 0 {
		t.Fatal("admission reservation escaped finite shared road capacity")
	}
	closeNumber(t, report.Cells[cell].Arrived.Cars, 102)
}
func TestImmigrationPassengerPortScheduleAndConservation(t *testing.T) {
	w := passengerPortCity(t)
	w.Tiles[64*Size].Road = "" // sea gateway is now the only international access
	wanted := map[int]int{}
	for x := 21; x <= 25; x++ {
		put(t, w, x, 63, "home")
		wanted[63*Size+x] = 4
	}
	r := admissionMonth(t, w, wanted)
	if r.Booked != 20 || r.Boarded != 0 || r.Outside != 20 || r.Settled != 0 {
		t.Fatalf("ship sailed outside schedule: %+v", r)
	}
	r = admissionMonth(t, w, wanted)
	if r.Before != 20 || r.Booked != 0 || r.Boarded != 20 || r.Settled != 16 || r.Waiting != 4 {
		t.Fatalf("ship/processing capacity mismatch: %+v", r)
	}
	// The waiting cohort is processed on a non-sailing month, before new bookings.
	r = admissionMonth(t, w, wanted)
	if r.Before != 4 || r.Boarded != 0 || r.Settled != 4 || r.Outside != 16 || r.Waiting != 0 {
		t.Fatalf("onshore processing incorrectly requires another sailing: %+v", r)
	}
}
func TestImmigrationClosedGatewayHoldsThenDemolitionCancels(t *testing.T) {
	w := passengerPortCity(t)
	w.Tiles[64*Size].Road = ""
	put(t, w, 24, 63, "home")
	wanted := map[int]int{63*Size + 24: 4}
	admissionMonth(t, w, wanted)
	w.Tiles[20*Size+32].Terrain = "land"
	r := admissionMonth(t, w, wanted)
	if r.Before != 4 || r.Booked != 0 || r.Boarded != 0 || r.After != 4 {
		t.Fatal("closed terminal lost or admitted pending cohort")
	}
	if result := Build(w, 31, 63, "bulldoze"); !result.OK {
		t.Fatal(result.Reason)
	}
	r = admissionMonth(t, w, wanted)
	if r.Cancelled != 4 || r.After != 0 || r.Cancellations["Gateway removed"] != 4 {
		t.Fatal("demolition left floating passengers")
	}
}
func TestImmigrationQueueCloneSaveAndTampering(t *testing.T) {
	w := passengerPortCity(t)
	w.Tiles[64*Size].Road = ""
	put(t, w, 24, 63, "home")
	admissionMonth(t, w, map[int]int{63*Size + 24: 4})
	c := w.Clone()
	c.Immigration.Queue[0].Outside--
	if reflect.DeepEqual(c.Immigration.Queue, w.Immigration.Queue) {
		t.Fatal("queue clone aliased")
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
	if !reflect.DeepEqual(restored.Immigration, w.Immigration) {
		t.Fatal("save lost immigration queue")
	}
	restored.Immigration.Queue[0].Outside++
	if ValidateWorld(&restored) == nil {
		t.Fatal("queue/report tampering accepted")
	}
}

func TestImmigrationCountsRoutesBeyondDisplaySample(t *testing.T) {
	w := gatewayRoadWorld()
	wanted := map[int]int{}
	for v := 2; v <= 113; v += 3 {
		for _, p := range [][4]int{{v, 0, v, 1}, {v, 127, v, 126}, {0, v, 1, v}, {127, v, 126, v}} {
			put(t, w, p[0], p[1], "road")
			put(t, w, p[2], p[3], "home")
			wanted[p[3]*Size+p[2]] = 4
		}
	}
	r := admissionMonth(t, w, wanted)
	if r.Settled != 608 || len(r.Journeys) != 120 || len(r.RoadPasses) != 152 {
		t.Fatalf("display sample truncated simulation: settled=%d journeys=%d road cells=%d", r.Settled, len(r.Journeys), len(r.RoadPasses))
	}
	closeNumber(t, w.Last.Traffic.Arrived.Cars, 304)
}
func TestImmigrationAirArrivalsShareRunwaySlots(t *testing.T) {
	w := starter(t)
	w.Tiles[64*Size].Road = ""
	put(t, w, 32, 62, "airport")
	wanted := map[int]int{63*Size + 24: 4, 63*Size + 25: 4}
	r := admissionMonth(t, w, wanted)
	if r.Boarded != 8 || r.Settled != 8 {
		t.Fatalf("airport did not admit arrivals: %+v", r)
	}
	_, avi, _ := StepMaritimeAndAviation(w, Analyze(w), nil, newGoodsReport(w), newFoodReport(), r)
	if avi.ImmigrationFlights != 1 || avi.ImmigrantArrivals != 8 || avi.FlightsHandled < 1 || avi.FlightsHandled > avi.RunwaySlots {
		t.Fatalf("immigration flight absent or doublebooked runway: %+v", avi)
	}
}

func TestImmigrationQueuesSurviveEngineRestartWithoutDuplicateArrivals(t *testing.T) {
	w := passengerPortCity(t)
	put(t, w, 26, 63, "farm") // Local food remains supplied after cutting border-road reserves.
	addFoodStock(w, 63*Size+26, "farm", 20)
	w.Food += 20
	w.Tiles[64*Size].Road = ""
	wanted := map[int]int{}
	for x := 21; x <= 25; x++ {
		put(t, w, x, 63, "home")
		wanted[63*Size+x] = 4
	}
	admissionMonth(t, w, wanted)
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
	if !reflect.DeepEqual(stateOf(t, e).World.Immigration, w.Immigration) {
		t.Fatal("restart lost pending ship cohort")
	}
	if r := doCommand(t, e, Command{Type: "step"}); !r.OK {
		t.Fatal(r.Reason)
	}
	first := stateOf(t, e).World.Last.Immigration
	if first.Before != 20 || first.Boarded != 20 || first.Settled != 16 || first.After != 4 {
		t.Fatalf("restart duplicated/skipped scheduled arrivals: %+v", first)
	}
	e.Close()
	e = nil
	e, err = NewEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	if r := doCommand(t, e, Command{Type: "step"}); !r.OK {
		t.Fatal(r.Reason)
	}
	second := stateOf(t, e).World.Last.Immigration
	if second.Before != 4 || second.Boarded != 0 || second.Settled != 4 {
		t.Fatalf("waiting passengers were lost or boarded twice: %+v", second)
	}
}

func TestImmigrationUnreachableOffersDoNotConsumeFoodAdmissionBudget(t *testing.T) {
	w := gatewayRoadWorld()
	w.Food = 1
	w.FoodStocks = nil
	for _, y := range []int{10, 20} {
		start := 10
		if y == 20 {
			start = 0
		}
		for x := start; x <= 30; x++ {
			put(t, w, x, y, "road")
		}
		for _, p := range []struct {
			x int
			k string
		}{{10, "power"}, {11, "water"}, {12, "factory"}, {13, "home"}, {15, "shop"}} {
			put(t, w, p.x, y-1, p.k)
		}
	}
	put(t, w, 14, 9, "home")
	Step(w)
	if w.Tiles[19*Size+13].Pop != 4 || w.Tiles[9*Size+13].Pop != 0 || w.Tiles[9*Size+14].Pop != 0 {
		t.Fatal("unreachable applicants consumed food reserved for actual settlement")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}

func TestImmigrationRespectsProtectedPublicCapacity(t *testing.T) {
	for _, public := range []float64{60, 80} {
		w := starter(t)
		cell := 64*Size + 20
		put(t, w, 20, 64, "busLane")
		w.Traffic = &TrafficState{Queues: map[int]TrafficBacklog{cell: {Load: TrafficLoad{Public: public}, Since: 1}}}
		r := admissionMonth(t, w, map[int]int{63*Size + 24: 4, 63*Size + 25: 4})
		if public == 60 && r.Settled != 8 {
			t.Fatal("protected public queue incorrectly consumed general road capacity")
		}
		if public == 80 && r.Settled != 0 {
			t.Fatal("public overflow did not consume general road capacity")
		}
	}
}
