package main

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

func trafficMonth(w *World, cars, public, freight map[int]float64) *TrafficReport {
	w.Month++
	r := StepTraffic(w, &TransportReport{CarPasses: cars, PublicPasses: public}, &GoodsReport{RoadPasses: freight})
	w.Last.Traffic = r
	return r
}
func TestTrafficClassConservationAndDrain(t *testing.T) {
	w := NewWorld()
	i := 64*Size + 10
	r := trafficMonth(w, map[int]float64{i: 100}, map[int]float64{i: 20}, map[int]float64{i: 10})
	closeNumber(t, r.Arrived.units(), 170)
	closeNumber(t, r.Served.units(), 60)
	closeNumber(t, r.After.units(), 110)
	if !AnalyzeTraffic(w).Roads[i].Jammed {
		t.Fatal("heavy backlog not detected")
	}
	for j := 0; j < 2; j++ {
		r = trafficMonth(w, nil, nil, nil)
		if err := ValidateWorld(w); err != nil {
			t.Fatal(err)
		}
	}
	closeNumber(t, r.After.units(), 0)
	if len(w.Traffic.Queues) != 0 {
		t.Fatal("demand-free road did not drain")
	}
}
func TestTrafficHeavyFreightUsesMoreCapacity(t *testing.T) {
	i := 64*Size + 10
	car, freight := NewWorld(), NewWorld()
	cr := trafficMonth(car, map[int]float64{i: 30}, nil, nil)
	fr := trafficMonth(freight, nil, nil, map[int]float64{i: 30})
	if cr.After.units() != 0 || fr.After.Freight != 10 {
		t.Fatal("heavy lorries did not consume three car-equivalent units")
	}
	if trafficDelay(freight, i, "freight") <= trafficDelay(car, i, "car") {
		t.Fatal("cargo pressure does not slow routing")
	}
}
func TestTrafficReservedBusLaneProtectsPublicService(t *testing.T) {
	w := NewWorld()
	i := 64*Size + 10
	put(t, w, 10, 64, "busLane")
	r := trafficMonth(w, map[int]float64{i: 60}, map[int]float64{i: 64}, map[int]float64{i: 20})
	if r.Served.Public < 60 || r.Served.Cars+3*r.Served.Freight > 40+1e-6 {
		t.Fatal("reserved lane leaked to general traffic")
	}
	if trafficDelay(w, i, "public") >= trafficDelay(w, i, "car") {
		t.Fatal("BRT lost its reserved-capacity benefit")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
func TestTrafficUpgradeAndRemovalAccounting(t *testing.T) {
	w := NewWorld()
	i := 64*Size + 10
	trafficMonth(w, map[int]float64{i: 100}, nil, nil)
	put(t, w, 10, 64, "avenue")
	if w.Traffic.Queues[i].Load.Cars != 40 {
		t.Fatal("upgrade discarded queue")
	}
	r := trafficMonth(w, nil, nil, nil)
	closeNumber(t, r.Served.Cars, 40)
	trafficMonth(w, map[int]float64{i: 180}, nil, nil)
	before := w.Traffic.Queues[i].Load
	put(t, w, 10, 64, "rail")
	put(t, w, 10, 64, "bulldoze")
	if !sameTrafficLoad(w.Traffic.Queues[i].Load, before) {
		t.Fatal("track removal discarded a retained road queue")
	}
	put(t, w, 10, 64, "bulldoze")
	if _, ok := w.Traffic.Queues[i]; ok {
		t.Fatal("removed road retained invisible queue")
	}
	if !sameTrafficLoad(w.Traffic.Cancelled[i], before) {
		t.Fatal("removed requests were not recorded")
	}
	r = trafficMonth(w, nil, nil, nil)
	if !sameTrafficLoad(r.Cancelled, before) || !sameTrafficLoad(r.Before, before) || r.Served.units() != 0 {
		t.Fatal("road removal did not reconcile cancellation")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
func TestTrafficQueueSaveCloneAndMalformedLedger(t *testing.T) {
	w := NewWorld()
	i := 64*Size + 10
	trafficMonth(w, map[int]float64{i: 100}, nil, nil)
	raw, _ := json.Marshal(w)
	loaded, err := LoadWorld(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(w.Traffic.Queues, loaded.Traffic.Queues) || !reflect.DeepEqual(w.Last.Traffic, loaded.Last.Traffic) {
		t.Fatal("save lost backlog or ledger")
	}
	c := w.Clone()
	delete(c.Traffic.Queues, i)
	if len(w.Traffic.Queues) != 1 {
		t.Fatal("clone shares mutable queue map")
	}
	for _, mutate := range []func(*World){func(c *World) { c.Traffic.Queues[i] = TrafficBacklog{TrafficLoad{Cars: -1}, 1} }, func(c *World) { c.Traffic.Queues[i] = TrafficBacklog{TrafficLoad{Cars: 40}, c.Month + 1} }, func(c *World) { r := *c.Last.Traffic; r.Served.Cars++; c.Last.Traffic = &r }} {
		c := w.Clone()
		mutate(c)
		if err := ValidateWorld(c); err == nil {
			t.Fatal("accepted corrupt queue/ledger")
		}
	}
}
func TestTrafficRoutingAvoidsCongestionWithoutSlowingBikes(t *testing.T) {
	w := starter(t)
	a := Analyze(w)
	beforeBike := makeRouteTree(w, a, "bike", nil).distance[64*Size+30]
	for x := 22; x <= 27; x++ {
		put(t, w, x, 66, "road")
	}
	for y := 65; y < 66; y++ {
		put(t, w, 22, y, "road")
		put(t, w, 27, y, "road")
	}
	source, to := 63*Size+23, 63*Size+26
	original, _ := newGoodsRouter(w).path(source, to)
	jam := 64*Size + 25
	found := false
	for _, i := range original {
		found = found || i == jam
	}
	if !found {
		t.Fatal("fixture does not use bottleneck")
	}
	trafficMonth(w, map[int]float64{jam: 1260}, nil, nil)
	path, _ := newGoodsRouter(w).path(source, to)
	for _, i := range path {
		if i == jam {
			t.Fatal("freight ignored a cheaper uncongested corridor")
		}
	}
	afterBike := makeRouteTree(w, Analyze(w), "bike", nil).distance[64*Size+30]
	closeNumber(t, afterBike, beforeBike)
}
func TestTrafficCarCountingExceedsDisplaySample(t *testing.T) {
	w := NewWorld()
	w.Money = 1000000
	for x := 21; x <= 85; x++ {
		put(t, w, x, 64, "road")
	}
	for _, y := range []int{60, 68} {
		for x := 5; x <= 30; x++ {
			put(t, w, x, y, "road")
		}
	}
	for y := 60; y <= 68; y++ {
		if w.Tiles[y*Size+30].Road == "" {
			put(t, w, 30, y, "road")
		}
	}
	for _, y := range []int{59, 61, 63, 65, 67, 69} {
		for x := 5; x <= 29; x++ {
			put(t, w, x, y, "home")
			w.Tiles[y*Size+x].Pop = 2
		}
	}
	for x := 70; x <= 84; x++ {
		put(t, w, x, 63, "factory")
	}
	labels, _ := RoadComponents(w)
	a := &Analysis{RoadLabels: labels, Groups: []RoadGroup{{Jobs: 360}}, Jobs: 360, Status: map[int]*Status{}}
	for i, tile := range w.Tiles {
		if tile.Building != "" {
			a.Status[i] = &Status{Component: 0, Road: true, Active: true}
		}
	}
	r, _ := PlanTransport(w, a, false)
	if r.Car != 150 || len(r.Journeys) != 120 || r.CarPasses[64*Size+50] != 300 {
		t.Fatalf("sample truncated full car demand: cars %d, samples %d, passes %g", r.Car, len(r.Journeys), r.CarPasses[64*Size+50])
	}
	growth, _ := PlanTransport(w, a, true)
	if len(growth.CarPasses) != 0 || len(growth.PublicPasses) != 0 {
		t.Fatal("prospective growth created real traffic")
	}
}
func TestTrafficEmptyOperatedBusesAndSuspension(t *testing.T) {
	w := NewWorld()
	path := []int{64*Size + 5, 64*Size + 6}
	a := Analyze(w)
	a.Lines = []Line{{ID: "test-bus", Mode: "bus", Fleet: 8, Path: path, Capacity: 1344}}
	r, _ := PlanTransport(w, a, false)
	if r.PublicPasses[path[0]] != 64 || r.Transit != 0 {
		t.Fatal("empty operated buses were not counted independently of riders")
	}
	a.Lines[0].Fleet = 0
	r, _ = PlanTransport(w, a, false)
	if len(r.PublicPasses) != 0 {
		t.Fatal("suspended bus created demand")
	}
}
func TestTrafficRealFreightOnly(t *testing.T) {
	w := starter(t)
	w.GoodsStocks = nil
	Step(w)
	foodPasses := 0.0
	for _, n := range w.Last.FoodLogistics.RoadPasses {
		foodPasses += n
	}
	if w.Last.Goods.UnlocatedUsed == 0 || len(w.Last.Goods.RoadPasses) != 0 || math.Abs(w.Last.Traffic.Arrived.Freight-foodPasses) > 1e-7 {
		t.Fatal("anonymous legacy goods invented trucks")
	}
	w.Goods = 0
	w.GoodsStocks = nil
	Step(w)
	if w.Last.Goods.Delivered <= 0 {
		t.Fatal("factory did not supply actual goods")
	}
	for i, n := range w.Last.Goods.RoadPasses {
		closeNumber(t, w.Last.Traffic.Cells[i].Arrived.Freight, n+w.Last.FoodLogistics.RoadPasses[i])
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}

func TestTrafficBusQueuesAndCancellationSurviveServerRestart(t *testing.T) {
	dir := t.TempDir()
	e := newEngineTest(t, dir)
	defer func() {
		if e != nil {
			e.Close()
		}
	}()
	placements := []Placement{}
	for x := 21; x <= 35; x++ {
		placements = append(placements, Placement{x, 64, "road"})
	}
	placements = append(placements, Placement{18, 63, "power"}, Placement{19, 63, "water"}, Placement{28, 63, "busDepot"}, Placement{24, 65, "busStop"}, Placement{35, 65, "busStop"})
	if r := doCommand(t, e, Command{Type: "build", Placements: placements}); !r.OK {
		t.Fatal(r.Reason)
	}
	if r := doCommand(t, e, Command{Type: "line", ID: "bus:8344", Fleet: 8, Fare: 0}); !r.OK {
		t.Fatal(r.Reason)
	}
	doCommand(t, e, Command{Type: "step"})
	i := 64*Size + 30
	before := stateOf(t, e).World.Traffic
	if before.Queues[i].Load.Public != 34 {
		t.Fatal("real fleet did not produce a backlog")
	}
	e.Close()
	e = nil
	var err error
	e, err = NewEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(stateOf(t, e).World.Traffic, before) {
		t.Fatal("restart lost class-specific backlog")
	}
	doCommand(t, e, Command{Type: "step"})
	if stateOf(t, e).World.Traffic.Queues[i].Load.Public != 68 {
		t.Fatal("restart repeated or skipped queue service")
	}
	if !doCommand(t, e, Command{Type: "build", Placements: []Placement{{30, 64, "bulldoze"}}}).OK {
		t.Fatal("road removal failed")
	}
	e.Close()
	e = nil
	e, err = NewEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	if stateOf(t, e).World.Traffic.Cancelled[i].Public != 68 {
		t.Fatal("pending cancellation lost on restart")
	}
	doCommand(t, e, Command{Type: "step"})
	world := stateOf(t, e).World
	if world.Last.Traffic.Cancelled.Public != 68 || world.Last.Traffic.Arrived.Public != 0 {
		t.Fatal("restart duplicated cancellation or operated a broken route")
	}
}

func TestTrafficLedgerRejectsUnrecordedQueueChanges(t *testing.T) {
	w := NewWorld()
	i := 64*Size + 10
	trafficMonth(w, map[int]float64{i: 100}, nil, nil)
	q := w.Traffic.Queues[i]
	q.Load.Cars++
	w.Traffic.Queues[i] = q
	if err := ValidateWorld(w); err == nil {
		t.Fatal("positive but unrecorded queue growth accepted")
	}
}

func TestTrafficReservedCapacityCannotHideGeneralLanePressure(t *testing.T) {
	closeNumber(t, trafficDemandRatio(TrafficLoad{Freight: 13}, 40, 120), .975)
	closeNumber(t, trafficDemandRatio(TrafficLoad{Public: 64}, 40, 120), .8)
}
