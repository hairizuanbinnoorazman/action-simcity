package main

import (
	"encoding/json"
	"os"
	"testing"
)

// Fixed iteration counts make before/after profiles comparable on the same city.
// This excludes HTTP, persistence, rendering and civic-heavy workloads.
func BenchmarkDenseStep(b *testing.B) {
	w := DenseWorld()
	for i := 0; i < 3; i++ {
		Step(w)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Step(w)
	}
	b.StopTimer()
	if path := os.Getenv("CITY_BENCHMARK_SAVE"); path != "" {
		if err := ValidateWorld(w); err != nil {
			b.Fatal(err)
		}
		data, err := json.Marshal(w)
		if err != nil {
			b.Fatal(err)
		}
		if err = os.WriteFile(path, data, 0600); err != nil {
			b.Fatal(err)
		}
	}
}
