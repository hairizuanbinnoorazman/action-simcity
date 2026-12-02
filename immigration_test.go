package main

import "testing"

func gatewayRoadWorld() *World {
	w := NewWorld()
	for i := range w.Tiles {
		w.Tiles[i] = Tile{Terrain: "land"}
	}
	return w
}
func TestPassengerCheckpointGroupingAndRemoval(t *testing.T) {
	w := gatewayRoadWorld()
	// Two adjacent edge cells are one crossing; a separate edge crossing stays
	// distinct even when joined to the same road district inland.
	for _, i := range []int{Size, 2 * Size, 4 * Size, Size + 1, 2*Size + 1, 3*Size + 1, 4*Size + 1} {
		w.Tiles[i].Road = "road"
	}
	a := Analyze(w)
	if len(a.PassengerGateways) != 2 || len(a.PassengerGateways[0].Cells) != 2 || a.PassengerGateways[0].Component != a.PassengerGateways[1].Component {
		t.Fatalf("wrong checkpoints: %+v", a.PassengerGateways)
	}
	w.Tiles[Size].Road = ""
	w.Tiles[2*Size].Road = ""
	g := Analyze(w).PassengerGateways
	if len(g) != 1 || g[0].Anchor != 4*Size {
		t.Fatalf("floating checkpoint: %+v", g)
	}
}
func TestPassengerCheckpointRequiresHighwayRamp(t *testing.T) {
	w := gatewayRoadWorld()
	w.Tiles[Size].Road = "highway"
	w.Tiles[2*Size].Road = "road"
	if g := Analyze(w).PassengerGateways; len(g) != 2 {
		t.Fatalf("invalid highway/local merging: %+v", g)
	}
	w.Tiles[2*Size].Road = "ramp"
	if g := Analyze(w).PassengerGateways; len(g) != 1 {
		t.Fatalf("ramp failed to connect: %+v", g)
	}
}
func TestPassengerFacilitiesExcludeCargoAndEnclosedWater(t *testing.T) {
	w := gatewayRoadWorld()
	for j, k := range []Key{"airport", "cargoAirport", "cargoPort", "marina", "privateJet", "ferryTerminal"} {
		w.Tiles[10*Size+10+j*3].Building = k
	}
	g := Analyze(w).PassengerGateways
	if len(g) != 3 || g[0].Kind != "airport" || g[1].Kind != "privateJet" || g[2].Kind != "ferryTerminal" || g[0].Eligible || g[1].Eligible || g[2].Eligible {
		t.Fatalf("invalid passenger facilities: %+v", g)
	}
	ferry := 10*Size + 25
	w.Tiles[ferry-Size].Terrain = "water"
	labels, _ := RoadComponents(w)
	a := &Analysis{RoadLabels: labels, Status: map[int]*Status{ferry: {Road: true, Component: 0, UtilityService: UtilityService{Power: true, Water: true, Sewer: true}}}}
	g = DiscoverPassengerGateways(w, a)
	if g[2].Eligible {
		t.Fatal("enclosed lake accepted international passengers")
	}
	for y := 0; y < 10; y++ {
		w.Tiles[y*Size+25].Terrain = "water"
	}
	g = DiscoverPassengerGateways(w, a)
	if !g[2].Eligible {
		t.Fatalf("external water rejected: %+v", g[2])
	}
}

func TestPassengerGatewayReachableHomesAfterRoadCut(t *testing.T) {
	w := starter(t)
	a := Analyze(w)
	if len(a.PassengerGateways) != 1 || a.PassengerGateways[0].ReachableHomes != 2 {
		t.Fatal("connected housing not shown")
	}
	w.Tiles[10+64*Size].Road = ""
	a = Analyze(w)
	if len(a.PassengerGateways) != 1 || a.PassengerGateways[0].ReachableHomes != 0 {
		t.Fatal("physical checkpoint misleadingly reaches disconnected homes")
	}
}
