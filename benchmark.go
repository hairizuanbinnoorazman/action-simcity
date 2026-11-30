package main

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"sort"
	"time"
)

func DenseWorld() *World {
	w := NewWorld()
	w.Money = 1e8
	w.Food = 1e6
	placed := 0
	for i := range w.Tiles {
		t := &w.Tiles[i]
		if t.Terrain == "water" {
			continue
		}
		x, y := i%Size, i/Size
		if y%2 == 0 || x == 0 {
			t.Road = "road"
			for _, field := range utilityFields {
				SetUtility(t, field, 2)
			}
		} else {
			switch placed % 20 {
			case 0:
				t.Building = "power"
			case 1:
				t.Building = "water"
			case 2:
				t.Building = "farm"
			case 3:
				t.Building = "factory"
			case 4:
				t.Building = "shop"
			default:
				t.Building = "home"
			}
			placed++
		}
	}
	return w
}
func runBenchmark(months int) {
	if months < 1 || months > 120 {
		months = 30
	}
	w := DenseWorld()
	timings := make([]float64, 0, months)
	buildings := 0
	for _, t := range w.Tiles {
		if t.Building != "" {
			buildings++
		}
	}
	for n := 0; n < months; n++ {
		start := time.Now()
		Step(w)
		timings = append(timings, float64(time.Since(start).Microseconds())/1000)
	}
	sort.Float64s(timings)
	result := map[string]any{"runtime": runtime.Version(), "implementation": "native-go", "map": []int{Size, Size}, "buildings": buildings, "population": w.Population, "months": months, "tickP50ms": timings[len(timings)/2], "tickP95ms": timings[minInt(len(timings)-1, int(float64(len(timings))*.95))], "limitations": "Synthetic monthly engine benchmark. No rendering, persistence/network serialization, lane traffic or dense civic-facility workload; not a full release-scale claim."}
	data, _ := json.MarshalIndent(result, "", "  ")
	fmt.Fprintln(os.Stdout, string(data))
}
