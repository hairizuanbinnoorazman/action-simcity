package main

import "testing"

func TestFactoryLoadFollowsOutputAndKeepsMonthlyTiming(t *testing.T) {
	w := staffedFactoryCity(t)
	factory := 63*Size + 23
	put(t, w, 26, 63, "bulldoze")
	w.Goods = 0
	w.GoodsStocks = nil
	a := Analyze(w)
	closeNumber(t, a.Status[factory].PowerDemand, 4)
	closeNumber(t, a.Status[factory].WaterDemand, 2)
	closeNumber(t, a.Pollution.Report.Carbon.Sources["Industry"], 20)
	w.Goods = 59
	w.GoodsStocks = []GoodsStock{{factory, "factory", 59}}
	a = Analyze(w)
	closeNumber(t, a.Factories[factory].Next, 1)
	closeNumber(t, a.Status[factory].PowerDemand, 1.3)
	closeNumber(t, a.Status[factory].WaterDemand, .65)
	closeNumber(t, a.Pollution.Report.Carbon.Sources["Industry"], 3.8)
	expectedDemand := a.Utilities.Report.Power.Demand
	Step(w)
	closeNumber(t, w.Last.GoodsProduction, 1)
	closeNumber(t, w.Last.Utilities.Power.Demand, expectedDemand)
	closeNumber(t, w.Last.Pollution.Carbon.Sources["Industry"], 3.8)
	a = Analyze(w)
	closeNumber(t, a.Factories[factory].Next, 0)
	closeNumber(t, a.Status[factory].PowerDemand, 1)
	closeNumber(t, a.Status[factory].WaterDemand, .5)
	closeNumber(t, a.Status[factory].SewageDemand, .4)
	closeNumber(t, a.Pollution.Report.Carbon.Sources["Industry"], 2)
	// Past contamination remains even when current process emissions fall.
	w.Tiles[factory].SoilPollution = 40
	Step(w)
	closeNumber(t, w.Last.GoodsProduction, 0)
	closeNumber(t, w.Last.Pollution.Carbon.Sources["Industry"], 2)
	if w.Tiles[factory].SoilPollution <= 0 {
		t.Fatal("standby erased soil contamination")
	}
	put(t, w, 26, 63, "shop")
	Step(w)
	closeNumber(t, w.Last.GoodsProduction, 0)
	closeNumber(t, w.Last.Pollution.Carbon.Sources["Industry"], 2)
	a = Analyze(w)
	closeNumber(t, a.Factories[factory].Next, 3)
	closeNumber(t, a.Status[factory].PowerDemand, 1.9)
	closeNumber(t, a.Status[factory].WaterDemand, .95)
	closeNumber(t, a.Pollution.Report.Carbon.Sources["Industry"], 7.4)
	Step(w)
	closeNumber(t, w.Last.GoodsProduction, 3)
	closeNumber(t, w.Last.Pollution.Carbon.Sources["Industry"], 7.4)
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
func TestFactoryLoadOutageAndAbandonmentNeverEmitOrProduce(t *testing.T) {
	w := starter(t)
	factory := 63*Size + 23
	w.Goods = 57
	w.GoodsStocks = []GoodsStock{{factory, "factory", 57}}
	put(t, w, 20, 63, "bulldoze")
	a := Analyze(w)
	if a.Status[factory].Active {
		t.Fatal("unpowered factory remained active")
	}
	closeNumber(t, a.Factories[factory].Next, 0)
	closeNumber(t, a.Pollution.Report.Carbon.Sources["Industry"], 0)
	put(t, w, 20, 63, "power")
	a = Analyze(w)
	closeNumber(t, a.Factories[factory].Next, 3)
	closeNumber(t, a.Status[factory].PowerDemand, 1.9)
	w.Tiles[factory].Abandoned = true
	a = Analyze(w)
	closeNumber(t, a.Status[factory].PowerDemand, 0)
	closeNumber(t, a.Status[factory].WaterDemand, 0)
	closeNumber(t, a.Factories[factory].UtilityFactor, 0)
	closeNumber(t, a.Pollution.Report.Carbon.Sources["Industry"], 0)
}
