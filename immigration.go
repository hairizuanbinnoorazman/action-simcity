package main

// PassengerGateway describes live access and the next monthly passenger service.
type PassengerGateway struct {
	Anchor             int    `json:"anchor"`
	Kind               string `json:"kind"`
	Cells              []int  `json:"cells"`
	Component          int    `json:"component"`
	Eligible           bool   `json:"eligible"`
	Reason             string `json:"reason"`
	ArrivalCapacity    int    `json:"arrivalCapacity"`
	ProcessingCapacity int    `json:"processingCapacity"`
	NextArrivalMonth   int    `json:"nextArrivalMonth"`
	ReachableHomes     int    `json:"reachableHomes"`
}

func (w *World) boundaryTile(i int) bool {
	return i%w.Size == 0 || i%w.Size == w.Size-1 || i < w.Size || i >= w.CellCount()-w.Size
}

// Adjacent boundary road cells form one checkpoint. Inland links cannot merge
// distinct crossings; incompatible highway/local edges cannot merge them either.
func DiscoverPassengerGateways(w *World, a *Analysis) []PassengerGateway {
	result := []PassengerGateway{}
	seen := map[int]bool{}
	var waterIdx *WaterIndex
	w.ForEachActiveTile(func(i int, t *Tile) {
		if w.boundaryTile(i) && IsRoad(t.Road) && !seen[i] {
			cells := []int{i}
			seen[i] = true
			for q := 0; q < len(cells); q++ {
				ct := w.TileAt(cells[q])
				for _, n := range w.Adjacent(cells[q]) {
					if !seen[n] && w.boundaryTile(n) {
						nt := w.TileAt(n)
						if IsRoad(nt.Road) && RoadConnection(ct, nt) {
							seen[n] = true
							cells = append(cells, n)
						}
					}
				}
			}
			result = append(result, schedulePassengerGateway(w, PassengerGateway{Anchor: i, Kind: "roadCheckpoint", Cells: cells, Component: a.RoadLabel(i), Eligible: true}))
		}
		if t.Building != "airport" && t.Building != "privateJet" && t.Building != "ferryTerminal" && t.Building != "passengerPort" {
			return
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
			if waterIdx == nil {
				waterIdx = newWaterIndex(w)
			}
			external := waterIdx.hasExternalAccess(i)
			if !external {
				g.Eligible = false
				g.Reason = "International arrivals need navigable water connected to the map edge"
			}
		}
		result = append(result, schedulePassengerGateway(w, g))
	})
	annotateGatewayHomes(w, a, result)
	return result
}

func schedulePassengerGateway(w *World, g PassengerGateway) PassengerGateway {
	if g.Eligible {
		g.ArrivalCapacity, g.ProcessingCapacity = passengerSchedule(g.Kind, w.Month+1)
		g.NextArrivalMonth = w.Month + 1
		if g.ArrivalCapacity == 0 {
			g.NextArrivalMonth++
		}
	}
	return g
}

// Count road-reachable housing parcels independently of whether this month's
// jobs, services or demand permit admission. Multiple frontage districts count
// each home once; a physically present border can therefore report zero homes.
func annotateGatewayHomes(w *World, a *Analysis, gateways []PassengerGateway) {
	homes := map[int][]int{}
	w.ForEachActiveTile(func(i int, t *Tile) {
		if t.Building != "home" {
			return
		}
		seen := []int{}
		for _, n := range BuildingAdjacent(w, i) {
			if !Front(w.TileAt(n).Road) {
				continue
			}
			component := a.RoadLabel(n)
			duplicate := false
			for _, old := range seen {
				if old == component {
					duplicate = true
					break
				}
			}
			if !duplicate {
				homes[component] = append(homes[component], i)
				seen = append(seen, component)
			}
		}
	})
	for k, g := range gateways {
		components := map[int]bool{}
		if g.Kind == "roadCheckpoint" {
			components[g.Component] = true
		} else {
			for _, n := range goodsEntrances(w, g.Anchor) {
				components[a.RoadLabel(n)] = true
			}
		}
		if len(components) == 1 {
			for c := range components {
				gateways[k].ReachableHomes = len(homes[c])
			}
			continue
		}
		unique := map[int]bool{}
		for c := range components {
			for _, i := range homes[c] {
				unique[i] = true
			}
		}
		gateways[k].ReachableHomes = len(unique)
	}
}
