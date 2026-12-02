package main

// PassengerGateway describes physical access, not completed immigration service.
// Eligible facilities still need arrival schedules, processing and inland allocation.
type PassengerGateway struct {
	Anchor    int    `json:"anchor"`
	Kind      string `json:"kind"`
	Cells     []int  `json:"cells"`
	Component int    `json:"component"`
	Eligible  bool   `json:"eligible"`
	Reason    string `json:"reason"`
}

func boundaryTile(i int) bool {
	return i%Size == 0 || i%Size == Size-1 || i < Size || i >= Count-Size
}

// Adjacent boundary road cells form one checkpoint. Inland links cannot merge
// distinct crossings; incompatible highway/local edges cannot merge them either.
func DiscoverPassengerGateways(w *World, a *Analysis) []PassengerGateway {
	result := []PassengerGateway{}
	seen := make([]bool, Count)
	var waterLabels []int
	var waterExternal []bool
	for i, t := range w.Tiles {
		if boundaryTile(i) && IsRoad(t.Road) && !seen[i] {
			cells := []int{i}
			seen[i] = true
			for q := 0; q < len(cells); q++ {
				for _, n := range Adjacent(cells[q]) {
					if !seen[n] && boundaryTile(n) && IsRoad(w.Tiles[n].Road) && RoadConnection(w.Tiles[cells[q]], w.Tiles[n]) {
						seen[n] = true
						cells = append(cells, n)
					}
				}
			}
			result = append(result, PassengerGateway{Anchor: i, Kind: "roadCheckpoint", Cells: cells, Component: a.RoadLabels[i], Eligible: true})
		}
		if t.Building != "airport" && t.Building != "privateJet" && t.Building != "ferryTerminal" && t.Building != "passengerPort" {
			continue
		}
		g := PassengerGateway{Anchor: i, Kind: string(t.Building), Cells: FootprintCells(w, i), Component: -1, Reason: "Facility unavailable"}
		if st := a.Status[i]; st != nil {
			g.Component, g.Eligible, g.Reason = st.Component, st.Active, st.Reason
			if st.Active {
				g.Reason = ""
			}
		}
		if t.Building == "ferryTerminal" || t.Building == "passengerPort" {
			// Local ferry route availability is independent of international access.
			// A second urban terminal must not be required for a passenger gateway.
			if st := a.Status[i]; st != nil {
				g.Eligible = st.Road && st.Power && st.Water && st.Sewer && !t.Abandoned
				if g.Eligible {
					g.Reason = ""
				}
			}
			if waterLabels == nil {
				waterLabels, waterExternal = WaterComponents(w)
			}
			external := hasExternalWaterAccess(w, waterLabels, waterExternal, i)
			if !external {
				g.Eligible = false
				g.Reason = "International arrivals need navigable water connected to the map edge"
			}
		}
		result = append(result, g)
	}
	return result
}
