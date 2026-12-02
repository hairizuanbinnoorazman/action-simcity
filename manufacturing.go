package main

import (
	"fmt"
	"math"
)

// Factory storage is located available goods, never an additional stock pool.
type FactoryStorage struct {
	Stored   float64 `json:"stored"`
	Capacity float64 `json:"capacity"`
	Nominal  float64 `json:"nominal"`
	Next     float64 `json:"next"`
	Reason   string  `json:"reason"`
}
type FactoryProduction struct {
	Before    float64 `json:"before"`
	Capacity  float64 `json:"capacity"`
	Potential float64 `json:"potential"`
	Produced  float64 `json:"produced"`
	Blocked   float64 `json:"blocked"`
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
func AnalyzeFactories(w *World, a *Analysis) map[int]FactoryStorage {
	stocks := factoryStocks(w)
	result := map[int]FactoryStorage{}
	for i, st := range a.Status {
		t := w.Tiles[i]
		if t.Building != "factory" {
			continue
		}
		nominal := 10.0
		if w.Tech {
			nominal = 14
		}
		nominal *= float64(BuildingLevel(t))
		f := FactoryStorage{Stored: stocks[i], Capacity: 60 * float64(BuildingLevel(t)), Nominal: nominal}
		if !st.Active {
			f.Reason = st.Reason
		} else {
			f.Next = math.Min(nominal, math.Max(0, f.Capacity-f.Stored))
			switch {
			case f.Next <= 1e-7:
				f.Reason = "Output store full: connect customers or freight to collect goods."
			case f.Next < nominal:
				f.Reason = "Output limited by remaining storage space."
			default:
				f.Reason = "Storage space available for production."
			}
		}
		result[i] = f
	}
	return result
}
func validateFactoryProduction(production map[int]FactoryProduction) error {
	if len(production) > Count {
		return fmt.Errorf("too many factory production records")
	}
	for i, p := range production {
		level := p.Capacity / 60
		if !validTile(i) || !nonnegative(p.Before, p.Capacity, p.Potential, p.Produced, p.Blocked) || p.Before > 1e12 || level < 1 || level > 3 || level != math.Floor(level) || (p.Potential != 10*level && p.Potential != 14*level) || math.Abs(p.Potential-p.Produced-p.Blocked) > 1e-7 || math.Abs(p.Produced-math.Min(p.Potential, math.Max(0, p.Capacity-p.Before))) > 1e-7 {
			return fmt.Errorf("invalid factory production record")
		}
	}
	return nil
}
