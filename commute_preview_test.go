package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func commuteCity(t *testing.T) *World {
	t.Helper()
	w := NewWorld()
	for x := 21; x <= 55; x++ {
		put(t, w, x, 64, "road")
	}
	for _, p := range []struct {
		x    int
		kind string
	}{{20, "power"}, {21, "water"}, {22, "home"}, {40, "factory"}, {51, "farm"}} {
		put(t, w, p.x, 63, p.kind)
	}
	w.Tiles[63*Size+22].Pop = 20
	w.Population = Population(w)
	for x := 22; x <= 40; x++ {
		put(t, w, x, 64, "tram")
	}
	put(t, w, 22, 65, "stationTram")
	put(t, w, 40, 65, "stationTram")
	a := Analyze(w)
	if len(a.Lines) != 1 {
		t.Fatal("fixture tram service missing")
	}
	if r := ConfigureLine(w, a.Lines[0].ID, 4, 0); !r.OK {
		t.Fatal(r.Reason)
	}
	return w
}
func TestCommutePreviewExplainsFaresAndSuspensionWithoutMutation(t *testing.T) {
	w := commuteCity(t)
	a := Analyze(w)
	before, _ := json.Marshal(w)
	analysisBefore, _ := json.Marshal(a)
	p := PreviewCommute(w, a, 63*Size+22)
	if !p.OK || len(p.Choices) != 3 || p.Choices[0].Mode != "transit" || p.Choices[0].Fare != 0 || len(p.Choices[0].Lines) != 1 {
		t.Fatalf("free tram choice missing: %+v", p)
	}
	actual, _ := PlanTransport(w, a, false)
	if actual.Transit != 10 {
		t.Fatal("preview preferred transit disagrees with uncontended monthly allocation")
	}
	after, _ := json.Marshal(w)
	analysisAfter, _ := json.Marshal(a)
	if !bytes.Equal(before, after) || !bytes.Equal(analysisBefore, analysisAfter) {
		t.Fatal("preview mutated published city or analysis")
	}
	id := a.Lines[0].ID
	ConfigureLine(w, id, 4, 10)
	p = PreviewCommute(w, Analyze(w), 63*Size+22)
	if p.Choices[0].Mode != "car" {
		t.Fatalf("high-fare alternative not explained: %+v", p)
	}
	for _, c := range p.Choices {
		closeNumber(t, c.Score-c.Minutes, float64(c.Fare)*.5)
		if c.WorkerCapacity <= 0 {
			t.Fatal("preview omitted capacity")
		}
	}
	ConfigureLine(w, id, 0, 0)
	p = PreviewCommute(w, Analyze(w), 63*Size+22)
	for _, c := range p.Choices {
		if c.Mode == "transit" {
			t.Fatal("suspended tram appeared as usable commute")
		}
	}
	put(t, w, 20, 63, "bulldoze")
	p = PreviewCommute(w, Analyze(w), 63*Size+22)
	if p.OK || len(p.Choices) != 0 {
		t.Fatal("unpowered housing offered commute choices")
	}
}
func TestCommutePreviewRejectsNonHousingAndAllowsPlanningEmptyHomes(t *testing.T) {
	w := starter(t)
	a := Analyze(w)
	for _, i := range []int{-1, Count, 0, 63*Size + 23} {
		if PreviewCommute(w, a, i).OK {
			t.Fatal("nonhousing preview accepted")
		}
	}
	p := PreviewCommute(w, a, 63*Size+24)
	if !p.OK || p.Residents != 0 || p.Workers != 0 {
		t.Fatal("empty supplied home lacked planning choices")
	}
}
func TestCommutePreviewHTTPIsReadOnlyAndConcurrent(t *testing.T) {
	e := newEngineTest(t, t.TempDir())
	defer e.Close()
	city := commuteCity(t)
	put(t, city, 24, 63, "factory")
	raw, _ := json.Marshal(city)
	if r := doCommand(t, e, Command{Type: "import", Data: raw}); !r.OK {
		t.Fatal(r.Reason)
	}
	server := httptest.NewServer(e.Handler())
	defer server.Close()
	before := stateOf(t, e)
	url := fmt.Sprintf("%s/api/commute-preview?tile=%d", server.URL, 63*Size+22)
	response, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	var p CommutePreview
	err = json.NewDecoder(response.Body).Decode(&p)
	response.Body.Close()
	if err != nil || response.StatusCode != 200 || !p.OK || p.Revision != before.Runtime.Revision || p.Instance != before.Runtime.Instance {
		t.Fatalf("invalid preview response: %+v %v", p, err)
	}
	after := stateOf(t, e)
	if after.Runtime.Revision != before.Runtime.Revision || after.World.Money != before.World.Money || after.World.Month != before.World.Month {
		t.Fatal("GET preview changed authoritative state")
	}
	for _, bad := range []string{"", "bad", "-1", fmt.Sprint(Count), "1.5"} {
		response, err = http.Get(server.URL + "/api/commute-preview?tile=" + bad)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != 400 {
			t.Fatal("invalid tile did not return HTTP 400")
		}
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 6; j++ {
				r, err := http.Get(url)
				if err != nil {
					t.Error(err)
					return
				}
				var p CommutePreview
				err = json.NewDecoder(r.Body).Decode(&p)
				r.Body.Close()
				if err != nil || !p.OK || p.Instance != before.Runtime.Instance {
					t.Errorf("concurrent preview failed: %v %+v", err, p)
					return
				}
			}
		}()
	}
	for i := 0; i < 8; i++ {
		if r := doCommand(t, e, Command{Type: "policy", Field: "tax", Value: float64(5 + i)}); !r.OK {
			t.Fatal(r.Reason)
		}
	}
	wg.Wait()
}

func TestCommutePreviewShowsLosingTransitItinerary(t *testing.T) {
	w := commuteCity(t)
	put(t, w, 24, 63, "factory") // A nearby job makes walking better than the long tram ride.
	a := Analyze(w)
	p := PreviewCommute(w, a, 63*Size+22)
	if !p.OK || !p.WalkingPreferred || len(p.Choices) != 4 || p.Choices[0].Mode != "walk" {
		t.Fatalf("compact district comparisons missing: %+v", p)
	}
	found := false
	for _, c := range p.Choices {
		if c.ForcedRide {
			found = true
			if c.Mode != "transit" || len(c.Lines) != 1 || c.Score <= p.Choices[0].Score {
				t.Fatal("losing transit itinerary not explained")
			}
			closeNumber(t, c.Minutes, 16.5) // Boarding and alighting at the same stop would be cheaper but is not a ride.
		}
	}
	if !found {
		t.Fatal("walk preference hid the actual transit alternative")
	}
	actual, _ := PlanTransport(w, a, false)
	if actual.Walk != 10 || actual.Transit != 0 {
		t.Fatal("preview changed actual local route preference")
	}
}
