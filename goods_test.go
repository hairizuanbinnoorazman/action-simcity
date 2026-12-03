package main

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

func TestGoodsFactoryDeliveryRequiresRealRoute(t *testing.T) {
	w := staffedFactoryCity(t)
	w.Goods = 0
	w.GoodsStocks = nil
	factory, shop := 63*Size+23, 63*Size+26
	Step(w)
	r := w.Last.Goods
	if len(r.Movements) != 1 || r.Movements[0].From != factory || r.Movements[0].To != shop || r.Movements[0].Amount != 3 {
		t.Fatalf("invented/missing delivery: %+v", r)
	}
	closeNumber(t, w.Goods, 7)
	closeNumber(t, locatedGoods(w), 7)
	for _, cell := range r.Movements[0].Path {
		closeNumber(t, r.RoadPasses[cell], 1)
	}
	put(t, w, 25, 64, "bulldoze")
	Step(w)
	if w.Last.Goods.Delivered != 0 || len(w.Last.Goods.RoadPasses) != 0 || w.Last.Goods.Unmet != 3 {
		t.Fatalf("cargo crossed disconnected roads: %+v", w.Last.Goods)
	}
	closeNumber(t, w.Goods, 7+w.Last.GoodsProduction)
	put(t, w, 25, 64, "road")
	Step(w)
	if w.Last.Goods.Delivered != 3 {
		t.Fatal("restored road did not restore sourced delivery")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
func TestGoodsLegacyAndDemolitionDoNotInventOrigins(t *testing.T) {
	w := starter(t)
	w.GoodsStocks = nil
	Step(w)
	if w.Last.Goods.UnlocatedUsed != 3 || len(w.Last.Goods.Movements) != 0 {
		t.Fatal("legacy stock invented truck origins")
	}
	before := w.Goods
	put(t, w, 23, 63, "bulldoze")
	if len(w.GoodsStocks) != 0 || w.Goods != before {
		t.Fatal("demolition lost stock or left phantom factory")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(w)
	loaded, err := LoadWorld(raw)
	if err != nil || loaded.Goods != w.Goods || len(loaded.GoodsStocks) != 0 {
		t.Fatalf("unlocated stock load: %v", err)
	}
}
func TestGoodsTruckRoutingRequiresRampsAndUsesAllFrontages(t *testing.T) {
	w := expresswayCity(t)
	r := newGoodsRouter(w)
	// Border stock cannot reach the eastern district through a highway touch.
	if p, _ := r.path(64*Size, 63*Size+36); len(p) != 0 {
		t.Fatal("lorry entered expressway without ramps")
	}
	connectRamps(t, w)
	r = newGoodsRouter(w)
	p, minutes := r.path(64*Size, 63*Size+36)
	if len(p) == 0 || minutes <= 0 {
		t.Fatal("valid freight road failed")
	}
	for j, cell := range p {
		if j > 0 && !RoadConnection(w.Tiles[p[j-1]], w.Tiles[cell]) {
			t.Fatal("invalid truck edge")
		}
	}
	// A 2x2 cargo airport with only its east frontage accessible.
	airport := 30*Size + 30
	put(t, w, 30, 30, "cargoAirport")
	for y := 30; y <= 35; y++ {
		put(t, w, 32, y, "road")
	}
	r = newGoodsRouter(w)
	p, _ = r.path(35*Size+32, airport)
	if len(p) == 0 || p[len(p)-1] != 30*Size+32 && p[len(p)-1] != 31*Size+32 {
		t.Fatal("2x2 gateway ignored non-anchor frontage")
	}
}
func TestGoodsTrafficCountsBeyondDisplaySamples(t *testing.T) {
	w := NewWorld()
	r := newGoodsReport(w)
	for i := 0; i < 150; i++ {
		recordGoodsMovement(r, 63*Size+1, 63*Size+2, 6, "shop", []int{64*Size + 1, 64*Size + 2}, 3.2)
	}
	if len(r.Movements) != 120 || r.Delivered != 900 || r.RoadPasses[64*Size+1] != 300 {
		t.Fatal("sample limit discarded actual freight demand")
	}
	// Slower than the car's .8 min/local-road tile, .3/highway tile.
	if lorryStep(Tile{Road: "road"}) <= .8 || lorryStep(Tile{Road: "highway"}) <= .3 {
		t.Fatal("lorries are not slower than cars")
	}
}
func goodsGatewayCity(t *testing.T) *World {
	t.Helper()
	w := NewWorld()
	w.Money = 200000
	for x := 21; x <= 89; x++ {
		put(t, w, x, 64, "road")
	}
	put(t, w, 18, 63, "power")
	put(t, w, 19, 63, "water")
	put(t, w, 88, 62, "cargoPort")
	put(t, w, 45, 62, "cargoAirport")
	a := Analyze(w)
	for _, i := range []int{62*Size + 88, 62*Size + 45} {
		if !a.Status[i].Active {
			t.Fatalf("gateway inactive: %+v", a.Status[i])
		}
	}
	return w
}
func TestGoodsImportsArriveAtDeclaredGateways(t *testing.T) {
	for _, tc := range []struct {
		kind           string
		tile, delay    int
		cost, capacity float64
	}{{"border", 64 * Size, 2, 6, 48}, {"cargoPort", 62*Size + 88, 3, 5, 24}, {"cargoAirport", 62*Size + 45, 1, 8, 12}} {
		t.Run(tc.kind, func(t *testing.T) {
			w := goodsGatewayCity(t)
			w.Goods = 0
			w.GoodsStocks = nil
			a := Analyze(w)
			money := w.Money
			if !OrderGoodsImport(w, a, tc.tile, 30).OK {
				t.Fatal("valid import refused")
			}
			closeNumber(t, w.Money, money-30*tc.cost)
			for month := 1; month < tc.delay; month++ {
				r := newGoodsReport(w)
				advanceCargoImports(w, a, r)
				w.Month++
				if r.Imported != 0 || w.Goods != 0 {
					t.Fatal("cargo materialized before arrival")
				}
			}
			r := newGoodsReport(w)
			advanceCargoImports(w, a, r)
			w.Month++
			expected := math.Min(30, tc.capacity)
			closeNumber(t, w.Goods, expected)
			if len(w.GoodsStocks) != 1 || w.GoodsStocks[0].Origin != tc.tile || w.GoodsStocks[0].Kind != tc.kind || len(r.RoadPasses) != 0 {
				t.Fatal("wrong imported stock origin or invented inbound road traffic")
			}
			for w.GoodsImports[0].Status != "delivered" {
				advanceCargoImports(w, a, newGoodsReport(w))
				w.Month++
			}
			closeNumber(t, w.Goods, 30)
			put(t, w, 40, 63, "shop")
			deliveries := newGoodsReport(w)
			if got := deliverGoods(w, Analyze(w), deliveries, 63*Size+40, 3, "shop", false, -1); got != 3 || len(deliveries.Movements) != 1 || deliveries.Movements[0].From != tc.tile {
				t.Fatal("import did not produce sourced gateway-to-shop delivery")
			}
			cut := 22
			if tc.kind == "cargoPort" {
				cut = 60
			} else if tc.kind == "cargoAirport" {
				cut = 43
			}
			put(t, w, cut, 64, "bulldoze")
			if got := deliverGoods(w, Analyze(w), newGoodsReport(w), 63*Size+40, 3, "shop", false, -1); got != 0 {
				t.Fatal("gateway goods teleported across road cut")
			}
			before := w.Goods
			advanceCargoImports(w, a, newGoodsReport(w))
			if w.Goods != before {
				t.Fatal("import delivered twice")
			}
			if err := ValidateWorld(w); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestGoodsImportCutSaveResumeAndPartialCancellation(t *testing.T) {
	w := NewWorld()
	a := Analyze(w)
	if !OrderGoodsImport(w, a, 64*Size, 60).OK {
		t.Fatal("border import refused")
	}
	w.Month = 1
	put(t, w, 0, 64, "bulldoze")
	r := newGoodsReport(w)
	advanceCargoImports(w, Analyze(w), r)
	if w.GoodsImports[0].Status != "waiting" || r.Imported != 0 || w.Goods != 80 {
		t.Fatal("import bypassed missing entry road")
	}
	raw, _ := json.Marshal(w)
	loaded, err := LoadWorld(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded.GoodsImports, w.GoodsImports) || !reflect.DeepEqual(loaded.GoodsStocks, w.GoodsStocks) {
		t.Fatal("save lost pending freight provenance")
	}
	w = loaded
	put(t, w, 0, 64, "road")
	r = newGoodsReport(w)
	advanceCargoImports(w, Analyze(w), r)
	if r.Imported != 48 || w.GoodsImports[0].Remaining != 12 {
		t.Fatal("border handling limit ignored")
	}
	beforeRefund := w.Money
	if !CancelGoodsImport(w, 1).OK {
		t.Fatal("partial cancellation failed")
	}
	closeNumber(t, w.Money, beforeRefund+12*6)
	if CancelGoodsImport(w, 1).OK {
		t.Fatal("duplicate refund")
	}
	w.Month++
	advanceCargoImports(w, Analyze(w), newGoodsReport(w))
	closeNumber(t, w.Goods, 128)
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
func TestGoodsCloneAndRejectInvalidProvenance(t *testing.T) {
	w := starter(t)
	Step(w)
	OrderGoodsImport(w, Analyze(w), 64*Size, 12)
	c := w.Clone()
	c.GoodsStocks[0].Amount--
	c.GoodsImports[0].Remaining--
	if w.GoodsStocks[0].Amount == c.GoodsStocks[0].Amount || w.GoodsImports[0].Remaining == c.GoodsImports[0].Remaining {
		t.Fatal("clone shares mutable inventory/orders")
	}
	for _, mutate := range []func(*World){
		func(c *World) { c.GoodsStocks[0].Amount = c.Goods + 1 },
		func(c *World) { c.GoodsStocks[0].Kind = "marina" },
		func(c *World) { c.GoodsImports[0].UnitCost = -1 },
		func(c *World) { c.GoodsImports[0].Status = "delivered" },
		func(c *World) {
			r := *c.Last.Goods
			r.Movements = []GoodsMovement{{From: 0, To: 1, Amount: 1, Purpose: "shop", Path: []int{-1}}}
			c.Last.Goods = &r
		},
	} {
		c := w.Clone()
		mutate(c)
		if err := ValidateWorld(c); err == nil {
			t.Fatal("accepted corrupt goods provenance")
		}
	}
}

func TestGoodsImportReceiptsAndOriginsSurviveServerRestart(t *testing.T) {
	dir := t.TempDir()
	e := newEngineTest(t, dir)
	defer func() {
		if e != nil {
			e.Close()
		}
	}()
	order := Command{Type: "goods_import", RequestID: "durable-goods-import", Tile: 64 * Size, Amount: 12}
	if r := doCommand(t, e, order); !r.OK {
		t.Fatal(r.Reason)
	}
	money := stateOf(t, e).World.Money
	if r := doCommand(t, e, order); !r.OK {
		t.Fatal(r.Reason)
	}
	if len(stateOf(t, e).World.GoodsImports) != 1 {
		t.Fatal("retry duplicated import")
	}
	closeNumber(t, stateOf(t, e).World.Money, money)
	doCommand(t, e, Command{Type: "step"})
	e.Close()
	e = nil
	var err error
	e, err = NewEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !doCommand(t, e, order).OK || len(stateOf(t, e).World.GoodsImports) != 1 {
		t.Fatal("restart lost idempotent receipt")
	}
	doCommand(t, e, Command{Type: "step"})
	s := stateOf(t, e)
	if s.World.Goods != 92 || s.World.GoodsImports[0].Status != "delivered" || s.World.GoodsStocks[0].Origin != 64*Size {
		t.Fatal("restart did not deliver once at original border")
	}
	e.Close()
	e = nil
	e, err = NewEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	doCommand(t, e, Command{Type: "step"})
	if stateOf(t, e).World.Goods != 92 {
		t.Fatal("delivered import repeated after restart")
	}
}

func TestGoodsGatewaysDoNotExportAnonymousOrImportedStock(t *testing.T) {
	w := goodsGatewayCity(t)
	w.Goods = 200 // Additional anonymous legacy stock alongside located border supplies.
	Step(w)
	if w.Last.Maritime.CargoExported != 0 || w.Last.Aviation.AirCargoExported != 0 {
		t.Fatal("cargo gateway exported goods without a producing factory")
	}
	for _, gateway := range []int{62*Size + 88, 62*Size + 45} {
		if !OrderGoodsImport(w, Analyze(w), gateway, 12).OK {
			t.Fatal("cargo import failed")
		}
	}
	for i := 0; i < 3; i++ {
		Step(w)
	}
	if w.Last.Maritime.CargoExported != 0 || w.Last.Aviation.AirCargoExported != 0 {
		t.Fatal("import stock automatically re-exported for arbitrage")
	}
	if len(w.Last.Goods.RoadPasses) != 0 {
		t.Fatal("empty gateways invented road traffic")
	}
}

func TestGoodsPurchasesPreferNearbyFactoryOverBorderStock(t *testing.T) {
	w := staffedFactoryCity(t)
	Step(w)
	if len(w.Last.Goods.Movements) != 1 || w.Last.Goods.Movements[0].From != 63*Size+23 {
		t.Fatal("distant border supply displaced reachable nearby production")
	}
	closeNumber(t, w.GoodsStocks[0].Amount, 80)
	if w.Last.Goods.Movements[0].Minutes > 10 {
		t.Fatal("nearest factory used a detour")
	}
}

func TestGoodsSourceChoiceUsesWeightedRoadTime(t *testing.T) {
	w := starter(t)
	put(t, w, 29, 63, "factory")
	for x := 23; x <= 25; x++ {
		put(t, w, x, 64, "busLane")
	}
	for x := 27; x <= 29; x++ {
		put(t, w, x, 64, "avenue")
	}
	a := Analyze(w)
	left, right, shop := 63*Size+23, 63*Size+29, 63*Size+26
	if !a.Status[left].Active || !a.Status[right].Active || !a.Status[shop].Active {
		t.Fatal("source-choice fixture is not supplied")
	}
	w.Goods = 12
	w.GoodsStocks = nil
	addGoodsStock(w, left, "factory", 6)
	addGoodsStock(w, right, "factory", 6)
	r := newGoodsReport(w)
	_, leftTime := r.router.path(left, shop)
	_, rightTime := r.router.path(right, shop)
	if rightTime >= leftTime {
		t.Fatal("weighted roads do not distinguish equal-distance sources")
	}
	if deliverGoods(w, a, r, shop, 3, "shop", false, -1) != 3 || r.Movements[0].From != right {
		t.Fatal("source choice ignored modeled road time")
	}
	closeNumber(t, r.Movements[0].Minutes, rightTime)
	closeNumber(t, w.Goods, 9)
	closeNumber(t, locatedGoods(w), 9)
	consumeGoods(w, 8)
	closeNumber(t, w.Goods, 1)
	closeNumber(t, locatedGoods(w), 1)
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}

func TestGoodsAirImportsUseSharedCargoRunwaySlots(t *testing.T) {
	w := goodsGatewayCity(t)
	if !OrderGoodsImport(w, Analyze(w), 62*Size+45, 12).OK {
		t.Fatal("airport import refused")
	}
	Step(w)
	if w.Last.Aviation.AirCargoImported != 12 || w.Last.Aviation.CargoArrivalFlights != 4 || w.Last.Aviation.FlightsHandled != 4 {
		t.Fatalf("airport arrivals absent from operation report: %+v", w.Last.Aviation)
	}
	if w.Last.Goods.ImportsByGateway[62*Size+45] != 12 {
		t.Fatal("gateway import ledger missing")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
	if !OrderGoodsImport(w, Analyze(w), 62*Size+88, 12).OK {
		t.Fatal("port import refused")
	}
	for i := 0; i < 3; i++ {
		Step(w)
	}
	if w.Last.Maritime.CargoImported != 12 {
		t.Fatal("sea imports absent from port report")
	}
}

func TestGoodsCargoAirportArrivalAndExportShareSixSlots(t *testing.T) {
	w := goodsGatewayCity(t)
	put(t, w, 23, 63, "factory")
	a := Analyze(w)
	if !a.Status[63*Size+23].Active {
		t.Fatal("factory supply missing")
	}
	w.Goods += 100
	addGoodsStock(w, 63*Size+23, "factory", 100)
	if !OrderGoodsImport(w, a, 62*Size+45, 12).OK {
		t.Fatal("import refused")
	}
	r := newGoodsReport(w)
	advanceCargoImports(w, a, r)
	_, avi, _ := StepMaritimeAndAviation(w, a, nil, r, newFoodReport())
	if avi.CargoArrivalFlights != 4 || avi.AirCargoExported != 6 || avi.FlightsHandled != 6 || avi.RunwaySlots != 6 {
		t.Fatalf("cargo arrival/export runway overbooking: %+v", avi)
	}
}
