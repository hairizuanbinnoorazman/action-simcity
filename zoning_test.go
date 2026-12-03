package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func zonedTown(t *testing.T) *World {
	t.Helper()
	w := NewWorld()
	w.Money = 100000
	for x := 21; x <= 65; x++ {
		put(t, w, x, 64, "road")
	}
	put(t, w, 18, 63, "power")
	put(t, w, 19, 63, "water")
	put(t, w, 21, 63, "farm")
	for x := 24; x <= 28; x++ {
		put(t, w, x, 63, "zoneResidential")
	}
	put(t, w, 32, 63, "zoneCommercial")
	put(t, w, 60, 63, "zoneIndustrial")
	return w
}
func TestZoningReservesLandThenDevelopsRCI(t *testing.T) {
	w := zonedTown(t)
	if w.Tiles[63*Size+24].Building != "" || w.Population != 0 {
		t.Fatal("painting manufactured a completed home")
	}
	a := Analyze(w)
	if a.Zones == nil || a.Zones.Counts["residential"] != 5 || a.Jobs != 8 {
		t.Fatal("zoning created immediate jobs or lost parcels")
	}
	Step(w)
	if w.Last.Zones.Started == 0 || w.Last.Zones.Completed != 0 {
		t.Fatal("construction did not start with a delay")
	}
	for _, tile := range w.Tiles {
		if tile.ZoneBuild > 0 && (tile.Building != "" || tile.Pop != 0) {
			t.Fatal("construction site already operates")
		}
	}
	Step(w)
	if w.Last.Zones.Completed != 0 {
		t.Fatal("construction skipped supported-month delay")
	}
	for m := 0; m < 12; m++ {
		Step(w)
		if err := ValidateWorld(w); err != nil {
			t.Fatal(err)
		}
	}
	for _, i := range []int{63*Size + 24, 63*Size + 32, 63*Size + 60} {
		if w.Tiles[i].Building != zoneBuildings[w.Tiles[i].Zone] || w.Tiles[i].Level != 1 {
			t.Fatalf("RCI did not develop: %+v", w.Tiles[i])
		}
	}
	if w.Population <= 0 || w.Last.GoodsProduction <= 0 || w.Last.Transport.Served <= 0 {
		t.Fatal("developed town is not running actual population/industry/employment")
	}
}
func TestZoningRejectsConflictsAndDoesNotChargeTwice(t *testing.T) {
	w := NewWorld()
	before := w.Money
	if !Build(w, 25, 63, "zoneResidential", 2).OK {
		t.Fatal("valid zone rejected")
	}
	closeNumber(t, w.Money, before-2)
	if Build(w, 25, 63, "zoneResidential", 2).OK {
		t.Fatal("duplicate painting charged")
	}
	closeNumber(t, w.Money, before-2)
	if Build(w, 25, 63, "zoneResidential", 4).OK || Build(w, 0, 64, "zoneIndustrial").OK {
		t.Fatal("invalid density or occupied road accepted")
	}
	put(t, w, 26, 63, "home")
	if Build(w, 26, 63, "zoneIndustrial").OK {
		t.Fatal("rezoning silently demolished a home")
	}
	if !Build(w, 26, 63, "zoneResidential", 2).OK || w.Tiles[63*Size+26].Level != 1 {
		t.Fatal("compatible legacy building could not adopt zoning")
	}
}
func TestZoningConstructionHoldsForCapacityAndSaveResumes(t *testing.T) {
	w := NewWorld()
	w.Money = 100000
	for x := 21; x <= 35; x++ {
		put(t, w, x, 64, "road")
	}
	put(t, w, 18, 63, "power")
	put(t, w, 19, 63, "water")
	put(t, w, 30, 63, "zoneIndustrial")
	Step(w)
	at := 63*Size + 30
	if w.Tiles[at].ZoneBuild != 2 {
		t.Fatalf("no construction approval: %+v", w.Tiles[at])
	}
	put(t, w, 25, 64, "cutPipe")
	Step(w)
	if w.Tiles[at].ZoneBuild != 2 || !strings.Contains(w.Tiles[at].ZoneHold, "Projected utilities") {
		t.Fatal("construction crossed an unsupplied utility cut")
	}
	raw, _ := json.Marshal(w)
	loaded, err := LoadWorld(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded.Tiles[at], w.Tiles[at]) {
		t.Fatal("checkpoint lost development progress/reason")
	}
	w = loaded
	put(t, w, 25, 64, "pipe")
	Step(w)
	if w.Tiles[at].ZoneBuild != 1 {
		t.Fatal("restored capacity did not resume construction")
	}
	Step(w)
	if w.Tiles[at].Building != "factory" || w.Last.Zones.Completed != 1 || w.Last.Zones.PrivateInvestment != 800 {
		t.Fatal("private construction failed to complete and account investment")
	}
}
func TestZoningUnservedParcelsStayEmpty(t *testing.T) {
	w := NewWorld()
	put(t, w, 70, 70, "zoneResidential")
	put(t, w, 71, 70, "zoneCommercial")
	put(t, w, 72, 70, "zoneIndustrial")
	for m := 0; m < 8; m++ {
		Step(w)
	}
	if w.Population != 0 || Analyze(w).Jobs != 0 {
		t.Fatal("disconnected zones created population/jobs")
	}
	for _, i := range []int{70*Size + 70, 70*Size + 71, 70*Size + 72} {
		if w.Tiles[i].ZoneBuild != 0 || w.Tiles[i].Building != "" {
			t.Fatal("unserved parcel developed")
		}
	}
}
func TestZoningAbandonmentAndRecoveryPreserveFactoryStock(t *testing.T) {
	w := zonedTown(t)
	at := 63*Size + 60
	for m := 0; m < 4; m++ {
		Step(w)
	}
	if w.Tiles[at].Building != "factory" {
		t.Fatal("factory not completed")
	}
	put(t, w, 60, 64, "bulldoze")
	stock := 0.0
	for _, s := range w.GoodsStocks {
		if s.Origin == at {
			stock += s.Amount
		}
	}
	for m := 0; m < 6; m++ {
		Step(w)
	}
	if !w.Tiles[at].Abandoned || Analyze(w).Status[at].Active {
		t.Fatal("unsupported factory stayed operational")
	}
	remaining := 0.0
	for _, s := range w.GoodsStocks {
		if s.Origin == at {
			remaining += s.Amount
		}
	}
	closeNumber(t, remaining, stock)
	power, water := UtilityDemand(w.Tiles[at])
	closeNumber(t, power, 0)
	closeNumber(t, water, 0)
	if Build(w, 60, 63, "dezone").OK {
		t.Fatal("removing zoning bypassed abandoned-building recovery")
	}
	put(t, w, 60, 64, "road")
	Step(w)
	if !w.Tiles[at].Abandoned {
		t.Fatal("abandoned building recovered without two checks")
	}
	put(t, w, 60, 64, "bulldoze")
	Step(w)
	if w.Tiles[at].ZoneAge != 0 {
		t.Fatal("interrupted recovery retained its supported-check streak")
	}
	put(t, w, 60, 64, "road")
	Step(w)
	if !w.Tiles[at].Abandoned {
		t.Fatal("interrupted recovery skipped its first new check")
	}
	Step(w)
	if w.Tiles[at].Abandoned || w.Last.Zones.Recovered != 1 {
		t.Fatal("restored factory failed to recover")
	}
}
func densityTown(t *testing.T) *World {
	t.Helper()
	w := NewWorld()
	w.Money = 1000000
	w.Food = 10000
	for x := 21; x <= 80; x++ {
		put(t, w, x, 64, "road")
	}
	for x := 18; x <= 80; x++ {
		for _, k := range []string{"cable", "pipe", "sewer"} {
			put(t, w, x, 64, k)
		}
	}
	put(t, w, 18, 63, "power")
	put(t, w, 19, 63, "power")
	put(t, w, 20, 63, "water")
	put(t, w, 21, 63, "water")
	for x := 23; x <= 27; x++ {
		put(t, w, x, 65, "home")
		w.Tiles[65*Size+x].Pop = 20
	}
	for x := 40; x <= 43; x++ {
		put(t, w, x, 63, "shop")
	}
	put(t, w, 60, 63, "factory")
	put(t, w, 29, 65, "park")
	put(t, w, 30, 65, "clinic")
	w.Population = Population(w)
	w.Month = 10
	w.Tech = true
	return w
}
func TestZoningDensityUpgradesScaleRealSystems(t *testing.T) {
	w := densityTown(t)
	factory, home := 63*Size+60, 65*Size+23
	if !Build(w, 60, 63, "zoneIndustrial", 2).OK || !Build(w, 23, 65, "zoneResidential", 2).OK {
		t.Fatal("density zoning refused")
	}
	w.Tiles[factory].ZoneAge = 6
	w.Tiles[home].ZoneAge = 6
	w.Tiles[home].Pop = 22 // At least 80% of the 26 places with park/clinic amenities.
	w.Population = Population(w)
	beforePop := w.Tiles[home].Pop
	for j := 0; j < 3; j++ {
		w.Month++
		w.Last.Zones = StepZones(w)
	}
	if w.Tiles[factory].Level != 2 || w.Tiles[home].Level != 2 {
		t.Fatalf("density did not upgrade: factory %+v; home %+v", w.Tiles[factory], w.Tiles[home])
	}
	if w.Tiles[home].Pop != beforePop {
		t.Fatal("upgrade invented or erased residents")
	}
	if BuildingJobs(w, w.Tiles[factory]) != 48 || HomeCapacity(w, Analyze(w), home) != 52 {
		t.Fatal("density did not scale jobs/housing")
	}
	power, water := UtilityDemand(w.Tiles[factory])
	closeNumber(t, power, 8)
	closeNumber(t, water, 4)
	Step(w)
	closeNumber(t, w.Last.Goods.Factories[factory].Potential, 28)
	if w.Last.GoodsProduction <= 0 || w.Last.GoodsProduction > 28 {
		t.Fatal("invalid staffed density-two output")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
func TestZoningRemovalDemolitionAndTerrainAreConsistent(t *testing.T) {
	w := zonedTown(t)
	for m := 0; m < 4; m++ {
		Step(w)
	}
	at := 63*Size + 24
	pop := w.Tiles[at].Pop
	put(t, w, 24, 63, "dezone")
	if w.Tiles[at].Building != "home" || w.Tiles[at].Pop != pop || w.Tiles[at].Zone != "" {
		t.Fatal("dezoning destroyed occupied building")
	}
	at = 63*Size + 60
	put(t, w, 60, 63, "bulldoze")
	if w.Tiles[at].Zone != "industrial" || w.Tiles[at].Level != 0 || w.Tiles[at].Building != "" {
		t.Fatal("demolition lost zoning or retained phantom density")
	}
	put(t, w, 50, 60, "zoneResidential")
	if r := ApplyTerrain(w, 50, 60, 0, "trees", 0); !r.OK {
		t.Fatal(r.Reason)
	}
	if w.Tiles[60*Size+50].Zone != "" {
		t.Fatal("landscaping left invalid zoning")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
func TestZoningRejectsCorruptDevelopment(t *testing.T) {
	w := zonedTown(t)
	Step(w)
	for _, mutate := range []func(*World){func(c *World) { c.Tiles[63*Size+24].Density = 4 }, func(c *World) { c.Tiles[63*Size+24].Zone = "office" }, func(c *World) { c.Tiles[63*Size+24].ZoneTarget = 3 }, func(c *World) { c.Tiles[63*Size+24].Level = 2 }, func(c *World) { c.ZoneCursor = Count }} {
		c := w.Clone()
		mutate(c)
		if err := ValidateWorld(c); err == nil {
			t.Fatal("accepted invalid zoning/development state")
		}
	}
}

func TestZoningDensityThreeRequiresRealEducationAndResearch(t *testing.T) {
	w := densityTown(t)
	factory := 63*Size + 60
	if !Build(w, 60, 63, "zoneIndustrial", 3).OK {
		t.Fatal("high-density zoning refused")
	}
	w.Tiles[factory].Level = 2
	w.Tiles[factory].ZoneAge = 6
	for x := 44; x <= 49; x++ {
		put(t, w, x, 63, "shop")
	}
	w.Month++
	w.Last.Zones = StepZones(w)
	if w.Tiles[factory].ZoneBuild != 0 || !strings.Contains(w.Tiles[factory].ZoneHold, "200") {
		t.Fatal("density 3 skipped population gate")
	}
	for x := 23; x <= 27; x++ {
		w.Tiles[65*Size+x].Level = 2
		w.Tiles[65*Size+x].Pop = 40
	}
	w.Population = Population(w)
	w.Tech = false
	put(t, w, 31, 65, "school")
	Step(w)
	if w.Tiles[factory].ZoneBuild != 0 || !strings.Contains(w.Tiles[factory].ZoneHold, "research") {
		t.Fatal("density 3 skipped research")
	}
	w.Tech = true
	w.CivicBudget["school"] = 0
	w.Month++
	w.Last.Zones = StepZones(w)
	if w.Tiles[factory].ZoneBuild != 0 || !strings.Contains(w.Tiles[factory].ZoneHold, "school") {
		t.Fatal("unfunded school unlocked dense development")
	}
	w.CivicBudget["school"] = 100
	Step(w)
	if w.Tiles[factory].ZoneBuild != 2 {
		t.Fatalf("staffed school/research did not unlock construction: %+v; civics %+v", w.Tiles[factory], w.Last.Civic.Facilities)
	}
	Step(w)
	Step(w)
	if w.Tiles[factory].Level != 3 {
		t.Fatal("density 3 construction did not finish")
	}
	if BuildingJobs(w, w.Tiles[factory]) != 72 {
		t.Fatal("density 3 jobs wrong")
	}
	Step(w)
	closeNumber(t, w.Last.Goods.Factories[factory].Potential, 42)
	if w.Last.GoodsProduction <= 0 || w.Last.GoodsProduction > 42 {
		t.Fatal("invalid staffed density-three output")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}

func TestZoningCommandsAndConstructionSurviveRestart(t *testing.T) {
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
	placements = append(placements, Placement{18, 63, "power"}, Placement{19, 63, "water"})
	if r := doCommand(t, e, Command{Type: "build", Placements: placements}); !r.OK {
		t.Fatal(r.Reason)
	}
	paint := Command{Type: "build", RequestID: "zoning-retry", Density: 1, Placements: []Placement{{30, 63, "zoneIndustrial"}}}
	if r := doCommand(t, e, paint); !r.OK {
		t.Fatal(r.Reason)
	}
	money := stateOf(t, e).World.Money
	if !doCommand(t, e, paint).OK {
		t.Fatal("idempotent paint failed")
	}
	closeNumber(t, stateOf(t, e).World.Money, money)
	doCommand(t, e, Command{Type: "step"})
	at := 63*Size + 30
	if stateOf(t, e).World.Tiles[at].ZoneBuild != 2 {
		t.Fatal("server did not start construction")
	}
	e.Close()
	e = nil
	var err error
	e, err = NewEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !doCommand(t, e, paint).OK {
		t.Fatal("restart lost paint receipt")
	}
	doCommand(t, e, Command{Type: "step"})
	doCommand(t, e, Command{Type: "step"})
	w := stateOf(t, e).World
	if w.Tiles[at].Building != "factory" || w.Last.GoodsProduction != 0 || w.Last.Zones.Completed != 1 {
		t.Fatal("restart duplicated or lost private construction")
	}
	doCommand(t, e, Command{Type: "step"})
	closeNumber(t, stateOf(t, e).World.Last.GoodsProduction, 0)
	closeNumber(t, stateOf(t, e).World.Last.Goods.Factories[at].Staffing.Staff, 0)
}

func TestZoningProjectionProtectsExistingUtilityCustomers(t *testing.T) {
	w := zonedTown(t)
	put(t, w, 60, 63, "factory")
	put(t, w, 32, 63, "shop")
	for x := 24; x <= 31; x++ {
		put(t, w, x, 65, "home")
		w.Tiles[65*Size+x].Pop = 20
	}
	w.Population = Population(w)
	a := Analyze(w)
	for i, st := range a.Status {
		if !st.Active {
			t.Fatalf("pre-existing customer %d was already unsupplied: %s", i, st.Reason)
		}
	}
	_, _, reason, _ := zoneProjection(w, a, 63*Size+24, 1)
	if !strings.Contains(reason, "interrupt operational building") {
		t.Fatalf("approval stole existing service: %s", reason)
	}
	if w.Tiles[63*Size+24].Building != "" {
		t.Fatal("projection mutated authoritative parcel")
	}
}
func TestZoningEmptyResidentialSitesRespectPollution(t *testing.T) {
	w := NewWorld()
	w.Money = 100000
	for x := 21; x <= 40; x++ {
		put(t, w, x, 64, "road")
	}
	put(t, w, 18, 63, "power")
	put(t, w, 19, 63, "water")
	put(t, w, 20, 63, "farm")
	for x := 30; x <= 33; x++ {
		put(t, w, x, 63, "factory")
	}
	put(t, w, 31, 65, "zoneResidential")
	a := Analyze(w)
	if a.Zones.Parcels[0].LandValue >= 25 {
		t.Fatal("industrial pollution was omitted at an empty zoned site")
	}
	Step(w)
	if w.Tiles[65*Size+31].ZoneBuild != 0 || !strings.Contains(strings.ToLower(w.Tiles[65*Size+31].ZoneHold), "pollution") {
		t.Fatal("polluted empty parcel began housing construction")
	}
}

func TestZoningBatchFeedbackDescribesPermissionsAndFrontage(t *testing.T) {
	e := newEngineTest(t, t.TempDir())
	defer e.Close()
	r := doCommand(t, e, Command{Type: "build", Placements: []Placement{{20, 63, "zoneResidential"}, {30, 70, "zoneResidential"}, {0, 64, "zoneResidential"}}})
	if !r.OK || !strings.Contains(r.Reason, "Zoned 2 tiles") || !strings.Contains(r.Reason, "1 skipped") || !strings.Contains(r.Reason, "no local road frontage") {
		t.Fatalf("misleading zoning feedback: %s", r.Reason)
	}
	closeNumber(t, stateOf(t, e).World.Money, 49996)
	if stateOf(t, e).World.Tiles[63*Size+20].Building != "" {
		t.Fatal("batch zoning created a building")
	}
}

func TestZoningLimitedChecksRotatePastBlockedParcels(t *testing.T) {
	w := NewWorld()
	w.Money = 100000
	for x := 21; x <= 40; x++ {
		put(t, w, x, 64, "road")
		put(t, w, x, 63, "zoneIndustrial")
	}
	Step(w)
	checked := 0
	for x := 21; x <= 40; x++ {
		if w.Tiles[63*Size+x].ZoneChecked > 0 {
			checked++
		}
	}
	if checked >= 20 || checked == 0 {
		t.Fatal("monthly projected-check budget was not exercised")
	}
	firstCursor := w.ZoneCursor
	Step(w)
	if w.ZoneCursor == firstCursor {
		t.Fatal("blocked front parcels starved the remaining approval queue")
	}
	for x := 21; x <= 40; x++ {
		if w.Tiles[63*Size+x].ZoneChecked == 0 {
			t.Fatal("rotating checks never visited later blocked parcel")
		}
	}
}
