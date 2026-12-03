package main

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

func TestResearchNeedsBeginningWorkersAndDoesNotChargeBlockedProgress(t *testing.T) {
	w := starter(t)
	w.Funding = 500
	Step(w)
	closeNumber(t, w.Research, 0)
	closeNumber(t, w.Last.Research.Spent, 0)
	if w.Last.Research.Population != 0 {
		t.Fatal("new arrivals counted as beginning researchers")
	}
	w = immigrationMetroCity(t)
	put(t, w, 57, 63, "bulldoze")
	put(t, w, 57, 63, "lab")
	put(t, w, 60, 63, "bulldoze")
	put(t, w, 22, 63, "home")
	put(t, w, 23, 63, "home")
	w.Tiles[63*Size+22].Pop = 20
	w.Tiles[63*Size+23].Pop = 8
	w.Population = 28
	w.Funding = 500
	id := Analyze(w).Lines[0].ID
	ConfigureLine(w, id, 1, 0)
	Step(w)
	if w.Research <= 0 || w.Last.Research.Spent <= 0 || w.Last.Research.Labs[63*Size+57].Staff <= 0 {
		t.Fatal("transit research workers failed to produce")
	}
	before := w.Research
	ConfigureLine(w, id, 0, 0)
	Step(w)
	closeNumber(t, w.Research, before)
	closeNumber(t, w.Last.Research.Spent, 0)
	closeNumber(t, w.Last.Research.Capacity, 0)
	ConfigureLine(w, id, 1, 0)
	Step(w)
	if w.Research <= before {
		t.Fatal("research failed to resume with worker access")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
func TestResearchCompletionPaysOnlyRemainingEffort(t *testing.T) {
	w := staffedFactoryCity(t)
	w.Research = 99
	w.Funding = 500
	Step(w)
	closeNumber(t, w.Research, 100)
	closeNumber(t, w.Last.Research.Capacity, 1)
	closeNumber(t, w.Last.Research.Spent, 50)
	if !w.Tech {
		t.Fatal("research completion did not unlock technology")
	}
	Step(w)
	closeNumber(t, w.Last.Research.Spent, 0)
	// A funded final fractional batch must unlock exactly, without a residual month.
	for _, capacity := range []float64{.1, .3333333333333333, 1, 2.7} {
		city := NewWorld()
		city.Funding = 500
		city.Research = 99.93
		r := &ResearchReport{Before: city.Research, After: city.Research, Population: 24, Capacity: capacity, Education: 33.3}
		advanceResearch(city, r, 500)
		if !city.Tech || city.Research != 100 || r.Spent >= 500 {
			t.Fatal("fractional completion left residual effort")
		}
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
func TestResearchStaffingSharesSectorAndCapsLabEquivalents(t *testing.T) {
	w := staffedFactoryCity(t)
	for x := 36; x <= 39; x++ {
		put(t, w, x, 63, "lab")
	}
	a := Analyze(w)
	staff, transport := planProductionStaff(w, a, &transportWorkspace{})
	before, _ := json.Marshal(w)
	r := planResearch(w, a, staff)
	after, _ := json.Marshal(w)
	if string(before) != string(after) {
		t.Fatal("research planning mutated city")
	}
	sum := 0.0
	capacity := 0.0
	for _, l := range r.Labs {
		sum += l.Staff
		capacity += l.Factor
	}
	employed := 0
	for _, s := range computeLabor(w, a, transport, 0).Sectors {
		if s.Sector == "education_research" {
			employed = s.Employed
		}
	}
	closeNumber(t, sum, float64(employed))
	closeNumber(t, r.Capacity, math.Min(3, capacity))
	if r.Capacity != 3 {
		t.Fatal("multiple labs bypassed or failed the three-equivalent cap")
	}
}
func TestResearchLedgerRoundTripAndRejectsInvalidCredits(t *testing.T) {
	w := staffedFactoryCity(t)
	w.Funding = 500
	Step(w)
	data, _ := json.Marshal(w)
	loaded, err := LoadWorld(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded.Last.Research, w.Last.Research) {
		t.Fatal("research staffing lost on load")
	}
	for _, kind := range []string{"staff", "capacity", "expense", "progress", "budget", "education", "nonfinite"} {
		bad := w.Clone()
		r := *bad.Last.Research
		r.Labs = copyMap(r.Labs)
		l := r.Labs[63*Size+27]
		switch kind {
		case "staff":
			l.Staff++
		case "capacity":
			r.Capacity++
		case "expense":
			r.Spent++
		case "progress":
			r.After++
		case "budget":
			r.Budget = 501
		case "education":
			r.Education = 101
		case "nonfinite":
			l.Factor = math.Inf(1)
		}
		r.Labs[63*Size+27] = l
		bad.Last.Research = &r
		if ValidateWorld(bad) == nil {
			t.Fatal("invalid research report accepted", kind)
		}
	}
	legacy := w.Clone()
	legacy.Last.Research = nil
	if err := ValidateWorld(legacy); err != nil {
		t.Fatal("historical save rejected", err)
	}
}

func TestResearchWithoutCommodityProducersUsesWorkersAndAffordableBudget(t *testing.T) {
	w := staffedFactoryCity(t)
	put(t, w, 22, 63, "bulldoze")
	put(t, w, 23, 63, "bulldoze")
	w.Funding = 50
	Step(w)
	closeNumber(t, w.Research, 1)
	closeNumber(t, w.Last.Research.Spent, 50)
	closeNumber(t, w.Last.GoodsProduction, 0)
	closeNumber(t, w.Last.FoodProduction, 0)
	if w.Last.Transport.Served <= 0 {
		t.Fatal("lab-only production did not use commuter allocation")
	}
	before := w.Research
	w.Money = -1000000
	w.Funding = 500
	Step(w)
	closeNumber(t, w.Research, before)
	closeNumber(t, w.Last.Research.Budget, 0)
	closeNumber(t, w.Last.Research.Spent, 0)
	if w.Last.Expense <= 0 {
		t.Fatal("research budget blocking removed base upkeep")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
