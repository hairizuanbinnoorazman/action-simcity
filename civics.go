package main

import (
	"math"
	"sort"
)

type civicSpec struct{ staff, capacity, vehicles int }

var civicTypes = map[string]civicSpec{"school": {8, 60, 0}, "police": {6, 160, 2}, "fire": {8, 240, 2}}
var civicOrder = []string{"school", "police", "fire"}

func CivicFunding(w *World, kind string) int {
	n, ok := w.CivicBudget[kind]
	if !ok {
		return 100
	}
	return n
}
func CivicJobs(w *World, kind string) int {
	spec, ok := civicTypes[kind]
	if !ok {
		return 0
	}
	return int(math.Ceil(float64(spec.staff*CivicFunding(w, kind)) / 100))
}
func JobCount(w *World, kind string) int {
	switch kind {
	case "shop":
		return 12
	case "factory":
		return 24
	case "farm", "foodStore":
		return 8
	case "lab":
		return 12
	case "busStop":
		return 0
	case "freightTerminal":
		return 10
	case "busDepot":
		return 10
	case "hotel":
		return 14
	case "mall":
		return 32
	case "expo":
		return 28
	case "concert":
		return 22
	case "landmark":
		return 16
	case "ferryTerminal":
		return 0
	case "marina":
		return 10
	case "passengerPort":
		return 24
	case "cargoPort":
		return 30
	case "airport":
		return 36
	case "cargoAirport":
		return 26
	case "privateJet":
		return 12
	case "spaceCampus":
		return 28
	case "launchComplex":
		return 36
	case "recoveryPad":
		return 24
	}
	return CivicJobs(w, kind)
}
func ConfigureCivic(w *World, kind string, value int) Result {
	if _, ok := civicTypes[kind]; !ok || value < 0 || value > 150 {
		return failure("Service funding must be 0–150%.")
	}
	w.CivicBudget[kind] = value
	return success("Funding updated. Staffing and coverage update next month.")
}

type Incident struct {
	Type    string  `json:"type"`
	I       int     `json:"i"`
	Outcome string  `json:"outcome"`
	Month   int     `json:"month"`
	Loss    float64 `json:"loss"`
}
type Dispatch struct {
	Type string `json:"type"`
	From int    `json:"from"`
	To   int    `json:"to"`
	Path []int  `json:"path"`
}
type HomeCoverage struct {
	Children int     `json:"children"`
	Students int     `json:"students"`
	Police   float64 `json:"police"`
	Fire     float64 `json:"fire"`
}
type Reach struct {
	sparse         bool
	distance       []int
	previous       []int
	sparseDistance map[int]int
	sparsePrevious map[int]int
}

func (r *Reach) dist(i int) int {
	if r.sparse {
		if d, ok := r.sparseDistance[i]; ok {
			return d
		}
		return -1
	}
	return r.distance[i]
}

func (r *Reach) prev(i int) int {
	if r.sparse {
		return r.sparsePrevious[i]
	}
	return r.previous[i]
}

type CivicFacility struct {
	I             int     `json:"i"`
	Type          string  `json:"type"`
	Active        bool    `json:"active"`
	Staffing      float64 `json:"staffing"`
	StaffRequired int     `json:"staffRequired"`
	Staffed       float64 `json:"staffed"`
	Capacity      int     `json:"capacity"`
	Load          int     `json:"load"`
	Vehicles      int     `json:"vehicles"`
	VehiclesTotal int     `json:"vehiclesTotal,omitempty"`
	Reach         *Reach  `json:"-"`
}
type CivicReport struct {
	Children      int                   `json:"children"`
	Enrolled      int                   `json:"enrolled"`
	MeanEducation float64               `json:"meanEducation"`
	PoliceCovered float64               `json:"policeCovered"`
	FireCovered   float64               `json:"fireCovered"`
	CrimeLoss     float64               `json:"crimeLoss"`
	Displaced     int                   `json:"displaced"`
	Coverage      map[int]*HomeCoverage `json:"coverage"`
	Facilities    []CivicFacility       `json:"facilities"`
	Dispatches    []Dispatch            `json:"dispatches"`
	Incidents     []Incident            `json:"incidents"`
}

func localFronts(w *World, i int) []int {
	r := []int{}
	for _, j := range w.Adjacent(i) {
		if Front(w.TileAt(j).Road) {
			r = append(r, j)
		}
	}
	return r
}
func civicReach(w *World, i int) *Reach {
	if w.IsSparse() {
		r := &Reach{sparse: true, sparseDistance: map[int]int{}, sparsePrevious: map[int]int{}}
		queue := localFronts(w, i)
		for _, j := range queue {
			r.sparseDistance[j] = 0
			r.sparsePrevious[j] = j
		}
		for q := 0; q < len(queue); q++ {
			at := queue[q]
			d := r.sparseDistance[at]
			if d >= 24 {
				continue
			}
			ct := w.TileAt(at)
			for _, j := range w.Adjacent(at) {
				if _, seen := r.sparseDistance[j]; seen {
					continue
				}
				if nt := w.TilePtr(j); nt != nil && RoadConnection(ct, *nt) {
					r.sparseDistance[j] = d + 1
					r.sparsePrevious[j] = at
					queue = append(queue, j)
				}
			}
		}
		return r
	}
	r := &Reach{distance: make([]int, w.CellCount()), previous: make([]int, w.CellCount())}
	for j := range r.distance {
		r.distance[j] = -1
		r.previous[j] = -1
	}
	queue := localFronts(w, i)
	for _, j := range queue {
		r.distance[j] = 0
		r.previous[j] = j
	}
	for q := 0; q < len(queue); q++ {
		at := queue[q]
		if r.distance[at] >= 24 {
			continue
		}
		for _, j := range w.Adjacent(at) {
			if RoadConnection(w.Tiles[at], w.Tiles[j]) && r.distance[j] < 0 {
				r.distance[j] = r.distance[at] + 1
				r.previous[j] = at
				queue = append(queue, j)
			}
		}
	}
	return r
}
func civicRoute(w *World, f *CivicFacility, home int) (int, []int) {
	target := -1
	targetDist := -1
	for _, j := range localFronts(w, home) {
		d := f.Reach.dist(j)
		if d >= 0 && (target < 0 || d < targetDist) {
			target = j
			targetDist = d
		}
	}
	if target < 0 {
		return -1, nil
	}
	path := []int{target}
	for f.Reach.prev(path[len(path)-1]) != path[len(path)-1] {
		path = append(path, f.Reach.prev(path[len(path)-1]))
	}
	reverseInts(path)
	return targetDist, path
}
func StepCivics(w *World, a *Analysis, transport *TransportReport, month int) *CivicReport {
	facilities := []*CivicFacility{}
	w.ForEachActiveTile(func(i int, t *Tile) {
		spec, ok := civicTypes[string(t.Building)]
		if !ok {
			return
		}
		st := a.Status[i]
		budget := float64(CivicFunding(w, string(t.Building))) / 100
		jobs, workers := 0, 0
		if st.Component >= 0 {
			jobs = a.Groups[st.Component].Jobs
			workers = transport.WorkersByComponent[st.Component]
		}
		staffing := 0.0
		if jobs > 0 {
			staffing = math.Min(1, float64(workers)/float64(jobs))
		}
		active := st.Active && budget > 0
		f := &CivicFacility{I: i, Type: string(t.Building), Active: active, StaffRequired: CivicJobs(w, string(t.Building)), Reach: civicReach(w, i)}
		if active {
			f.Staffing = staffing
			f.Staffed = staffing * float64(f.StaffRequired)
			f.Vehicles = int(math.Floor(float64(spec.vehicles) * budget * staffing))
			if spec.vehicles > 0 && f.Vehicles == 0 && budget*staffing >= 0.25 {
				f.Vehicles = 1
			}
			f.VehiclesTotal = f.Vehicles
			if f.Type != "fire" || f.Vehicles > 0 {
				f.Capacity = int(math.Floor(float64(spec.capacity) * budget * staffing))
			}
		}
		facilities = append(facilities, f)
	})
	report := &CivicReport{Coverage: map[int]*HomeCoverage{}, Facilities: []CivicFacility{}, Dispatches: []Dispatch{}, Incidents: []Incident{}}
	homes := []int{}
	type candidate struct {
		f        *CivicFacility
		distance int
		path     []int
	}
	w.ForEachActiveTile(func(i int, t *Tile) {
		if t.Building != "home" || t.Pop <= 0 {
			return
		}
		homes = append(homes, i)
		report.Coverage[i] = &HomeCoverage{Children: int(math.Ceil(float64(t.Pop) * .2))}
	})
	// Allocate each civic service by shortest road distance from stations (instead of north-to-south tile order)
	// so homes immediately next to a school/police/fire station are never starved by far-away northern homes.
	type homeOrder struct {
		idx     int
		minDist int
		cands   []candidate
	}
	for _, kind := range civicOrder {
		ordered := make([]homeOrder, 0, len(homes))
		for _, i := range homes {
			cands := []candidate{}
			minDist := 1 << 30
			for _, f := range facilities {
				if f.Type != kind || f.Capacity <= 0 {
					continue
				}
				distance, path := civicRoute(w, f, i)
				if distance >= 0 {
					cands = append(cands, candidate{f, distance, path})
					if distance < minDist {
						minDist = distance
					}
				}
			}
			sort.SliceStable(cands, func(a, b int) bool {
				if cands[a].distance == cands[b].distance {
					return cands[a].f.I < cands[b].f.I
				}
				return cands[a].distance < cands[b].distance
			})
			ordered = append(ordered, homeOrder{i, minDist, cands})
		}
		sort.SliceStable(ordered, func(a, b int) bool {
			if ordered[a].minDist == ordered[b].minDist {
				return ordered[a].idx < ordered[b].idx
			}
			return ordered[a].minDist < ordered[b].minDist
		})
		for _, ho := range ordered {
			i := ho.idx
			t := w.TileAt(i)
			c := report.Coverage[i]
			needed := t.Pop
			if kind == "school" {
				needed = c.Children
			}
			provided := 0
			for _, v := range ho.cands {
				if v.f.Capacity <= v.f.Load {
					continue
				}
				amount := minInt(needed, v.f.Capacity-v.f.Load)
				v.f.Load += amount
				needed -= amount
				provided += amount
				if needed == 0 {
					break
				}
			}
			switch kind {
			case "school":
				c.Students = provided
			case "police":
				c.Police = float64(provided) / float64(t.Pop)
			case "fire":
				c.Fire = float64(provided) / float64(t.Pop)
			}
		}
	}
	occupied := 0
	education := 0.0
	for _, i := range homes {
		t := w.MutTile(i)
		c := report.Coverage[i]
		report.Children += c.Children
		report.Enrolled += c.Students
		change := -.5
		if c.Students > 0 {
			change = 2 * float64(c.Students) / float64(c.Children)
		}
		t.Education = math.Max(0, math.Min(100, t.Education+change))
		education += t.Education * float64(t.Pop)
		occupied += t.Pop
	}
	if occupied >= 40 && month%5 == 0 {
		i := homes[(month*7)%len(homes)]
		protected := report.Coverage[i].Police >= .75
		outcome := "theft"
		loss := 40.0
		if protected {
			outcome = "prevented"
			loss = 0
			for _, f := range facilities {
				if f.Type != "police" || f.Vehicles <= 0 {
					continue
				}
				distance, path := civicRoute(w, f, i)
				if distance >= 0 {
					report.Dispatches = append(report.Dispatches, Dispatch{"police", f.I, i, path})
					f.Vehicles--
					break
				}
			}
		}
		report.CrimeLoss = loss
		report.Incidents = append(report.Incidents, Incident{"crime", i, outcome, month, loss})
	}
	if occupied >= 60 && month%9 == 0 {
		i := homes[(month*11)%len(homes)]
		if ht := w.MutTile(i); ht.Fire == 0 {
			ht.Fire = 1
		}
	}
	w.ForEachActiveTile(func(i int, t *Tile) {
		if t.Building != "home" || t.Fire == 0 {
			return
		}
		candidates := []candidate{}
		for _, f := range facilities {
			if f.Type != "fire" || f.Vehicles <= 0 {
				continue
			}
			distance, path := civicRoute(w, f, i)
			if distance >= 0 {
				candidates = append(candidates, candidate{f, distance, path})
			}
		}
		sort.SliceStable(candidates, func(i, j int) bool {
			if candidates[i].distance == candidates[j].distance {
				return candidates[i].f.I < candidates[j].f.I
			}
			return candidates[i].distance < candidates[j].distance
		})
		outcome := "burning"
		if len(candidates) > 0 {
			v := candidates[0]
			v.f.Vehicles--
			t.Fire = 0
			outcome = "extinguished"
			report.Dispatches = append(report.Dispatches, Dispatch{"fire", v.f.I, i, v.path})
		} else if t.Fire >= 3 {
			report.Displaced += t.Pop
			t.Building = ""
			t.Level = 0
			t.ZoneBuild = 0
			t.ZoneTarget = 0
			t.ZoneAge = 0
			t.ZoneStress = 0
			t.Abandoned = false
			t.ZoneHold = ""
			delete(w.ZoneBlockers, i)
			t.ZoneChecked = 0
			t.Pop = 0
			t.Fire = 0
			t.Education = 0
			outcome = "destroyed"
		} else {
			t.Fire++
		}
		report.Incidents = append(report.Incidents, Incident{"fire", i, outcome, month, 0})
	})
	for _, i := range homes {
		c := report.Coverage[i]
		pop := float64(w.TileAt(i).Pop)
		report.PoliceCovered += c.Police * pop
		report.FireCovered += c.Fire * pop
	}
	if occupied > 0 {
		report.MeanEducation = education / float64(occupied)
	}
	for _, f := range facilities {
		copy := *f
		copy.Reach = nil
		report.Facilities = append(report.Facilities, copy)
	}
	w.Incidents = append(w.Incidents, report.Incidents...)
	if len(w.Incidents) > 80 {
		w.Incidents = w.Incidents[len(w.Incidents)-80:]
	}
	return report
}
