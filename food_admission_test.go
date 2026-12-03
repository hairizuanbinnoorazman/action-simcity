package main

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestFoodPlanPrioritizesResidentsAndDoesNotSpendUnacceptedMeals(t *testing.T) {
	w := starter(t)
	existing, arrival := 63*Size+24, 63*Size+25
	w.Tiles[existing].Pop = 4
	w.Population = 4
	w.Food = .72
	w.FoodStocks = []GoodsStock{{63*Size + 22, "farm", .72}}
	before, _ := json.Marshal(w)
	plan := newMonthlyFoodPlan(w, Analyze(w))
	if plan.admit(arrival, 4) != 2 || plan.admit(existing, 4) != 0 {
		t.Fatal("arrival meals double-booked or existing meals not protected")
	}
	after, _ := json.Marshal(w)
	if string(before) != string(after) {
		t.Fatal("planning mutated original world")
	}
	food := plan.commit(w)
	closeNumber(t, w.Food, 0)
	closeNumber(t, food.Requested, .72)
	closeNumber(t, food.Delivered, .72)
	closeNumber(t, food.Homes[existing].Delivered, .48)
	closeNumber(t, food.Homes[arrival].Delivered, .24)
	if food.Unmet > 1e-7 {
		t.Fatal("accepted arrival had no meal")
	}
	w.Food = .11
	w.FoodStocks = []GoodsStock{{63*Size + 22, "farm", .11}}
	w.Tiles[existing].Pop = 0
	plan = newMonthlyFoodPlan(w, Analyze(w))
	if plan.admit(arrival, 4) != 0 || plan.stock.Food != .11 || len(plan.report.Homes) != 0 || len(plan.report.RoadPasses) != 0 {
		t.Fatal("fractional rejected meal consumed inventory or invented traffic")
	}
}

func TestSharedFarmFoodCannotBePromisedToTwoRoadDistricts(t *testing.T) {
	w := starter(t)
	for x := 20; x <= 25; x++ {
		put(t, w, x, 62, "road")
	}
	for _, p := range []struct {
		x int
		k string
	}{{20, "power"}, {21, "water"}, {24, "factory"}, {23, "home"}} {
		put(t, w, p.x, 61, p.k)
	}
	put(t, w, 30, 63, "home")
	lower, upper, farm := 63*Size+30, 61*Size+23, 63*Size+22
	a := Analyze(w)
	if a.Status[lower].Component == a.Status[upper].Component || !a.Status[farm].Active {
		t.Fatal("fixture lacks two food loading districts")
	}
	w.Food = .48
	w.FoodStocks = []GoodsStock{{farm, "farm", .48}}
	plan := newMonthlyFoodPlan(w, a)
	if plan.admit(lower, 4) != 4 || plan.admit(upper, 4) != 0 {
		t.Fatal("shared farm stock counted once per district instead of once per origin")
	}
}

func foodLimitedAdmissionCity(t *testing.T) *World {
	t.Helper()
	w := starter(t)
	put(t, w, 22, 63, "bulldoze") // No additional harvest hides the deliberately tiny local reserve.
	put(t, w, Size-1, 64, "road")
	w.Tiles[63*Size+24].Pop = 4
	w.Population = 4
	w.Food = 1000.72
	w.FoodStocks = []GoodsStock{{64 * Size, "border", .72}, {64*Size + Size - 1, "border", 1000}}
	return w
}
func TestMonthlyImmigrationReservesReachableFoodBeforeCarsAndSeats(t *testing.T) {
	w := foodLimitedAdmissionCity(t)
	if path := os.Getenv("CITY_FOOD_ADMISSION_SAVE"); path != "" {
		data, err := json.Marshal(w)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	Step(w)
	r := w.Last.Immigration
	if r.Settled != 2 || w.Population != 6 || w.Last.FoodLogistics.Unmet > 1e-7 || w.Last.Migration.Departed != 0 {
		t.Fatalf("unfed newcomers admitted: arrivals=%d population=%d food=%+v", r.Settled, w.Population, w.Last.FoodLogistics)
	}
	if len(r.Journeys) != 1 || r.Journeys[0].People != 2 || r.Journeys[0].Cars != 1 || r.RoadPasses[64*Size] != 1 {
		t.Fatal("food-limited arrivals booked excess cars")
	}
	found := false
	for _, home := range r.Homes {
		if strings.Contains(home.Reason, "Reachable food") {
			found = true
		}
	}
	if !found {
		t.Fatal("food hold has no explanation")
	}
	closeNumber(t, w.Food, 1000)
	closeNumber(t, w.Last.FoodConsumption, .72)
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}
func TestFoodLimitedCohortsRemainConservedAcrossRestart(t *testing.T) {
	w := foodLimitedAdmissionCity(t)
	data, _ := json.Marshal(w)
	dir := t.TempDir()
	e := newEngineTest(t, dir)
	defer func() { e.Close() }()
	for _, cmd := range []Command{{Type: "import", Data: data}, {Type: "step"}, {Type: "save"}} {
		if r := doCommand(t, e, cmd); !r.OK {
			t.Fatal(r.Reason)
		}
	}
	saved := stateOf(t, e)
	e.Close()
	e = newEngineTest(t, dir)
	restored := stateOf(t, e)
	if !reflect.DeepEqual(saved.World, restored.World) {
		t.Fatal("restart lost reserved food consumption or waiting cohorts")
	}
	if r := doCommand(t, e, Command{Type: "step"}); !r.OK {
		t.Fatal(r.Reason)
	}
	current := stateOf(t, e)
	if current.World.Last.Immigration.Settled != 0 || current.World.Last.FoodLogistics.Unmet <= 0 {
		t.Fatal("stranded reserve was used after restart")
	}
}

func TestFoodLimitedTransitBooksOnlyFedPassengers(t *testing.T) {
	w := immigrationMetroCity(t)
	home, farm := 63*Size+60, 63*Size+58
	w.Tiles[home].Pop = 4
	w.Population = 4
	put(t, w, Size-1, 64, "road")
	w.Food = 1000.72
	w.FoodStocks = []GoodsStock{{farm, "farm", .72}, {64*Size + Size - 1, "border", 1000}}
	a := Analyze(w)
	plan := newMonthlyFoodPlan(w, a)
	workers, _ := PlanTransport(w, a, false)
	r := allocateImmigration(w, a, map[int]int{home: 4}, NewMigration(4), plan, workers)
	if r.TransitSettled != 2 || r.Settled != 2 || r.RoadPasses[64*Size] != 1 || len(r.Journeys) != 1 || r.Journeys[0].People != 2 || r.Journeys[0].Cars != 1 {
		t.Fatalf("food cap booked excess passenger transport: %+v", r)
	}
	for _, n := range r.TransitBoardings {
		if n != 2 {
			t.Fatal("food cap reserved excess seats")
		}
	}
	closeNumber(t, r.TransitFares, 2)
	food := plan.commit(w)
	closeNumber(t, food.Requested, .72)
	closeNumber(t, w.Food, 1000)
}
