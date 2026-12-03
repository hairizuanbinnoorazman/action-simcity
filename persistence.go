package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func isTrackKey(k Key) bool {
	return k == "rail" || k == "metro" || k == "lrt" || k == "tram"
}

func isSurfaceKey(k Key) bool {
	return k == "" || k == "trees" || k == "plaza" || k == "pond"
}

func LoadWorld(data []byte) (*World, error) {
	var probe struct {
		Format    string          `json:"format"`
		Buildings []Key           `json:"buildings"`
		City      json.RawMessage `json:"city"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return nil, err
	}
	if probe.Format != "" {
		if probe.Format != "civic-tuples-1" {
			return nil, errors.New("unsupported save encoding")
		}
		var packed struct {
			Tiles [][]json.RawMessage `json:"tiles"`
		}
		if err := json.Unmarshal(probe.City, &packed); err != nil {
			return nil, err
		}
		if len(packed.Tiles) != Count || len(probe.Buildings) == 0 || probe.Buildings[0] != "" {
			return nil, errors.New("invalid compact save")
		}
		for _, kind := range probe.Buildings[1:] {
			tool, ok := catalog.Tools[string(kind)]
			if !ok || tool.Kind != "" || kind == "inspect" || kind == "bulldoze" {
				return nil, errors.New("invalid building table")
			}
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(probe.City, &fields); err != nil {
			return nil, err
		}
		tiles := make([]Tile, Count)
		roads := []Key{"", "road", "avenue", "highway"}
		tracks := []Key{"", "rail", "metro", "lrt", "tram"}
		for i, row := range packed.Tiles {
			if len(row) < 5 || len(row) > 10 {
				return nil, errors.New("invalid compact tile")
			}
			var terrain, r, t, b, pop int
			targets := []*int{&terrain, &r, &t, &b, &pop}
			for j, target := range targets {
				if err := json.Unmarshal(row[j], target); err != nil {
					return nil, err
				}
			}
			if terrain < 0 || terrain > 1 || r < 0 || r >= len(roads) || t < 0 || t >= len(tracks) || b < 0 || b >= len(probe.Buildings) {
				return nil, errors.New("invalid compact tile code")
			}
			tile := Tile{Terrain: "land", Road: roads[r], Track: tracks[t], Building: probe.Buildings[b], Pop: pop}
			if terrain == 1 {
				tile.Terrain = "water"
			}
			optional := []any{&tile.U, &tile.Energy, &tile.StoredWater, &tile.Education, &tile.Fire}
			for j, target := range optional {
				if len(row) > j+5 && string(row[j+5]) != "null" {
					if err := json.Unmarshal(row[j+5], target); err != nil {
						return nil, err
					}
				}
			}
			tiles[i] = tile
		}
		raw, _ := json.Marshal(tiles)
		fields["tiles"] = raw
		data, _ = json.Marshal(fields)
	}
	var w World
	if err := json.Unmarshal(data, &w); err != nil {
		return nil, err
	}
	if err := ValidateWorld(&w); err != nil {
		return nil, err
	}
	return &w, nil
}
func ValidateWorld(w *World) error {
	bad := func(s string) error { return fmt.Errorf("invalid save: %s", s) }
	if w.Version != 1 || !supportedMapSize(w.Size) {
		return bad("unsupported map/version")
	}
	if w.Size < SparseMapThreshold {
		if len(w.Tiles) != w.CellCount() {
			return bad("unsupported map/version")
		}
	} else {
		if len(w.Tiles) != 0 && len(w.Tiles) != w.CellCount() {
			return bad("unsupported map/version")
		}
	}
	if w.UtilityVersion != 0 && w.UtilityVersion != 1 {
		return bad("utility version")
	}
	for _, n := range []float64{w.Money, w.Food, w.Goods, w.Research, w.Resentment, w.TourismReputation} {
		if !finite(n) || math.Abs(n) > 1e12 {
			return bad("numeric value")
		}
	}
	if w.Food < 0 || w.Goods < 0 || w.Month < 0 || w.Month > 100000000 || w.Research < 0 || w.Research > 100 || w.Funding < 0 || w.Funding > 500 || w.Tax < 5 || w.Tax > 20 {
		return bad("city values")
	}
	if w.Resentment < 0 || w.Resentment > 100 || w.TourismReputation < 0 || w.TourismReputation > 100 || w.HighResentmentMonths < 0 {
		return bad("social/tourism values")
	}
	if w.UnrestStage != "" && w.UnrestStage != "calm" && w.UnrestStage != "grievances" && w.UnrestStage != "protest" && w.UnrestStage != "strike" && w.UnrestStage != "riot" {
		return bad("unrest stage")
	}
	expectedParts := map[int]int{}
	var tileErr error
	w.ForEachActiveTile(func(i int, t *Tile) {
		if tileErr != nil {
			return
		}
		if t.Terrain != "land" && t.Terrain != "water" {
			tileErr = bad("terrain")
			return
		}
		if t.Elevation < MinElevation || t.Elevation > MaxElevation {
			tileErr = bad("elevation")
			return
		}
		if t.Terrain == "land" && t.Elevation < 0 {
			tileErr = bad("land elevation below zero")
			return
		}
		if t.Terrain == "water" && t.Elevation > 0 {
			tileErr = bad("water elevation above zero")
			return
		}
		if !isSurfaceKey(t.Surface) {
			tileErr = bad("surface")
			return
		}
		if t.Surface != "" && (t.Terrain == "water" || t.Building != "" || t.PartOf > 0 || t.Road != "" || (t.Track != "" && t.Track != "metro")) {
			tileErr = bad("surface on occupied/water tile")
			return
		}
		if !finite(t.SoilPollution) || t.SoilPollution < 0 || t.SoilPollution > 100 {
			tileErr = bad("soil pollution")
			return
		}
		if t.Road != "" && !IsRoad(t.Road) && t.Road != "sharedPath" {
			tileErr = bad("road")
			return
		}
		if t.Track != "" && !isTrackKey(t.Track) {
			tileErr = bad("track")
			return
		}
		if t.Building != "" {
			tool, ok := catalog.Tools[string(t.Building)]
			if !ok || tool.Kind != "" || t.Building == "inspect" || t.Building == "bulldoze" {
				tileErr = bad("building")
				return
			}
			fw, fh := ToolFootprint(string(t.Building))
			if fw > 1 || fh > 1 {
				ax, ay := i%w.Size, i/w.Size
				if ax+fw > w.Size || ay+fh > w.Size {
					tileErr = bad("building footprint out of bounds")
					return
				}
				baseElev := TileElevation(*t)
				for dy := 0; dy < fh; dy++ {
					for dx := 0; dx < fw; dx++ {
						if dx == 0 && dy == 0 {
							continue
						}
						ci := (ay+dy)*w.Size + (ax + dx)
						if expectedParts[ci] != 0 {
							tileErr = bad("overlapping multi-cell building")
							return
						}
						if TileElevation(w.TileAt(ci)) != baseElev {
							tileErr = bad("uneven multi-cell footprint")
							return
						}
						expectedParts[ci] = i + 1
					}
				}
			}
		}
		if t.Building != "" && (t.Terrain == "water" || t.Road != "" || t.PartOf != 0 || t.Track != "" && t.Track != "metro") {
			tileErr = bad("occupied building tile")
			return
		}
		if t.PartOf > 0 && (t.Terrain == "water" || t.Road != "" || t.Building != "" || t.Pop != 0 || t.Track != "" && t.Track != "metro") {
			tileErr = bad("occupied footprint tile")
			return
		}
		if t.Track == "tram" && !Front(t.Road) {
			tileErr = bad("tram road")
			return
		}
		if t.Track != "" && t.Track != "metro" && t.Track != "tram" && t.Road != "" && !LevelCrossing(*t) {
			tileErr = bad("reserved rail corridor")
			return
		}
		if t.Pop < 0 || t.Pop > 100 || t.Pop > 0 && t.Building != "home" {
			tileErr = bad("population")
			return
		}
		if t.U > 63 {
			tileErr = bad("utility bits")
			return
		}
		for _, field := range utilityFields {
			if UtilityLevel(*t, field) > 2 {
				tileErr = bad("utility level")
				return
			}
		}
		if !finite(t.Energy) || t.Energy < 0 || t.Energy > 24 || t.Energy != 0 && t.Building != "battery" {
			tileErr = bad("battery")
			return
		}
		if !finite(t.CargoGoods) || t.CargoGoods < 0 || t.CargoGoods > freightStorage || t.CargoGoods != 0 && t.Building != "freightTerminal" {
			tileErr = bad("freight storage")
			return
		}
		if !finite(t.StoredWater) || t.StoredWater < 0 || t.StoredWater > 24 || t.StoredWater != 0 && t.Building != "tank" {
			tileErr = bad("water storage")
			return
		}
		if !finite(t.Education) || t.Education < 0 || t.Education > 100 || t.Education != 0 && t.Building != "home" {
			tileErr = bad("education")
			return
		}
		if t.Fire < 0 || t.Fire > 3 || t.Fire > 0 && t.Building != "home" {
			tileErr = bad("fire")
			return
		}
		if w.UtilityVersion == 0 && Front(t.Road) {
			BundleRoad(t)
		}
	})
	if tileErr != nil {
		return tileErr
	}
	if err := validateImmigration(w); err != nil {
		return err
	}
	if err := validateTraffic(w); err != nil {
		return err
	}
	if err := validateZoning(w); err != nil {
		return err
	}
	if w.Last.Goods != nil && w.Last.Goods.Factories != nil {
		produced := 0.0
		for _, f := range w.Last.Goods.Factories {
			produced += f.Produced
		}
		if math.Abs(produced-w.Last.GoodsProduction) > 1e-6 {
			return fmt.Errorf("factory production does not reconcile")
		}
	}
	if err := validateResearch(w); err != nil {
		return err
	}
	if err := validateGoodsReport(w, w.Last.Goods); err != nil {
		return err
	}
	if err := validateGoodsImports(w); err != nil {
		return err
	}
	if err := validateFood(w); err != nil {
		return err
	}
	if err := validateGoodsStocks(w); err != nil {
		return err
	}
	if err := validateFreight(w); err != nil {
		return err
	}
	w.ForEachActiveTile(func(i int, t *Tile) {
		if tileErr != nil {
			return
		}
		if t.PartOf != expectedParts[i] {
			tileErr = bad("multi-cell footprint mismatch")
		}
	})
	if tileErr != nil {
		return tileErr
	}
	for ci, anchor := range expectedParts {
		if w.TileAt(ci).PartOf != anchor {
			return bad("multi-cell footprint mismatch")
		}
	}
	w.UtilityVersion = 1
	w.Population = Population(w)
	if w.CivicBudget == nil {
		w.CivicBudget = map[string]int{"school": 100, "police": 100, "fire": 100}
	}
	for _, kind := range civicOrder {
		value, ok := w.CivicBudget[kind]
		if !ok || value < 0 || value > 150 {
			return bad("civic funding")
		}
	}
	if w.PolicyPrograms != nil {
		for k, v := range w.PolicyPrograms {
			maxVal := 300
			if k == "cleanAir" {
				maxVal = 200
			}
			if (k != "training" && k != "relief" && k != "cleanAir") || v < 0 || v > maxVal {
				return bad("policy program")
			}
		}
	}
	if w.TransitConfig == nil {
		w.TransitConfig = map[string]LineConfig{}
	}
	for id, c := range w.TransitConfig {
		if !linePattern.MatchString(id) || c.Fleet < 0 || c.Fleet > 8 || c.Fare < 0 || c.Fare > 10 {
			return bad("transit service")
		}
	}

	if len(w.LineOrders) > w.CellCount() {
		return bad("transit stop orders")
	}
	totalOrdered := 0
	for id, order := range w.LineOrders {
		totalOrdered += len(order)
		if !linePattern.MatchString(id) || len(order) < 2 || len(order) > w.CellCount() || totalOrdered > w.CellCount()*7 {
			return bad("transit stop order")
		}
		anchor, err := strconv.Atoi(id[strings.IndexByte(id, ':')+1:])
		if err != nil || !w.validTile(anchor) {
			return bad("transit stop order anchor")
		}
		seen := map[int]bool{}
		for _, stop := range order {
			if !w.validTile(stop) || seen[stop] {
				return bad("transit stop order")
			}
			seen[stop] = true
		}
	}
	if w.Neighbors == nil {
		return bad("neighbor ledger")
	}
	for _, name := range []string{"Harbor", "Highland"} {
		v, ok := w.Neighbors[name]
		if !ok || !finite(v) || v < 0 {
			return bad("neighbor ledger")
		}
	}
	if len(w.Shipments) > 10000 || len(w.History) > 120 || len(w.Incidents) > 80 || len(w.ScheduledEvents) > 60 {
		return bad("ledger size")
	}
	for _, s := range w.Shipments {
		if (s.To != "Harbor" && s.To != "Highland") || (s.Resource != "food" && s.Resource != "goods") || !finite(s.Amount) || s.Amount <= 0 || s.Arrival < 0 || (s.Status != "transit" && s.Status != "delivered") {
			return bad("shipment")
		}
	}
	for _, ev := range w.ScheduledEvents {
		if !validScheduledEvent(w, ev) {
			return bad("scheduled event")
		}
	}
	if w.Space != nil {
		sp := w.Space
		if sp.UnlockedStage < 0 || sp.UnlockedStage >= len(spaceStages) || sp.AdoptedStage < 0 || sp.AdoptedStage > sp.UnlockedStage || !finite(sp.Research) || sp.Research < 0 || sp.Research > 100 || sp.Budget < 0 || sp.Budget > 1000 {
			return bad("space state")
		}
		if sp.LaunchesTotal < 0 || sp.LaunchesSuccess < 0 || sp.LaunchesThisMonth < 0 || sp.Recoveries < 0 || sp.PayloadTotal < 0 || sp.PlayerWins < 0 || sp.RivalWins < 0 || sp.NextVehicleID < 0 || sp.NextContractID < 0 || !nonnegative(sp.TotalSpend, sp.TotalRevenue) {
			return bad("space counters")
		}
		if len(sp.Vehicles) > 200 || len(sp.Contracts) > 200 {
			return bad("space ledger size")
		}
		for _, v := range sp.Vehicles {
			if v.ID < 1 || v.Stage < 1 || v.Stage >= len(spaceStages) || v.Flights < 0 || v.MaxFlights < 1 || v.Flights > v.MaxFlights || v.RefurbMonths < 0 || !nonnegative(v.BuildCost, v.TotalSpent) || len(v.Name) > 80 {
				return bad("space vehicle")
			}
			if v.Status != "ready" && v.Status != "refurbishing" && v.Status != "retired" && v.Status != "lost" {
				return bad("space vehicle status")
			}
		}
		for _, c := range sp.Contracts {
			if c.ID < 1 || c.PayloadUnits < 1 || !nonnegative(c.Payout, c.Penalty, c.MinReliability) || c.MinReliability > 1 || c.DeadlineMonth < 0 || len(c.Title) > 100 || len(c.Customer) > 100 || len(c.Winner) > 100 {
				return bad("space contract")
			}
			if c.Status != "open" && c.Status != "accepted" && c.Status != "completed" && c.Status != "failed" && c.Status != "rival_won" {
				return bad("space contract status")
			}
		}
		if sp.Vehicles == nil {
			sp.Vehicles = []SpaceVehicle{}
		}
		if sp.Contracts == nil {
			sp.Contracts = []SpaceContract{}
		}
	}
	for _, h := range w.History {
		if h.Month < 0 || h.Population < 0 || h.Tourists < 0 || !finite(h.Money) || !finite(h.Food) || !finite(h.Goods) || !finite(h.Resentment) || h.Resentment < 0 || h.Resentment > 100 || !finite(h.Pollution) || h.Pollution < 0 || h.Pollution > 100 {
			return bad("history")
		}
	}
	for _, i := range w.Incidents {
		if !validIncident(w, i) {
			return bad("incident")
		}
	}
	if w.Shipments == nil {
		w.Shipments = []Shipment{}
	}
	if w.History == nil {
		w.History = []History{}
	}
	if w.Incidents == nil {
		w.Incidents = []Incident{}
	}
	if err := validateReports(w); err != nil {
		return err
	}
	return nil
}
func validScheduledEvent(w *World, ev ScheduledEvent) bool {
	if !w.validTile(ev.VenueTile) || (ev.VenueType != "expo" && ev.VenueType != "concert") || ev.Month < 0 || !nonnegative(ev.BookingCost, ev.Revenue) || ev.Attendees < 0 || len(ev.Title) > 120 {
		return false
	}
	return ev.Status == "scheduled" || ev.Status == "completed" || ev.Status == "cancelled"
}
func validTile(i int) bool { return i >= 0 && i < Count }
func validIncident(w *World, i Incident) bool {
	if !w.validTile(i.I) || i.Month < 0 || !finite(i.Loss) || i.Loss < 0 {
		return false
	}
	if i.Type == "crime" {
		return i.Outcome == "theft" || i.Outcome == "prevented"
	}
	return i.Type == "fire" && (i.Outcome == "burning" || i.Outcome == "extinguished" || i.Outcome == "destroyed")
}
func nonnegative(values ...float64) bool {
	for _, v := range values {
		if !finite(v) || v < -1e-7 {
			return false
		}
	}
	return true
}
func validPollutionMetric(w *World, m PollutionMetric) bool {
	if !nonnegative(m.CityAverage, m.WorstHotspot, float64(m.AffectedResidents)) || m.CityAverage > 100 || m.WorstHotspot > 100 {
		return false
	}
	if m.WorstTile != -1 && !w.validTile(m.WorstTile) {
		return false
	}
	if len(m.Sources) > 40 {
		return false
	}
	for k, v := range m.Sources {
		if len(k) > 80 || !nonnegative(v) {
			return false
		}
	}
	return true
}
func validateReports(w *World) error {
	bad := errors.New("invalid report data")
	l := w.Last
	if !validMigrationInGrid(w, l.Migration) {
		return bad
	}
	if !finite(l.Income) || !finite(l.Expense) || !finite(l.FoodDelta) || !finite(l.GoodsDelta) || !nonnegative(l.FoodProduction, l.FoodConsumption, l.GoodsProduction, l.GoodsConsumption) {
		return bad
	}
	if r := l.Transport; r != nil {
		if r.JobPositions != nil && *r.JobPositions < 0 {
			return bad
		}
		if !nonnegative(float64(r.Requested), float64(r.Served), float64(r.Unserved), float64(r.Walk), float64(r.Bike), float64(r.Car), float64(r.Transit), r.Fares, r.OperatingCost, r.MeanMinutes) || len(r.Journeys) > 120 || len(r.Lines) > w.CellCount() {
			return bad
		}
		for _, line := range r.Lines {
			if !linePattern.MatchString(line.ID) || line.Passengers < 0 || line.Capacity < 0 || line.ImmigrationPassengers < 0 || line.ImmigrationPassengers > line.Passengers || line.Passengers > line.Capacity {
				return bad
			}
		}
		for _, j := range r.Journeys {
			if !w.validTile(j.Home) || j.Workers < 0 || !finite(j.Minutes) || j.Minutes < -1e-7 || j.Path == nil || j.Lines == nil || len(j.Path) > 2048 || (j.Mode != "walk" && j.Mode != "bike" && j.Mode != "car" && j.Mode != "transit") {
				return bad
			}
			for _, i := range j.Path {
				if !w.validTile(i) {
					return bad
				}
			}
			for _, id := range j.Lines {
				if !linePattern.MatchString(id) {
					return bad
				}
			}
		}
		for c, n := range r.WorkersByComponent {
			if c < 0 || c >= w.CellCount() || n < 0 {
				return bad
			}
		}
		if r.Lines == nil {
			r.Lines = []RouteLineStats{}
		}
		if r.Journeys == nil {
			r.Journeys = []Journey{}
		}
		if r.WorkersByComponent == nil {
			r.WorkersByComponent = map[int]int{}
		}
	}
	if r := l.Utilities; r != nil {
		if !nonnegative(r.Power.Available, r.Power.Generated, r.Power.Demand, r.Power.Delivered, r.Power.Charged, r.Power.Discharged, r.Water.Available, r.Water.Pumped, r.Water.Demand, r.Water.Delivered, r.Water.Charged, r.Water.Discharged, r.Sewage.Capacity, r.Sewage.Demand, r.Sewage.Treated) {
			return bad
		}
	}
	if r := l.Civic; r != nil {
		if !nonnegative(float64(r.Children), float64(r.Enrolled), r.MeanEducation, r.PoliceCovered, r.FireCovered, r.CrimeLoss, float64(r.Displaced)) || len(r.Coverage) > w.CellCount() || len(r.Facilities) > w.CellCount() || len(r.Dispatches) > w.CellCount() || len(r.Incidents) > w.CellCount() {
			return bad
		}
		for i, c := range r.Coverage {
			if !w.validTile(i) || c == nil || !nonnegative(float64(c.Children), float64(c.Students), c.Police, c.Fire) {
				return bad
			}
		}
		for _, f := range r.Facilities {
			if _, ok := civicTypes[f.Type]; !ok || !w.validTile(f.I) || !nonnegative(f.Staffing, float64(f.StaffRequired), f.Staffed, float64(f.Capacity), float64(f.Load), float64(f.Vehicles)) {
				return bad
			}
		}
		for _, d := range r.Dispatches {
			if (d.Type != "police" && d.Type != "fire") || !w.validTile(d.From) || !w.validTile(d.To) || d.Path == nil || len(d.Path) > 25 {
				return bad
			}
			for _, i := range d.Path {
				if !w.validTile(i) {
					return bad
				}
			}
		}
		for _, i := range r.Incidents {
			if !validIncident(w, i) {
				return bad
			}
		}
		if r.Coverage == nil {
			r.Coverage = map[int]*HomeCoverage{}
		}
		if r.Facilities == nil {
			r.Facilities = []CivicFacility{}
		}
		if r.Dispatches == nil {
			r.Dispatches = []Dispatch{}
		}
		if r.Incidents == nil {
			r.Incidents = []Incident{}
		}
	}
	if r := l.Pollution; r != nil {
		if !validPollutionMetric(w, r.Air) || !validPollutionMetric(w, r.Water) || !validPollutionMetric(w, r.Soil) || !validPollutionMetric(w, r.Noise) || !nonnegative(r.Carbon.MonthlyEmissions, r.Carbon.PerCapita) || len(r.Carbon.Sources) > 40 || len(r.Label) > 160 {
			return bad
		}
		for k, v := range r.Carbon.Sources {
			if len(k) > 80 || !nonnegative(v) {
				return bad
			}
		}
	}
	if r := l.Labor; r != nil {
		if !nonnegative(float64(r.TotalPopulation), float64(r.WorkingAge), float64(r.LaborForce), float64(r.NotInLaborForce), float64(r.Students), float64(r.Retired), float64(r.Employed), float64(r.UnemployedSeeking), r.UnemploymentRate, r.ParticipationRate, float64(r.TotalPositions), float64(r.TotalVacancies), float64(r.SkillShortage), r.Resentment) || !finite(r.ResentmentDelta) || r.Resentment > 100 || len(r.Sectors) > 32 || len(r.Grievances) > 32 {
			return bad
		}
		for _, s := range r.Sectors {
			if len(s.Sector) > 40 || len(s.Label) > 80 || !nonnegative(float64(s.Positions), float64(s.Employed), float64(s.Vacancies), float64(s.SkillMismatch), s.ShareOfEmployed, s.ShareOfPopulation) {
				return bad
			}
		}
		for _, g := range r.Grievances {
			if len(g.Cause) > 80 || len(g.Detail) > 200 || !nonnegative(g.Contribution, float64(g.AffectedResidents)) {
				return bad
			}
		}
		if r.ActiveEvent != nil {
			ev := r.ActiveEvent
			if (ev.Location != -1 && !w.validTile(ev.Location)) || ev.Participants < 0 || !nonnegative(ev.DamageCost) || len(ev.Demand) > 120 || len(ev.Causes) > 10 {
				return bad
			}
		}
		if r.Sectors == nil {
			r.Sectors = []SectorEmployment{}
		}
		if r.Grievances == nil {
			r.Grievances = []Grievance{}
		}
	}
	if r := l.Tourism; r != nil {
		if !nonnegative(float64(r.Tourists), float64(r.OvernightGuests), float64(r.HotelCapacity), float64(r.DayTrippers), float64(r.BusinessVisitors), float64(r.EventAttendees), float64(r.PremiumVisitors), float64(r.DeniedAccess), float64(r.DepartureSurge), r.Revenue, r.OperatingCost, r.BookingSpend, r.MallGoodsSold, r.MallRedirectedShops, r.Reputation) || r.Reputation > 100 || len(r.CompletedEvents) > 60 {
			return bad
		}
		for _, ev := range r.CompletedEvents {
			if !validScheduledEvent(w, ev) {
				return bad
			}
		}
		if r.CompletedEvents == nil {
			r.CompletedEvents = []ScheduledEvent{}
		}
	}
	if r := l.Maritime; r != nil {
		if !nonnegative(float64(r.PassengerShips), float64(r.ImmigrantArrivals), float64(r.PassengerPorts), float64(r.FerryLines), float64(r.CargoPorts), float64(r.Marinas), r.CargoExported, r.CargoRevenue, float64(r.BottleneckedPort)) {
			return bad
		}
	}
	if r := l.Aviation; r != nil {
		if r.FlightsHandled > r.RunwaySlots || r.ImmigrationFlights > r.FlightsHandled {
			return bad
		}
		if !nonnegative(float64(r.ImmigrationFlights), float64(r.ImmigrantArrivals), float64(r.PassengerAirports), float64(r.CargoAirfields), float64(r.PrivateJetPads), float64(r.RunwaySlots), float64(r.FlightsHandled), r.AirCargoExported, r.AviationRevenue) {
			return bad
		}
	}
	if r := l.Freight; r != nil {
		if !nonnegative(r.Loaded, r.Unloaded, r.RailSales, r.RoadSales, r.Stored, r.InTransit, float64(r.Blocked), r.OperatingCost) {
			return bad
		}
	}
	if r := l.Space; r != nil {
		if !nonnegative(r.ResearchSpent, float64(r.LaunchesThisMonth), r.CostPerPayloadUnit, r.MarketShare) || r.MarketShare > 100 {
			return bad
		}
	}
	return nil
}
func atomicWrite(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".city-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(name, path); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// A stable numeric line id is used for config keys; untrusted command fields never become paths.
func lineAnchor(id string) int {
	for i := len(id) - 1; i >= 0; i-- {
		if id[i] == ':' {
			n, _ := strconv.Atoi(id[i+1:])
			return n
		}
	}
	return -1
}
