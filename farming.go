package main

import (
	"fmt"
	"math"
)

type laborAssignments struct {
	Positions map[int]map[string]int
	Employed  map[int]map[string]int
}
type FarmHarvest struct {
	Required  int     `json:"required"`
	Staff     float64 `json:"staff"`
	Factor    float64 `json:"factor"`
	Potential float64 `json:"potential"`
	Produced  float64 `json:"produced"`
	Reason    string  `json:"reason"`
}

// Harvest uses the current road/transit network and beginning population. The
// labor meter's same sector apportionment supplies agriculture; farms share that
// district's assigned staff proportionally. This is pooled staffing, not named
// worker-to-building assignment or an additional set of commuter trips.
func planFarmHarvest(w *World, a *Analysis, workspace *transportWorkspace) (map[int]FarmHarvest, int, *TransportReport) {
	var farms map[int]FarmHarvest
	active := false
	for i, st := range a.Status {
		if w.TileAt(i).Building == "farm" {
			if farms == nil {
				farms = map[int]FarmHarvest{}
			}
			farms[i] = FarmHarvest{Required: BuildingJobs(w, w.TileAt(i)), Potential: 24, Reason: st.Reason}
			active = active || st.Active
		}
	}
	if farms == nil {
		return nil, 0, nil
	}
	var transport *TransportReport
	assignments := &laborAssignments{}
	if active && a.Population > 0 {
		transport, _ = planTransport(w, a, false, nil, workspace)
		education := 0.0
		if w.Last.Civic != nil {
			education = w.Last.Civic.MeanEducation
		}
		computeLaborWithAssignments(w, a, transport, education, assignments)
	}
	workers := 0
	for _, sectors := range assignments.Employed {
		workers += sectors["agriculture"]
	}
	for i, f := range farms {
		st := a.Status[i]
		if st.Active {
			positions := assignments.Positions[st.Component]["agriculture"]
			if positions > 0 {
				f.Factor = math.Min(1, float64(assignments.Employed[st.Component]["agriculture"])/float64(positions))
			}
			f.Staff = float64(f.Required) * f.Factor
			f.Produced = f.Potential * f.Factor
			switch {
			case f.Factor <= 0:
				f.Reason = "No agricultural staff allocated from reachable beginning-of-month commuters."
			case f.Factor < 1:
				f.Reason = "Harvest limited by pooled beginning-of-month agricultural staffing."
			default:
				f.Reason = "Fully staffed harvest."
			}
		}
		farms[i] = f
	}
	return farms, workers, transport
}
func validateFarmHarvest(w *World, r *FoodReport) error {
	if r.Farms == nil {
		if r.HarvestWorkers != 0 {
			return fmt.Errorf("harvest workers without farm records")
		}
		return nil
	} // Historical saves predate staffing-sensitive harvest.
	if len(r.Farms) > w.CellCount() || r.HarvestWorkers < 0 {
		return fmt.Errorf("invalid harvest staffing ledger")
	}
	produced, staff := 0.0, 0.0
	for i, f := range r.Farms {
		if !w.validTile(i) || f.Required < 8 || f.Required > 24 || f.Required%8 != 0 || !nonnegative(f.Staff, f.Factor, f.Potential, f.Produced) || !finite(f.Staff) || !finite(f.Factor) || !finite(f.Potential) || !finite(f.Produced) || f.Factor > 1 || f.Potential != 24 || math.Abs(f.Staff-float64(f.Required)*f.Factor) > 1e-7 || math.Abs(f.Produced-f.Potential*f.Factor) > 1e-7 {
			return fmt.Errorf("invalid farm harvest record")
		}
		produced += f.Produced
		staff += f.Staff
	}
	if math.Abs(produced-w.Last.FoodProduction) > 1e-6 || math.Abs(staff-float64(r.HarvestWorkers)) > 1e-6 {
		return fmt.Errorf("farm harvest staffing does not reconcile")
	}
	return nil
}
