package main

import (
	"reflect"
	"testing"
)

func TestMonthlyTransportWorkspaceKeepsQuotaSearchesPrivate(t *testing.T) {
	w := immigrationMetroCity(t)
	home := 63*Size + 60
	put(t, w, 22, 63, "shop") // A second employment district forces quota rebuilding.
	w.Tiles[home].Pop = 100
	w.Population = Population(w)
	a := Analyze(w)
	workspace := &transportWorkspace{}
	same := func(growth bool, booked map[string]int) {
		t.Helper()
		expected, support := PlanTransport(w, a, growth, booked)
		got, actualSupport := planTransport(w, a, growth, booked, workspace)
		if !reflect.DeepEqual(got, expected) || !reflect.DeepEqual(actualSupport, support) {
			t.Fatalf("cached allocation differs: got %+v, expected %+v", got, expected)
		}
	}
	same(true, nil)
	if len(a.Groups) < 2 {
		t.Fatal("fixture did not separate job districts")
	}
	// Starting again with fewer workers must see initial job availability;
	// no search quota or seat state may survive the preceding allocation.
	for _, pop := range []int{40, 100, 4, 100} {
		w.Tiles[home].Pop = pop
		w.Population = Population(w)
		same(false, nil)
		same(false, map[string]int{a.Lines[0].ID: a.Lines[0].Capacity*2 - 2})
	}
}
func TestTransportWorkspaceInvalidatesForNewAnalysisAndWorld(t *testing.T) {
	w := commuteCity(t)
	a := Analyze(w)
	workspace := &transportWorkspace{}
	got, _ := planTransport(w, a, false, nil, workspace)
	if got.Transit == 0 {
		t.Fatal("free frequent service was not used")
	}
	if result := ConfigureLine(w, a.Lines[0].ID, 4, 10); !result.OK {
		t.Fatal(result.Reason)
	}
	changed := Analyze(w)
	actual, support := planTransport(w, changed, false, nil, workspace)
	expected, wanted := PlanTransport(w, changed, false)
	if actual.Car == 0 || !reflect.DeepEqual(actual, expected) || !reflect.DeepEqual(support, wanted) {
		t.Fatal("new fare analysis retained stale trees")
	}
	other := sharedPathCity(t)
	otherAnalysis := Analyze(other)
	actual, support = planTransport(other, otherAnalysis, false, nil, workspace)
	expected, wanted = PlanTransport(other, otherAnalysis, false)
	if actual.Bike == 0 || !reflect.DeepEqual(actual, expected) || !reflect.DeepEqual(support, wanted) {
		t.Fatal("another world reused the previous graph")
	}
}
