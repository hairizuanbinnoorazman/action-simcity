package main

import (
	"strings"
	"testing"
)

func passengerPortCity(t *testing.T) *World {
	t.Helper()
	w := gatewayRoadWorld()
	for x := 0; x <= 31; x++ {
		put(t, w, x, 64, "road")
	}
	put(t, w, 18, 63, "power")
	put(t, w, 19, 63, "water")
	for y := 0; y <= 63; y++ {
		w.Tiles[y*Size+32].Terrain = "water"
	}
	put(t, w, 30, 62, "passengerPort")
	return w
}
func TestPassengerPortAccessAndMonthlyReport(t *testing.T) {
	w := passengerPortCity(t)
	i := 62*Size + 30
	a := Analyze(w)
	if !a.Status[i].Active {
		t.Fatalf("port unavailable: %+v", a.Status[i])
	}
	if r := OrderGoodsImport(w, a, i, 12); r.OK {
		t.Fatal("passenger terminal accepted cargo import")
	}
	if BuildingJobs(w, w.Tiles[i]) != 24 {
		t.Fatal("port jobs missing")
	}
	if len(a.PassengerGateways) != 2 || a.PassengerGateways[0].Kind != "passengerPort" || !a.PassengerGateways[0].Eligible {
		t.Fatalf("missing seaport: %+v", a.PassengerGateways)
	}
	Step(w)
	if w.Last.Maritime.PassengerPorts != 1 || w.Last.Maritime.CargoPorts != 0 || w.Last.Maritime.CargoImported != 0 {
		t.Fatalf("wrong port report: %+v", w.Last.Maritime)
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
	w.Tiles[20*Size+32].Terrain = "land"
	a = Analyze(w)
	if a.Status[i].Active || !strings.Contains(a.Status[i].Reason, "Passenger seaport needs") {
		t.Fatalf("landlocked port remained available: %+v", a.Status[i])
	}
	if a.PassengerGateways[0].Eligible {
		t.Fatal("landlocked port immigration eligible")
	}
	Step(w)
	if w.Last.Maritime.PassengerPorts != 0 {
		t.Fatal("blocked seaport counted as active")
	}
}
func TestPassengerPortPlacementFootprintAndDemolition(t *testing.T) {
	w := gatewayRoadWorld()
	money := w.Money
	if r := Build(w, 30, 62, "passengerPort"); r.OK {
		t.Fatal("inland seaport accepted")
	}
	if w.Money != money {
		t.Fatal("failed construction charged")
	}
	w = passengerPortCity(t)
	i := 62*Size + 30
	for _, n := range []int{i + 1, i + Size, i + Size + 1} {
		if w.Tiles[n].PartOf != i+1 {
			t.Fatal("missing 2x2 occupancy")
		}
	}
	// Reclamation alongside a satellite footprint cell must also be guarded.
	_, _, _, _, reason, _, blocked := computeTerrainTarget(w, 63*Size+32, "raise", 0, false)
	if !blocked || !strings.Contains(reason, "waterfront") {
		t.Fatalf("lost footprint protection: %s", reason)
	}
	if r := Build(w, 31, 63, "bulldoze"); !r.OK {
		t.Fatal(r.Reason)
	}
	if len(Analyze(w).PassengerGateways) != 1 {
		t.Fatal("demolished seaport retained gateway")
	}
	for _, n := range []int{i, i + 1, i + Size, i + Size + 1} {
		if w.Tiles[n].Building != "" || w.Tiles[n].PartOf != 0 {
			t.Fatal("demolition left footprint")
		}
	}
}
func TestPassengerPortReportRejectsNegativeCount(t *testing.T) {
	w := NewWorld()
	w.Last.Maritime = &MaritimeReport{PassengerPorts: -1}
	if err := ValidateWorld(w); err == nil {
		t.Fatal("negative passenger seaport count accepted")
	}
}

func TestPassengerPortChecksEveryWaterBerth(t *testing.T) {
	w := passengerPortCity(t)
	i := 62*Size + 30
	w.Tiles[61*Size+30].Terrain = "water"
	labels, external := WaterComponents(w)
	if !hasExternalWaterAccess(w, labels, external, i) || !Analyze(w).Status[i].Active {
		t.Fatal("enclosed pond hid open passenger berth")
	}
	w.Tiles[20*Size+32].Terrain = "land"
	labels, external = WaterComponents(w)
	if hasExternalWaterAccess(w, labels, external, i) {
		t.Fatal("enclosed berths accepted as international access")
	}
}
