package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
)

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
	if w.Version != 1 || w.Size != Size || len(w.Tiles) != Count {
		return bad("unsupported map/version")
	}
	if w.UtilityVersion != 0 && w.UtilityVersion != 1 {
		return bad("utility version")
	}
	for _, n := range []float64{w.Money, w.Food, w.Goods, w.Research} {
		if !finite(n) || math.Abs(n) > 1e12 {
			return bad("numeric value")
		}
	}
	if w.Food < 0 || w.Goods < 0 || w.Month < 0 || w.Month > 100000000 || w.Research < 0 || w.Research > 100 || w.Funding < 0 || w.Funding > 500 || w.Tax < 5 || w.Tax > 20 {
		return bad("city values")
	}
	for i := range w.Tiles {
		t := &w.Tiles[i]
		if t.Terrain != "land" && t.Terrain != "water" {
			return bad("terrain")
		}
		if t.Road != "" && !IsRoad(t.Road) {
			return bad("road")
		}
		if t.Track != "" {
			if _, ok := modes[string(t.Track)]; !ok {
				return bad("track")
			}
		}
		if t.Building != "" {
			tool, ok := catalog.Tools[string(t.Building)]
			if !ok || tool.Kind != "" || t.Building == "inspect" || t.Building == "bulldoze" {
				return bad("building")
			}
		}
		if t.Building != "" && (t.Terrain == "water" || t.Road != "" || t.Track != "" && t.Track != "metro") {
			return bad("occupied building tile")
		}
		if t.Track == "tram" && !Front(t.Road) {
			return bad("tram road")
		}
		if t.Track != "" && t.Track != "metro" && t.Track != "tram" && t.Road != "" {
			return bad("reserved rail corridor")
		}
		if t.Pop < 0 || t.Pop > 100 || t.Pop > 0 && t.Building != "home" {
			return bad("population")
		}
		if t.U > 63 {
			return bad("utility bits")
		}
		for _, field := range utilityFields {
			if UtilityLevel(*t, field) > 2 {
				return bad("utility level")
			}
		}
		if !finite(t.Energy) || t.Energy < 0 || t.Energy > 24 || t.Energy != 0 && t.Building != "battery" {
			return bad("battery")
		}
		if !finite(t.StoredWater) || t.StoredWater < 0 || t.StoredWater > 24 || t.StoredWater != 0 && t.Building != "tank" {
			return bad("water storage")
		}
		if !finite(t.Education) || t.Education < 0 || t.Education > 100 || t.Education != 0 && t.Building != "home" {
			return bad("education")
		}
		if t.Fire < 0 || t.Fire > 3 || t.Fire > 0 && t.Building != "home" {
			return bad("fire")
		}
		if w.UtilityVersion == 0 && Front(t.Road) {
			BundleRoad(t)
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
	if w.TransitConfig == nil {
		w.TransitConfig = map[string]LineConfig{}
	}
	for id, c := range w.TransitConfig {
		if !linePattern.MatchString(id) || c.Fleet < 0 || c.Fleet > 8 || c.Fare < 0 || c.Fare > 10 {
			return bad("transit service")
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
	if len(w.Shipments) > 10000 || len(w.History) > 120 || len(w.Incidents) > 80 {
		return bad("ledger size")
	}
	for _, s := range w.Shipments {
		if (s.To != "Harbor" && s.To != "Highland") || (s.Resource != "food" && s.Resource != "goods") || !finite(s.Amount) || s.Amount <= 0 || s.Arrival < 0 || (s.Status != "transit" && s.Status != "delivered") {
			return bad("shipment")
		}
	}
	for _, h := range w.History {
		if h.Month < 0 || h.Population < 0 || !finite(h.Money) || !finite(h.Food) || !finite(h.Goods) {
			return bad("history")
		}
	}
	for _, i := range w.Incidents {
		if !validIncident(i) {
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
func validTile(i int) bool { return i >= 0 && i < Count }
func validIncident(i Incident) bool {
	if !validTile(i.I) || i.Month < 0 || !finite(i.Loss) || i.Loss < 0 {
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
func validateReports(w *World) error {
	bad := errors.New("invalid report data")
	l := w.Last
	if !validMigration(l.Migration) {
		return bad
	}
	if !finite(l.Income) || !finite(l.Expense) || !finite(l.FoodDelta) || !finite(l.GoodsDelta) {
		return bad
	}
	if r := l.Transport; r != nil {
		if r.JobPositions != nil && *r.JobPositions < 0 {
			return bad
		}
		if !nonnegative(float64(r.Requested), float64(r.Served), float64(r.Unserved), float64(r.Walk), float64(r.Bike), float64(r.Car), float64(r.Transit), r.Fares, r.OperatingCost, r.MeanMinutes) || len(r.Journeys) > 120 || len(r.Lines) > Count {
			return bad
		}
		for _, line := range r.Lines {
			if !linePattern.MatchString(line.ID) || line.Passengers < 0 || line.Capacity < 0 {
				return bad
			}
		}
		for _, j := range r.Journeys {
			if !validTile(j.Home) || j.Workers < 0 || !finite(j.Minutes) || j.Minutes < -1e-7 || j.Path == nil || j.Lines == nil || len(j.Path) > 2048 || (j.Mode != "walk" && j.Mode != "bike" && j.Mode != "car" && j.Mode != "transit") {
				return bad
			}
			for _, i := range j.Path {
				if !validTile(i) {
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
			if c < 0 || c >= Count || n < 0 {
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
		if !nonnegative(float64(r.Children), float64(r.Enrolled), r.MeanEducation, r.PoliceCovered, r.FireCovered, r.CrimeLoss, float64(r.Displaced)) || len(r.Coverage) > Count || len(r.Facilities) > Count || len(r.Dispatches) > Count || len(r.Incidents) > Count {
			return bad
		}
		for i, c := range r.Coverage {
			if !validTile(i) || c == nil || !nonnegative(float64(c.Children), float64(c.Students), c.Police, c.Fire) {
				return bad
			}
		}
		for _, f := range r.Facilities {
			if _, ok := civicTypes[f.Type]; !ok || !validTile(f.I) || !nonnegative(f.Staffing, float64(f.StaffRequired), f.Staffed, float64(f.Capacity), float64(f.Load), float64(f.Vehicles)) {
				return bad
			}
		}
		for _, d := range r.Dispatches {
			if (d.Type != "police" && d.Type != "fire") || !validTile(d.From) || !validTile(d.To) || d.Path == nil || len(d.Path) > 25 {
				return bad
			}
			for _, i := range d.Path {
				if !validTile(i) {
					return bad
				}
			}
		}
		for _, i := range r.Incidents {
			if !validIncident(i) {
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
