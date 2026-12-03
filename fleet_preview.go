package main

import (
	"math"
	"sort"
)

// Four round trips per monthly vehicle allocation, matching the seat budget.
const publicPassesPerVehicle = 8

func roadPassengerMode(mode string) bool { return mode == "bus" || mode == "brt" || mode == "tram" }

type FleetPressureCell struct {
	Tile             int     `json:"tile"`
	Visits           int     `json:"visits"`
	Passes           float64 `json:"passes"`
	Units            float64 `json:"units"`
	OtherPublicUnits float64 `json:"otherPublicUnits"`
	Capacity         float64 `json:"capacity"`
	Reserved         float64 `json:"reserved"`
	Ratio            float64 `json:"ratio"`
	BacklogUnits     float64 `json:"backlogUnits"`
}
type FleetPressurePreview struct {
	OK               bool                `json:"ok"`
	Reason           string              `json:"reason"`
	ID               string              `json:"id"`
	Fleet            int                 `json:"fleet"`
	CurrentFleet     int                 `json:"currentFleet"`
	PassesPerVehicle int                 `json:"passesPerVehicle"`
	UnitsPerPass     int                 `json:"unitsPerPass"`
	RoadCells        int                 `json:"roadCells"`
	OverloadedCells  int                 `json:"overloadedCells"`
	MaxFleet         int                 `json:"maxFleet"`
	Worst            []FleetPressureCell `json:"worst"`
	Revision         uint64              `json:"revision"`
	Instance         string              `json:"instance"`
}

// Public-fleet-only scenario on one immutable published snapshot. It neither
// changes fleet settings nor forecasts future cars, deliveries or routing.
func PreviewFleetPressure(w *World, a *Analysis, id string, fleet int) FleetPressurePreview {
	result := FleetPressurePreview{ID: id, Fleet: fleet, PassesPerVehicle: publicPassesPerVehicle, UnitsPerPass: 2, Worst: []FleetPressureCell{}}
	if fleet < 0 || fleet > 8 {
		result.Reason = "Fleet must be 0–8."
		return result
	}
	var selected *Line
	for i := range a.Lines {
		if a.Lines[i].ID == id {
			selected = &a.Lines[i]
			break
		}
	}
	if selected == nil {
		result.Reason = "This service is unavailable. Restore its stops and connections."
		return result
	}
	result.CurrentFleet = selected.Fleet
	if !roadPassengerMode(selected.Mode) {
		result.Reason = "Road-pressure previews apply to buses, BRT and street trams."
		return result
	}
	visits := map[int]int{}
	for _, tile := range selected.Path {
		if w.validTile(tile) && IsRoad(w.TileAt(tile).Road) {
			visits[tile]++
		}
	}
	if len(visits) == 0 {
		result.Reason = "This service has no available road segments."
		return result
	}
	other := map[int]float64{}
	for _, line := range a.Lines {
		if line.ID == id || !roadPassengerMode(line.Mode) || line.Fleet <= 0 {
			continue
		}
		for _, tile := range line.Path {
			if visits[tile] > 0 {
				other[tile] += float64(line.Fleet * publicPassesPerVehicle * 2)
			}
		}
	}
	cells := make([]FleetPressureCell, 0, len(visits))
	result.MaxFleet = 8
	for tile, n := range visits {
		c, r := roadTrafficCapacity(w.TileAt(tile))
		perVehicle := float64(n * publicPassesPerVehicle * 2)
		cell := FleetPressureCell{Tile: tile, Visits: n, Passes: float64(n * fleet * publicPassesPerVehicle), Units: float64(fleet) * perVehicle, OtherPublicUnits: other[tile], Capacity: c, Reserved: r}
		cell.Ratio = (cell.Units + cell.OtherPublicUnits) / (c + r)
		if w.Traffic != nil {
			cell.BacklogUnits = w.Traffic.Queues[tile].Load.units()
		}
		if cell.Ratio > 1+1e-8 {
			result.OverloadedCells++
		}
		result.MaxFleet = minInt(result.MaxFleet, maxInt(0, int(math.Floor((c+r-other[tile])/perVehicle+1e-8))))
		cells = append(cells, cell)
	}
	sort.Slice(cells, func(i, j int) bool {
		if cells[i].Ratio != cells[j].Ratio {
			return cells[i].Ratio > cells[j].Ratio
		}
		return cells[i].Tile < cells[j].Tile
	})
	result.RoadCells = len(cells)
	result.Worst = append(result.Worst, cells[:minInt(3, len(cells))]...)
	result.OK = true
	result.Reason = "Public fleets only, using current routes and other fleet settings. Cars, freight, old backlog and future route changes can cause additional congestion; this is not a ridership or trip-completion forecast."
	return result
}
