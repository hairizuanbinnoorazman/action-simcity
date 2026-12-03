package main

import (
	"fmt"
	"math"
)

type LabStaffing struct {
	Required int     `json:"required"`
	Staff    float64 `json:"staff"`
	Factor   float64 `json:"factor"`
	Reason   string  `json:"reason"`
}
type ResearchReport struct {
	Before     float64             `json:"before"`
	After      float64             `json:"after"`
	Budget     float64             `json:"budget"`
	Spent      float64             `json:"spent"`
	Education  float64             `json:"education"`
	Population int                 `json:"population"`
	Capacity   float64             `json:"capacity"`
	Labs       map[int]LabStaffing `json:"labs"`
	Reason     string              `json:"reason"`
}

// Research shares production's beginning-of-month commuter/sector allocation.
// One staffed lab contributes one lab-equivalent; aggregate capacity is capped
// at three, preserving the existing diminishing-return limit.
func planResearch(w *World, a *Analysis, staff *laborAssignments) *ResearchReport {
	r := &ResearchReport{Before: w.Research, After: w.Research, Population: a.Population, Labs: map[int]LabStaffing{}}
	if w.Last.Civic != nil {
		r.Education = w.Last.Civic.MeanEducation
	}
	for i, st := range a.Status {
		t := w.TileAt(i)
		if t.Building != "lab" {
			continue
		}
		l := LabStaffing{Required: BuildingJobs(w, t), Reason: st.Reason}
		if st.Active {
			l.Factor = staff.fraction(st.Component, "education_research")
			l.Staff = float64(l.Required) * l.Factor
			l.Reason = "Pooled beginning-of-month education and research staffing."
			if l.Factor == 0 {
				l.Reason = "No reachable research workers allocated at month start."
			}
		}
		r.Labs[i] = l
		r.Capacity += l.Factor
	}
	r.Capacity = math.Min(3, r.Capacity)
	return r
}

func advanceResearch(w *World, r *ResearchReport, available float64) {
	r.Budget = math.Min(float64(w.Funding), math.Max(0, available))
	switch {
	case w.Tech || r.Before >= 100:
		r.Reason = "Advanced manufacturing already discovered."
	case r.Population < 24:
		r.Reason = "Needs 24 beginning-of-month residents; newcomers contribute next month."
	case r.Capacity <= 0:
		r.Reason = "No staffed, serviced laboratory capacity at month start."
	case r.Budget <= 0:
		r.Reason = "No affordable research budget allocated."
	default:
		rate := r.Capacity / 50 * (1 + r.Education/200)
		remainingCost := (100 - r.Before) / rate
		r.Spent = math.Min(r.Budget, remainingCost)
		r.After = math.Min(100, r.Before+r.Spent*rate)
		if r.Budget >= remainingCost {
			r.After = 100
		}
		w.Research = r.After
		r.Reason = "Progress from staffed laboratories and funded research."
		if r.After >= 100 {
			w.Tech = true
			w.Message = "Breakthrough: advanced manufacturing! Industry now produces 40% more goods."
			r.Reason = "Advanced manufacturing discovered; unused completion budget retained."
		}
	}
}

func validateResearch(w *World) error {
	r := w.Last.Research
	if r == nil {
		return nil
	} // Historical saves predate research staffing records.
	if !nonnegative(r.Before, r.After, r.Budget, r.Spent, r.Education, r.Capacity) || !finite(r.Before) || !finite(r.After) || !finite(r.Budget) || !finite(r.Spent) || !finite(r.Education) || !finite(r.Capacity) || r.Before > r.After || r.After > 100 || r.Budget > 500 || r.Spent > r.Budget+1e-7 || r.Education > 100 || r.Capacity > 3 || r.Population < 0 || math.Abs(r.After-w.Research) > 1e-7 || r.Spent > w.Last.Expense+1e-7 || len(r.Labs) > w.CellCount() {
		return fmt.Errorf("invalid research report")
	}
	capacity := 0.0
	for i, l := range r.Labs {
		if !w.validTile(i) || l.Required < 12 || l.Required > 36 || l.Required%12 != 0 || !nonnegative(l.Staff, l.Factor) || !finite(l.Staff) || !finite(l.Factor) || l.Factor > 1 || math.Abs(l.Staff-float64(l.Required)*l.Factor) > 1e-7 {
			return fmt.Errorf("invalid laboratory staffing")
		}
		capacity += l.Factor
	}
	if math.Abs(r.Capacity-math.Min(3, capacity)) > 1e-7 || math.Abs(r.After-r.Before-r.Spent*r.Capacity/50*(1+r.Education/200)) > 1e-7 || ((r.Population < 24 || r.Capacity == 0 || r.Before == 100) && r.Spent != 0) {
		return fmt.Errorf("research staffing and expenditure do not reconcile")
	}
	return nil
}
