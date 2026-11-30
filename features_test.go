package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func TestBusesBRTAndFeederTransfer(t *testing.T) {
	w := NewWorld()
	// West residential district (x=20..36) connected by bus to rail station at x=36,
	// which connects via rail to East industrial district (x=54..64).
	for x := 21; x <= 36; x++ {
		put(t, w, x, 64, "road")
	}
	for x := 54; x <= 64; x++ {
		put(t, w, x, 64, "road")
	}
	// Utilities & housing on far west (3 homes = 30 workers > 14 local bus jobs, forcing bus+rail commute!)
	put(t, w, 20, 63, "power")
	put(t, w, 21, 63, "water")
	for _, hx := range []int{22, 23, 24} {
		put(t, w, hx, 63, "home")
		w.Tiles[hx+63*Size].Pop = 20
	}
	for x := 20; x <= 36; x++ {
		put(t, w, x, 64, "cable")
		put(t, w, x, 64, "pipe")
		put(t, w, x, 64, "sewer")
	}

	// Utilities & jobs on far east
	put(t, w, 55, 63, "power")
	put(t, w, 56, 63, "water")
	put(t, w, 57, 63, "factory")
	put(t, w, 58, 63, "farm")
	for x := 54; x <= 60; x++ {
		put(t, w, x, 64, "cable")
		put(t, w, x, 64, "pipe")
		put(t, w, x, 64, "sewer")
	}

	// Rail linking west x=36 to east x=54
	for x := 36; x <= 54; x++ {
		put(t, w, x, 66, "rail")
	}
	put(t, w, 36, 65, "stationRail")
	put(t, w, 54, 65, "stationRail")

	// Bus stops WITHOUT depot -> must NOT activate!
	put(t, w, 23, 65, "busStop")
	put(t, w, 35, 65, "busStop")
	a := Analyze(w)
	if a.Status[23+65*Size].Active {
		t.Fatal("bus stop activated without bus depot")
	}
	for _, l := range a.Lines {
		if l.Mode == "bus" || l.Mode == "brt" {
			t.Fatal("bus line formed without depot")
		}
	}

	// Add bus depot -> activates bus line!
	put(t, w, 24, 65, "busDepot")
	a = Analyze(w)
	var busLine *Line
	for i := range a.Lines {
		if a.Lines[i].Mode == "bus" {
			busLine = &a.Lines[i]
		}
	}
	if busLine == nil {
		t.Fatal("bus line did not activate with depot and two stops")
	}
	mixedMinutes := busLine.RoundTripMinutes
	mixedRel := busLine.Reliability

	// Verify feeder bus + rail transfer works!
	ConfigureLine(w, busLine.ID, 4, 0)
	r, _ := PlanTransport(w, Analyze(w), false)
	if r.Transit < 10 {
		t.Fatalf("expected transit commuters via bus+rail feeder, got %d", r.Transit)
	}
	hasTransfer := false
	for _, j := range r.Journeys {
		if len(j.Lines) >= 2 {
			hasTransfer = true
		}
	}
	if !hasTransfer {
		t.Fatal("expected multi-line bus-to-rail feeder transfer journey")
	}

	// Upgrade corridor to busLane -> becomes BRT with faster round trip & higher reliability!
	for x := 23; x <= 35; x++ {
		put(t, w, x, 64, "busLane")
	}
	a = Analyze(w)
	var brtLine *Line
	for i := range a.Lines {
		if a.Lines[i].Mode == "brt" {
			brtLine = &a.Lines[i]
		}
	}
	if brtLine == nil {
		t.Fatal("upgrading corridor to busLane did not promote service to BRT")
	}
	if brtLine.RoundTripMinutes >= mixedMinutes || brtLine.Reliability <= mixedRel {
		t.Fatalf("BRT should be faster and more reliable than mixed bus: brt(%.2f, %.1f) vs bus(%.2f, %.1f)", brtLine.RoundTripMinutes, brtLine.Reliability, mixedMinutes, mixedRel)
	}

	// Suspending bus feeder removes transit access for that feeder leg
	ConfigureLine(w, brtLine.ID, 0, 0)
	a = Analyze(w)
	for _, l := range a.Lines {
		if l.ID == brtLine.ID && l.Capacity != 0 {
			t.Fatal("suspended BRT still has capacity")
		}
	}
}

func TestPollutionMetersHotspotsPersistenceAndSeparation(t *testing.T) {
	w := starter(t)
	// Add clean distant neighborhood so citywide average stays lower than industrial hotspot
	for x := 41; x <= 55; x++ {
		put(t, w, x, 64, "road")
	}
	put(t, w, 50, 63, "home")
	put(t, w, 51, 63, "home")
	put(t, w, 52, 63, "home")
	w.Tiles[24+63*Size].Pop = 20
	w.Tiles[50+63*Size].Pop = 20
	w.Tiles[51+63*Size].Pop = 20
	w.Tiles[52+63*Size].Pop = 20

	// Add extra factories right beside home (24,63)
	put(t, w, 23, 65, "factory")
	put(t, w, 24, 65, "factory")

	for n := 0; n < 3; n++ {
		Step(w)
	}
	p := w.Last.Pollution
	if p == nil {
		t.Fatal("pollution report missing")
	}
	if p.Air.WorstHotspot <= p.Air.CityAverage {
		t.Fatalf("hotspot (%.1f) should exceed citywide average (%.1f)", p.Air.WorstHotspot, p.Air.CityAverage)
	}
	if p.Carbon.MonthlyEmissions <= 0 {
		t.Fatal("carbon emissions missing")
	}
	soilBefore := w.Tiles[23+65*Size].SoilPollution
	if soilBefore <= 0 {
		t.Fatal("persistent soil contamination did not accumulate")
	}

	// Remove polluting factories: ongoing emissions drop immediately, persistent soil recovers gradually!
	put(t, w, 23, 65, "bulldoze")
	put(t, w, 24, 65, "bulldoze")
	put(t, w, 23, 63, "bulldoze")
	Step(w)
	if w.Last.Pollution.Air.Sources["Industry"] != 0 {
		t.Fatal("removed factories still emitting air pollution")
	}
	soilAfter1 := w.Tiles[23+65*Size].SoilPollution
	if soilAfter1 <= 0 || soilAfter1 >= soilBefore {
		t.Fatalf("persistent soil contamination should recover gradually: before=%.2f after=%.2f", soilBefore, soilAfter1)
	}

	// Clean solar power does NOT reduce concert hall noise!
	// Place 2x2 concert at (44,62) so bottom edge (y=63) fronts onto road y=64!
	for x := 20; x <= 48; x++ {
		put(t, w, x, 64, "cable")
		put(t, w, x, 64, "pipe")
		put(t, w, x, 64, "sewer")
	}
	put(t, w, 44, 62, "concert")
	put(t, w, 46, 63, "solar")
	put(t, w, 47, 63, "solar")
	put(t, w, 48, 63, "solar")
	put(t, w, 20, 63, "bulldoze") // remove fossil power plant
	put(t, w, 20, 63, "solar")
	a := Analyze(w)
	concertNoise := a.Pollution.Tiles[44+62*Size].Noise
	if concertNoise < 25 {
		t.Fatalf("clean energy should not eliminate concert noise, got %.1f (status=%+v)", concertNoise, a.Status[44+62*Size])
	}
}

func TestLaborReconciliationResentmentAndUnrestEscalation(t *testing.T) {
	w := NewWorld()
	for x := 21; x <= 34; x++ {
		put(t, w, x, 64, "road")
		put(t, w, x, 64, "cable")
		put(t, w, x, 64, "pipe")
		put(t, w, x, 64, "sewer")
	}
	put(t, w, 20, 63, "power")
	put(t, w, 21, 63, "water")
	put(t, w, 22, 63, "farm")
	put(t, w, 23, 63, "farm")
	// Many homes with residents, very few jobs -> high unemployment!
	for x := 24; x <= 32; x++ {
		put(t, w, x, 63, "home")
		w.Tiles[x+63*Size].Pop = 20
	}
	w.Tax = 17 // elevated tax adds grievance while residents are still in town

	for n := 0; n < 6; n++ {
		Step(w)
		l := w.Last.Labor
		if l == nil {
			t.Fatal("labor report missing")
		}
		// Strictly reconcile exclusive population categories!
		if l.LaborForce+l.NotInLaborForce != l.WorkingAge {
			t.Fatalf("working age mismatch: %d+%d != %d", l.LaborForce, l.NotInLaborForce, l.WorkingAge)
		}
		if l.WorkingAge+l.Students+l.Retired != l.TotalPopulation {
			t.Fatalf("population categories mismatch: %d+%d+%d != %d", l.WorkingAge, l.Students, l.Retired, l.TotalPopulation)
		}
		if l.Employed+l.UnemployedSeeking != l.LaborForce {
			t.Fatalf("labor force mismatch: %d+%d != %d", l.Employed, l.UnemployedSeeking, l.LaborForce)
		}
		secSum := 0
		for _, s := range l.Sectors {
			secSum += s.Employed
		}
		if secSum != l.Employed {
			t.Fatalf("sector employed sum %d != total employed %d", secSum, l.Employed)
		}
	}
	if w.Resentment < 45 || w.UnrestStage == "calm" {
		t.Fatalf("sustained unemployment + high taxes should escalate unrest: resentment=%.1f stage=%s", w.Resentment, w.UnrestStage)
	}
	foundUnemp := false
	for _, g := range w.Last.Labor.Grievances {
		if g.Cause == "Unemployment" {
			foundUnemp = true
		}
	}
	if !foundUnemp {
		t.Fatal("expected attributable Unemployment grievance")
	}

	// Fix root causes: lower tax, add jobs & relief -> resentment drops!
	w.Tax = 10
	put(t, w, 24, 65, "factory")
	put(t, w, 25, 65, "factory")
	put(t, w, 26, 65, "factory")
	put(t, w, 27, 65, "factory")
	w.PolicyPrograms["relief"] = 200
	w.PolicyPrograms["training"] = 150
	beforeResent := w.Resentment
	for n := 0; n < 6; n++ {
		Step(w)
	}
	if w.Resentment >= beforeResent {
		t.Fatalf("fixing root causes should lower resentment: before=%.1f after=%.1f", beforeResent, w.Resentment)
	}
}

func TestTourismVenuesEventsAndMallCompetition(t *testing.T) {
	w := starter(t)
	w.Money = 100000
	for x := 20; x <= 42; x++ {
		put(t, w, x, 64, "cable")
		put(t, w, x, 64, "pipe")
		put(t, w, x, 64, "sewer")
	}
	put(t, w, 28, 63, "power")
	put(t, w, 29, 63, "water")
	put(t, w, 30, 63, "hotel")
	put(t, w, 32, 62, "expo")     // 2x2: (32,62),(33,62),(32,63),(33,63)
	put(t, w, 35, 62, "concert")  // 2x2
	put(t, w, 38, 62, "mall")     // 2x2
	put(t, w, 32, 65, "landmark") // 2x2

	a := Analyze(w)
	if !a.Status[32+62*Size].Active {
		t.Fatalf("2x2 expo should be active via perimeter road/utility access: %s", a.Status[32+62*Size].Reason)
	}

	// Schedule expo and concert events
	if r := ScheduleEvent(w, a, 32+62*Size); !r.OK {
		t.Fatalf("schedule expo failed: %s", r.Reason)
	}
	if r := ScheduleEvent(w, a, 35+62*Size); !r.OK {
		t.Fatalf("schedule concert failed: %s", r.Reason)
	}
	popBefore := w.Population
	Step(w)
	tr := w.Last.Tourism
	if tr == nil || tr.Tourists <= 0 || tr.EventAttendees <= 0 || tr.DepartureSurge <= 0 {
		t.Fatalf("expected tourists and event surge, got %+v", tr)
	}
	if tr.OvernightGuests <= 0 || tr.OvernightGuests > tr.HotelCapacity {
		t.Fatalf("hotel occupancy out of range: %d / %d", tr.OvernightGuests, tr.HotelCapacity)
	}
	if tr.MallGoodsSold <= 0 || tr.MallRedirectedShops <= 0 {
		t.Fatalf("expected mall goods sales and shop competition, got sold=%.1f redir=%.1f", tr.MallGoodsSold, tr.MallRedirectedShops)
	}
	// Tourists must not be double-counted as residents!
	if w.Population > popBefore+20 {
		t.Fatalf("tourists appear to have inflated resident population: before=%d after=%d tourists=%d", popBefore, w.Population, tr.Tourists)
	}

	// Bulldozing extension cell of 2x2 landmark removes entire 2x2 footprint cleanly
	put(t, w, 33, 66, "bulldoze")
	if w.Tiles[32+65*Size].Building != "" || w.Tiles[33+66*Size].PartOf != 0 {
		t.Fatal("bulldozing 2x2 extension cell did not clear full footprint")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatalf("world invalid after 2x2 bulldoze: %v", err)
	}
}

func TestLandscapingSlopesCanalsAndPersistence(t *testing.T) {
	w := NewWorld()
	// Raise a hill twice at (10,10) -> height 2, adjacent (11,10) at height 0 (slope = 2!)
	if r := ApplyTerrain(w, 10, 10, 0, "raise", 0); !r.OK {
		t.Fatal(r.Reason)
	}
	if r := ApplyTerrain(w, 10, 10, 0, "raise", 0); !r.OK {
		t.Fatal(r.Reason)
	}
	if w.Tiles[10+10*Size].Elevation != 2 {
		t.Fatalf("expected elevation 2, got %d", w.Tiles[10+10*Size].Elevation)
	}
	// Building or rail on steep slope > 1 must be rejected!
	if r := Build(w, 10, 10, "home"); r.OK {
		t.Fatal("building accepted on steep cliff")
	}
	if r := Build(w, 10, 10, "rail"); r.OK {
		t.Fatal("rail accepted on steep cliff > 1")
	}
	if r := Build(w, 11, 10, "road"); r.OK {
		t.Fatal("road accepted adjacent to steep cliff > 1")
	}

	// Flatten to 0 -> now usable!
	prev := PreviewTerrain(w, 10, 10, 0, "flatten", 0)
	if !prev.OK || prev.CutVolume != 2 || prev.Cost <= 0 {
		t.Fatalf("unexpected flatten preview: %+v", prev)
	}
	if r := ApplyTerrain(w, 10, 10, 0, "flatten", 0); !r.OK {
		t.Fatal(r.Reason)
	}
	put(t, w, 10, 10, "rail")
	put(t, w, 11, 10, "rail")

	// Inland canal tool creates decorative pond (NOT navigable river water!)
	if r := ApplyTerrain(w, 15, 15, 0, "canal", 0); !r.OK {
		t.Fatal(r.Reason)
	}
	if w.Tiles[15+15*Size].Terrain != "land" || w.Tiles[15+15*Size].Surface != "pond" {
		t.Fatal("inland canal should create decorative pond, not free navigable water")
	}

	// Trees & plaza persist through JSON save/load
	put(t, w, 16, 15, "trees")
	put(t, w, 17, 15, "plaza")
	raw, _ := json.Marshal(w)
	loaded, err := LoadWorld(raw)
	if err != nil {
		t.Fatalf("landscaped world failed save/load: %v", err)
	}
	if loaded.Tiles[16+15*Size].Surface != "trees" || loaded.Tiles[17+15*Size].Surface != "plaza" || loaded.Tiles[15+15*Size].Surface != "pond" {
		t.Fatal("landscaping surfaces lost on reload")
	}
}

func TestMaritimeAviationAndReusableSpaceSector(t *testing.T) {
	w := NewWorld()
	w.Money = 200000
	w.Goods = 200
	// Build a road out to the river (river is around x=94..102 at y=64)
	riverLeft := -1
	riverRight := -1
	for x := 21; x <= 115; x++ {
		if w.Tiles[64*Size+x].Terrain == "water" {
			if riverLeft < 0 {
				riverLeft = x
			}
			riverRight = x
		}
		put(t, w, x, 64, "road")
		put(t, w, x, 64, "cable")
		put(t, w, x, 64, "pipe")
		put(t, w, x, 64, "sewer")
	}
	put(t, w, 20, 63, "power")
	put(t, w, 21, 63, "power")
	put(t, w, 22, 63, "power")
	put(t, w, 23, 63, "water")
	put(t, w, 24, 63, "water")
	put(t, w, 25, 63, "sewage")
	put(t, w, 26, 63, "farm")
	put(t, w, 27, 63, "factory")
	put(t, w, 28, 63, "factory")
	put(t, w, 29, 63, "school")
	for x := 30; x <= 36; x++ {
		put(t, w, x, 63, "home")
		w.Tiles[x+63*Size].Pop = 20
	}

	// Place Ferry terminals on opposite river banks + Marina + 2x2 Cargo port on dry land adjacent to river!
	put(t, w, riverLeft-1, 63, "ferryTerminal")
	put(t, w, riverRight+1, 63, "ferryTerminal")
	// Find dry bank tile adjacent to water at y=65 (left) and dry 2x2 at y=65..66 (right)
	leftBank65 := riverLeft - 1
	for w.Tiles[65*Size+leftBank65].Terrain == "water" {
		leftBank65--
	}
	for w.Tiles[65*Size+leftBank65+1].Terrain != "water" {
		leftBank65++
	}
	put(t, w, leftBank65, 65, "marina")
	rightBank65 := riverRight + 1
	for w.Tiles[65*Size+rightBank65].Terrain == "water" || w.Tiles[66*Size+rightBank65].Terrain == "water" {
		rightBank65++
	}
	put(t, w, rightBank65, 65, "cargoPort")

	// Place Passenger airport, Cargo airfield, Private jet terminal
	put(t, w, 40, 62, "airport")
	put(t, w, 44, 62, "cargoAirport")
	put(t, w, 48, 63, "privateJet")
	put(t, w, 50, 62, "landmark")

	// Place Space R&D Campus, Launch Complex, Recovery Pad
	put(t, w, 54, 62, "spaceCampus")
	put(t, w, 58, 62, "launchComplex")
	put(t, w, 62, 62, "recoveryPad")

	a := Analyze(w)
	hasFerry := false
	for _, l := range a.Lines {
		if l.Mode == "ferry" {
			hasFerry = true
		}
	}
	if !hasFerry {
		t.Fatal("ferry line did not activate across navigable river")
	}
	if !a.Space.HasCampus || !a.Space.HasLaunchComplex || !a.Space.HasRecoveryPad {
		t.Fatalf("space facilities not active: %+v", a.Space)
	}

	// Cannot build rocket before researching & adopting!
	if r := SpaceCommand(w, a, "build_vehicle", 0); r.OK {
		t.Fatal("built rocket before adopting launch stage")
	}

	// Fund Space R&D heavily with educated workforce to progress through expendable -> reusable launch!
	if r := SpaceCommand(w, a, "budget", 1000); !r.OK {
		t.Fatal(r.Reason)
	}
	for n := 0; n < 45; n++ {
		w.Money = math.Max(w.Money, 100000)
		w.Goods = math.Max(w.Goods, 200)
		a = Step(w)
		if w.Space != nil && w.Space.UnlockedStage > w.Space.AdoptedStage {
			if r := SpaceCommand(w, a, "adopt", 0); !r.OK {
				t.Fatalf("adopt stage %d failed: %s", w.Space.AdoptedStage+1, r.Reason)
			}
		}
	}
	if w.Space.AdoptedStage < 3 {
		t.Fatalf("expected space progression to reusable stage >= 3, got %d", w.Space.AdoptedStage)
	}
	// Build a reusable rocket, accept an open contract, and launch!
	a = Analyze(w)
	if r := SpaceCommand(w, a, "build_vehicle", 0); !r.OK {
		t.Fatalf("build vehicle failed: %s", r.Reason)
	}
	var openID int
	for _, c := range w.Space.Contracts {
		if c.Status == "open" {
			openID = c.ID
			break
		}
	}
	if openID == 0 {
		t.Fatal("no open space contracts generated")
	}
	if r := SpaceCommand(w, a, "accept_contract", openID); !r.OK {
		t.Fatalf("accept contract failed: %s", r.Reason)
	}
	if r := SpaceCommand(w, a, "launch", openID); !r.OK {
		t.Fatalf("space launch failed: %s", r.Reason)
	}
	if w.Space.LaunchesTotal != 1 {
		t.Fatal("launch not recorded")
	}

	// Check maritime & aviation reports generated and save/load round-trip passes!
	Step(w)
	if w.Last.Maritime == nil || w.Last.Maritime.FerryLines < 1 || w.Last.Maritime.CargoPorts < 1 {
		t.Fatalf("maritime report incomplete: %+v", w.Last.Maritime)
	}
	if w.Last.Aviation == nil || w.Last.Aviation.PassengerAirports < 1 || w.Last.Aviation.FlightsHandled < 1 {
		t.Fatalf("aviation report incomplete: %+v", w.Last.Aviation)
	}
	raw, _ := json.Marshal(w)
	if _, err := LoadWorld(raw); err != nil {
		t.Fatalf("full-featured city failed save/load validation: %v", err)
	}
}

func TestSubagentRegressionFixes(t *testing.T) {
	// 1. Same-road-network Bus/BRT ridership (NO bus-stop wormhole!)
	w := NewWorld()
	for x := 18; x <= 60; x++ {
		if x >= 21 {
			put(t, w, x, 64, "busLane")
		} else {
			put(t, w, x, 64, "busLane")
		}
		put(t, w, x, 64, "cable")
		put(t, w, x, 64, "pipe")
		put(t, w, x, 64, "sewer")
	}
	put(t, w, 18, 63, "power")
	put(t, w, 19, 63, "water")
	put(t, w, 20, 63, "farm")
	put(t, w, 21, 63, "factory")
	put(t, w, 22, 63, "factory")
	put(t, w, 23, 63, "factory")
	put(t, w, 24, 63, "busDepot")
	put(t, w, 21, 65, "busStop")
	put(t, w, 56, 63, "busStop")
	for x := 54; x <= 58; x++ {
		put(t, w, x, 65, "home")
		w.Tiles[x+65*Size].Pop = 20
	}
	a := Analyze(w)
	if len(a.Lines) != 1 || a.Lines[0].Mode != "brt" || a.Lines[0].ID != fmt.Sprintf("bus:%d", 56+63*Size) {
		t.Fatalf("expected 1 BRT line with stable bus: ID, got %+v", a.Lines)
	}
	ConfigureLine(w, a.Lines[0].ID, 4, 1)
	tr, _ := PlanTransport(w, Analyze(w), false)
	if tr.Transit < 30 || tr.Fares <= 0 {
		t.Fatalf("same-road suburban workers must actually ride BRT instead of teleporting via busStop: transit=%d walk=%d car=%d fares=%.1f", tr.Transit, tr.Walk, tr.Car, tr.Fares)
	}

	// 2. Overlapping 2x2 buildings rejected by ValidateWorld
	bad := NewWorld()
	bad.Tiles[9*Size+11].Building = "expo"
	bad.Tiles[9*Size+12].PartOf = 9*Size + 11 + 1
	bad.Tiles[10*Size+11].PartOf = 10*Size + 10 + 1
	bad.Tiles[10*Size+12].PartOf = 9*Size + 11 + 1
	bad.Tiles[10*Size+10].Building = "mall"
	bad.Tiles[11*Size+10].PartOf = 10*Size + 10 + 1
	bad.Tiles[11*Size+11].PartOf = 10*Size + 10 + 1
	if err := ValidateWorld(bad); err == nil {
		t.Fatal("overlapping 2x2 buildings passed ValidateWorld")
	}

	// 3. Dry-land terrain excavation cuts underground utilities & preview matches apply
	tw := NewWorld()
	put(t, tw, 12, 12, "raise")
	put(t, tw, 12, 12, "cable")
	prev := PreviewTerrain(tw, 12, 12, 0, "lower", 0)
	if !prev.OK || prev.UtilityConflicts != 1 {
		t.Fatalf("expected utility conflict warning on dry-land cut, got %+v", prev)
	}
	if r := ApplyTerrain(tw, 12, 12, 0, "lower", 0); !r.OK {
		t.Fatal(r.Reason)
	}
	if UtilityLevel(tw.Tiles[12*Size+12], "cable") != 0 {
		t.Fatal("dry-land excavation did not cut underground cable")
	}

	// 4. Ferry terminal rejected upfront next to inland decorative pond
	ApplyTerrain(tw, 15, 15, 0, "canal", 0)
	moneyBefore := tw.Money
	if r := Build(tw, 16, 15, "ferryTerminal"); r.OK || tw.Money != moneyBefore {
		t.Fatalf("ferryTerminal should be rejected upfront beside decorative pond without charging: %+v", r)
	}

	// 5. Uninhabited polluted city still reports WorstHotspot > 0
	pw := NewWorld()
	for x := 21; x <= 25; x++ {
		put(t, pw, x, 64, "road")
	}
	put(t, pw, 20, 63, "power")
	put(t, pw, 21, 63, "water")
	put(t, pw, 22, 63, "factory")
	pa := Analyze(pw)
	if pa.Pollution.Report.Air.CityAverage > 0 && pa.Pollution.Report.Air.WorstHotspot == 0 {
		t.Fatal("uninhabited city showed positive avg pollution with 0.0 worst hotspot")
	}

	// 6. Event cancellation refunds 50% and replaced venue cancels booked event
	ew := starter(t)
	ew.Money = 50000
	for x := 20; x <= 38; x++ {
		put(t, ew, x, 64, "cable")
		put(t, ew, x, 64, "pipe")
		put(t, ew, x, 64, "sewer")
	}
	put(t, ew, 28, 63, "power")
	put(t, ew, 29, 63, "water")
	put(t, ew, 32, 62, "expo")
	ea := Analyze(ew)
	if r := ScheduleEvent(ew, ea, 32+62*Size); !r.OK {
		t.Fatal(r.Reason)
	}
	evID := ew.ScheduledEvents[0].ID
	mAfterBook := ew.Money
	if r := CancelEvent(ew, evID); !r.OK || ew.Money != mAfterBook+200 {
		t.Fatalf("expected $200 refund on cancel, got ok=%v money=%.1f", r.OK, ew.Money)
	}
	// Book again, then bulldoze expo & build a home on anchor tile -> Step must cancel!
	if r := ScheduleEvent(ew, Analyze(ew), 32+62*Size); !r.OK {
		t.Fatal(r.Reason)
	}
	put(t, ew, 32, 62, "bulldoze")
	put(t, ew, 32, 62, "home")
	Step(ew)
	if ew.ScheduledEvents[len(ew.ScheduledEvents)-1].Status != "cancelled" {
		t.Fatal("scheduled event ran after expo was bulldozed and replaced by home")
	}
}

func TestPlaytestRound1RegressionFixes(t *testing.T) {
	// 1. Multi-tile 3x3 canal brush beside river propagates navigability to all eligible tiles (no pond wall!)
	w := NewWorld()
	riverX := -1
	for x := 70; x < 115; x++ {
		if w.Tiles[58*Size+x].Terrain == "water" {
			riverX = x
			break
		}
	}
	if riverX < 0 {
		t.Fatal("river not found at y=58")
	}
	if r := ApplyTerrain(w, riverX-1, 58, 1, "canal", 0); !r.OK {
		t.Fatalf("3x3 canal brush failed: %s", r.Reason)
	}
	farTile := w.Tiles[58*Size+(riverX-2)]
	if farTile.Terrain != "water" || farTile.Surface == "pond" {
		t.Fatalf("3x3 canal brush left decorative pond on far edge: terrain=%s surface=%s", farTile.Terrain, farTile.Surface)
	}

	// 2. Spatial civic coverage prioritizes nearest homes rather than north-to-south tile order
	cw := NewWorld()
	for y := 56; y <= 70; y++ {
		put(t, cw, 26, y, "road")
		put(t, cw, 26, y, "cable")
		put(t, cw, 26, y, "pipe")
		put(t, cw, 26, y, "sewer")
	}
	for x := 21; x <= 25; x++ {
		put(t, cw, x, 64, "road")
		put(t, cw, x, 64, "cable")
		put(t, cw, x, 64, "pipe")
		put(t, cw, x, 64, "sewer")
	}
	put(t, cw, 20, 63, "power")
	put(t, cw, 21, 63, "power")
	put(t, cw, 22, 63, "water")
	put(t, cw, 23, 63, "water")
	put(t, cw, 24, 63, "farm")
	put(t, cw, 25, 63, "farm")
	for x := 20; x <= 25; x++ {
		put(t, cw, x, 65, "factory")
	}
	// Place many far-north homes (y=56..63) and one immediate-neighbor southern home (25, 69) right across from school (27, 69)
	for y := 56; y <= 62; y++ {
		put(t, cw, 25, y, "home")
		cw.Tiles[y*Size+25].Pop = 20
		put(t, cw, 27, y, "home")
		cw.Tiles[y*Size+27].Pop = 20
	}
	put(t, cw, 25, 69, "home")
	cw.Tiles[69*Size+25].Pop = 20
	put(t, cw, 27, 69, "school")
	put(t, cw, 27, 68, "police")
	put(t, cw, 27, 67, "fire")
	Step(cw)
	nearCov := cw.Last.Civic.Coverage[69*Size+25]
	if nearCov == nil || nearCov.Students == 0 || nearCov.Police == 0 || nearCov.Fire == 0 {
		t.Fatalf("nearest home across from civic stations got starved by far northern homes: %+v", nearCov)
	}

	// 3. Fire station at 50% funding & 75% staffing keeps 1 engine instead of hitting 0/0 cliff
	ConfigureCivic(cw, "fire", 50)
	Step(cw)
	foundFire := false
	for _, f := range cw.Last.Civic.Facilities {
		if f.Type == "fire" {
			foundFire = true
			if f.Capacity <= 0 || f.VehiclesTotal < 1 {
				t.Fatalf("fire station hit zero-coverage cliff at 50%% budget: %+v", f)
			}
		}
	}
	if !foundFire {
		t.Fatal("fire facility missing")
	}

	// 4. Trimming a track segment preserves surviving line's Fleet & Fare
	tw := starter(t)
	for x := 25; x <= 40; x++ {
		put(t, tw, x, 66, "rail")
	}
	put(t, tw, 25, 65, "stationRail")
	put(t, tw, 32, 65, "stationRail")
	put(t, tw, 40, 65, "stationRail")
	a := Analyze(tw)
	if len(a.Lines) != 1 {
		t.Fatalf("expected 1 rail line, got %d", len(a.Lines))
	}
	ConfigureLine(tw, a.Lines[0].ID, 6, 3)
	put(t, tw, 28, 66, "bulldoze") // disconnect first station (25,65); stops (32,65) and (40,65) remain connected!
	a2 := Analyze(tw)
	if len(a2.Lines) != 1 || a2.Lines[0].Fleet != 6 || a2.Lines[0].Fare != 3 {
		t.Fatalf("trimming track reset surviving line fleet/fare: %+v", a2.Lines)
	}

	// 5. Space contract withdrawal works cleanly
	sw := starter(t)
	sw.Money = 100000
	sp := ensureSpace(sw)
	sp.Contracts = append(sp.Contracts, SpaceContract{ID: 99, Customer: "Test", Title: "Demo", PayloadUnits: 10, Payout: 2000, Penalty: 300, MinReliability: 0.75, DeadlineMonth: sw.Month + 8, Status: "open"})
	if r := SpaceCommand(sw, Analyze(sw), "accept_contract", 99); !r.OK {
		t.Fatal(r.Reason)
	}
	if r := SpaceCommand(sw, Analyze(sw), "cancel_contract", 99); !r.OK || sp.Contracts[0].Status != "open" {
		t.Fatalf("cancel_contract failed: %+v status=%s", r, sp.Contracts[0].Status)
	}
}

func TestSpaceResearchStopsWhenCampusLosesPower(t *testing.T) {
	w := starter(t)
	w.Money = 100000
	put(t, w, 30, 62, "spaceCampus")
	for x := 20; x <= 32; x++ {
		put(t, w, x, 64, "cable")
		put(t, w, x, 64, "pipe")
		put(t, w, x, 64, "sewer")
	}
	if !Analyze(w).Space.HasCampus {
		t.Fatal("test campus must start operational")
	}
	ensureSpace(w).Budget = 500
	Step(w)
	if w.Last.Space == nil || w.Last.Space.ResearchSpent != 500 || w.Space.Research <= 0 {
		t.Fatalf("operational campus did not conduct funded research: %+v", w.Last.Space)
	}
	progress := w.Space.Research
	spent := w.Space.TotalSpend
	put(t, w, 20, 63, "bulldoze") // Remove the only generator after this month's research.
	a := Analyze(w)
	if a.Space.HasCampus || a.Status[62*Size+30].Active {
		t.Fatal("campus remained operational without generation")
	}
	// A live outage does not rewrite the already completed month's ledger.
	if w.Last.Space.ResearchSpent != 500 {
		t.Fatal("live construction rewrote completed research spending")
	}
	Step(w)
	if w.Last.Space.ResearchSpent != 0 || w.Space.Research != progress || w.Space.TotalSpend != spent {
		t.Fatalf("unpowered campus advanced research or spent money: report=%+v state=%+v", w.Last.Space, w.Space)
	}
	put(t, w, 20, 63, "power")
	Step(w)
	if w.Last.Space.ResearchSpent != 500 || w.Space.Research <= progress {
		t.Fatal("research did not resume after power restoration")
	}
	data, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadWorld(data)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Space.Research != w.Space.Research || loaded.Last.Space.ResearchSpent != w.Last.Space.ResearchSpent {
		t.Fatal("save/load changed research progress or spending")
	}
}
