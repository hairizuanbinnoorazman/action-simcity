package main

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"
)

func DenseWorld() *World { return denseWorld(DefaultMapSize) }
func denseWorld(size int) *World {
	w := newWorld(size)
	w.Money = 1e8
	w.Food = 1e6
	placed := 0
	for i := range w.Tiles {
		t := &w.Tiles[i]
		if t.Terrain == "water" {
			continue
		}
		x, y := i%w.Size, i/w.Size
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

// districtWorld builds a dense span×span active urban district on a size×size map
// (works identically for dense <=512 and sparse 1024..16384 maps).
func districtWorld(size, span int) *World {
	if span > size {
		span = size
	}
	w := newWorld(size)
	w.Money = 1e8
	w.Food = 1e6
	y0 := (size - span) / 2
	placed := 0
	for dy := 0; dy < span; dy++ {
		y := y0 + dy
		for x := 0; x < span; x++ {
			i := y*w.Size + x
			if w.TileAt(i).Terrain == "water" {
				continue
			}
			t := w.MutTile(i)
			if dy%2 == 0 || x == 1 {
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
	}
	return w
}

// Preserve the dense workload while adding a serviced metro corridor. This is
// still a synthetic stress case, not evidence of a sustainable large city.
func DenseTransitWorld() *World {
	w := DenseWorld()
	for _, x := range []int{20, 80} {
		t := &w.Tiles[63*w.Size+x]
		t.Building = "stationMetro"
		t.Pop = 0
	}
	for x := 20; x <= 80; x++ {
		w.Tiles[64*w.Size+x].Track = "metro"
	}
	return w
}

func runBenchmark(months int) {
	if months < 1 || months > 120 {
		months = 30
	}
	w := DenseWorld()
	timings := make([]float64, 0, months)
	populations := make([]int, 0, months)
	var memoryBefore, memoryAfter runtime.MemStats
	buildings := 0
	for _, t := range w.Tiles {
		if t.Building != "" {
			buildings++
		}
	}
	runtime.ReadMemStats(&memoryBefore)
	for n := 0; n < months; n++ {
		start := time.Now()
		Step(w)
		populations = append(populations, w.Population)
		timings = append(timings, float64(time.Since(start).Microseconds())/1000)
	}
	runtime.ReadMemStats(&memoryAfter)
	sort.Float64s(timings)
	result := map[string]any{"runtime": runtime.Version(), "implementation": "native-go", "map": []int{w.Size, w.Size}, "buildings": buildings, "population": w.Population, "months": months, "tickP50ms": timings[len(timings)/2], "tickP95ms": timings[minInt(len(timings)-1, int(float64(len(timings))*.95))], "limitations": "Synthetic monthly engine benchmark. No rendering, persistence/network serialization, lane traffic or dense civic-facility workload; The fixture can develop pollution, unrest and population collapse; inspect populationTrace. Not a sustainable-city or release-scale claim."}
	cpuModel := "unavailable"
	if cpuInfo, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		for _, line := range strings.Split(string(cpuInfo), "\n") {
			key, value, found := strings.Cut(line, ":")
			if found && strings.TrimSpace(key) == "model name" {
				cpuModel = strings.TrimSpace(value)
				break
			}
		}
	}
	result["populationTrace"] = populations
	buildingsAtEnd := 0
	for _, t := range w.Tiles {
		if t.Building != "" {
			buildingsAtEnd++
		}
	}
	result["buildingsAtEnd"] = buildingsAtEnd
	result["hardware"] = map[string]any{"cpuModel": cpuModel, "logicalCPUs": runtime.NumCPU(), "gomaxprocs": runtime.GOMAXPROCS(0), "os": runtime.GOOS, "arch": runtime.GOARCH}
	result["allocatedBytesPerTick"] = float64(memoryAfter.TotalAlloc-memoryBefore.TotalAlloc) / float64(months)
	result["allocationsPerTick"] = float64(memoryAfter.Mallocs-memoryBefore.Mallocs) / float64(months)
	result["heapBytesAtEnd"] = memoryAfter.HeapAlloc
	result["garbageCollections"] = memoryAfter.NumGC - memoryBefore.NumGC
	data, _ := json.MarshalIndent(result, "", "  ")
	fmt.Fprintln(os.Stdout, string(data))
}
