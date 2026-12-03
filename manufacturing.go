package main

import (
	"fmt"
	"math"
)

// Factory storage is located available goods, never an additional stock pool.
type FactoryStorage struct {
	Stored         float64 `json:"stored"`
	Capacity       float64 `json:"capacity"`
	Nominal        float64 `json:"nominal"`
	Next           float64 `json:"next"`
	Utilization    float64 `json:"utilization"`
	UtilityFactor  float64 `json:"utilityFactor"`
	EmissionFactor float64 `json:"emissionFactor"`
	Reason         string  `json:"reason"`
}
type FactoryStaffing struct {
	Required     int     `json:"required"`
	Staff        float64 `json:"staff"`
	Factor       float64 `json:"factor"`
	LaborBlocked float64 `json:"laborBlocked"`
}

type FactoryProduction struct {
	Staffing  *FactoryStaffing `json:"staffing,omitempty"`
	Before    float64          `json:"before"`
	Capacity  float64          `json:"capacity"`
	Potential float64          `json:"potential"`
	Produced  float64          `json:"produced"`
	Blocked   float64          `json:"blocked"`
}

func factoryStocks(w *World) map[int]float64 {
	stocks := map[int]float64{}
	for _, lot := range w.GoodsStocks {
		if lot.Kind == "factory" {
			stocks[lot.Origin] += lot.Amount
		}
	}
	return stocks
}
func factoryPlan(w *World, t Tile, stored float64) FactoryStorage {
	nominal := 10.0
	if w.Tech {
		nominal = 14
	}
	nominal *= float64(BuildingLevel(t))
	f := FactoryStorage{Stored: stored, Capacity: 60 * float64(BuildingLevel(t)), Nominal: nominal}
	f.Next = math.Min(nominal, math.Max(0, f.Capacity-stored))
	f.Utilization = f.Next / nominal
	// Standby services remain necessary even when output storage is full.
	f.UtilityFactor = .25 + .75*f.Utilization
	f.EmissionFactor = .1 + .9*f.Utilization
	return f
}
func AnalyzeFactories(w *World, a *Analysis) map[int]FactoryStorage {
	stocks := factoryStocks(w)
	result := map[int]FactoryStorage{}
	for i, st := range a.Status {
		t := w.TileAt(i)
		if t.Building != "factory" {
			continue
		}
		f := factoryPlan(w, t, stocks[i])
		if !st.Active {
			f.Reason = st.Reason
			f.Next = 0
			f.Utilization = 0
			f.EmissionFactor = 0
			if t.Abandoned {
				f.UtilityFactor = 0
			}
		} else {
			switch {
			case f.Next <= 1e-7:
				f.Reason = "Output store full: connect customers or freight to collect goods."
			case f.Next < f.Nominal:
				f.Reason = "Output limited by remaining storage space."
			default:
				f.Reason = "Storage space available for production."
			}
		}
		result[i] = f
	}
	return result
}
func validateFactoryProduction(w *World, production map[int]FactoryProduction) error {
	if len(production) > w.CellCount() {
		return fmt.Errorf("too many factory production records")
	}
	total := 0.0
	for i, p := range production {
		total += p.Produced
		staffed := p.Potential
		laborBlocked := 0.0
		if s := p.Staffing; s != nil {
			if s.Required != int(p.Capacity/60)*JobCount(w, "factory") || !finite(s.Staff) || !finite(s.Factor) || !finite(s.LaborBlocked) || !nonnegative(s.Staff, s.Factor, s.LaborBlocked) || s.Factor > 1 || math.Abs(s.Staff-float64(s.Required)*s.Factor) > 1e-7 || math.Abs(s.LaborBlocked-p.Potential*(1-s.Factor)) > 1e-7 {
				return fmt.Errorf("invalid factory staffing")
			}
			staffed *= s.Factor
			laborBlocked = s.LaborBlocked
		}
		level := p.Capacity / 60
		if !w.validTile(i) || !nonnegative(p.Before, p.Capacity, p.Potential, p.Produced, p.Blocked) || p.Before > 1e12 || level < 1 || level > 3 || level != math.Floor(level) || (p.Potential != 10*level && p.Potential != 14*level) || math.Abs(p.Potential-p.Produced-p.Blocked-laborBlocked) > 1e-7 || math.Abs(p.Produced-math.Min(staffed, math.Max(0, p.Capacity-p.Before))) > 1e-7 {
			return fmt.Errorf("invalid factory production record")
		}
	}
	if production != nil && math.Abs(total-w.Last.GoodsProduction) > 1e-6 {
		return fmt.Errorf("factory output does not reconcile")
	}
	return nil
}
